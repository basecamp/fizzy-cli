package commands

import (
	"context"
	stderrors "errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/basecamp/cli/output"
	"github.com/basecamp/fizzy-cli/internal/client"
)

// The SDK bounds a storage PUT that stops moving at two minutes an attempt,
// which no option shortens, so these tests run the upload in a synctest bubble,
// on its fake clock. A bubble's clock only advances while every goroutine in it
// waits on something inside it, which a real socket isn't, so the bubble's
// connections are in-memory pipes.

// bubbleDial, when set, dials in place of the network. The SDK's transports are
// clones of http.DefaultTransport, so the hook goes in before any test runs.
var bubbleDial atomic.Pointer[func(context.Context) (net.Conn, error)]

func init() {
	t := http.DefaultTransport.(*http.Transport)
	dial := t.DialContext
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if pipe := bubbleDial.Load(); pipe != nil {
			return (*pipe)(ctx)
		}
		return dial(ctx, network, addr)
	}
}

// pipeListener accepts the server end of each connection bubbleDial makes.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error   { close(l.closed); return nil }
func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }

func (l *pipeListener) dial(ctx context.Context) (net.Conn, error) {
	local, remote := net.Pipe()
	select {
	case l.conns <- remote:
		return local, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// uploadInBubble runs `fizzy upload file` on a file of size bytes, with storage
// as what answers the PUT. It returns how long the command took by the fake
// clock, how many PUTs storage got, and the command's error. storage may block
// on released, which closes once the command is done.
func uploadInBubble(t *testing.T, size int, storage func(w http.ResponseWriter, r *http.Request, released <-chan struct{})) (took time.Duration, puts int32, err error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.bin")
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		released := make(chan struct{})
		var attempts atomic.Int32
		mock := NewMockClient()
		mock.UploadFileResponse = &client.APIResponse{StatusCode: 200, Data: map[string]any{
			"signed_id": "abc123", "attachable_sgid": "sgid-1",
		}}
		mock.StoragePut = func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			storage(w, r, released)
		}
		SetTestMode(mock)
		SetTestSDK("http://127.0.0.1:1")
		SetTestConfig("token", "account", "https://api.example.com")
		defer ResetTestMode()

		ln := &pipeListener{conns: make(chan net.Conn), closed: make(chan struct{})}
		dial := ln.dial
		bubbleDial.Store(&dial)
		defer bubbleDial.Store(nil)
		srv := &http.Server{Handler: mockHandler(mock)} //nolint:gosec // G112: a test server
		go func() { _ = srv.Serve(ln) }()
		defer func() {
			close(released)
			_ = srv.Close()
			// The bubble ends with no goroutine left in it, and net/http's
			// server lingers half a second on a request it didn't finish.
			time.Sleep(time.Second)
		}()

		// An upload nothing else ends fails here, an hour in, rather than
		// hanging the test.
		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()
		uploadFileCmd.SetContext(ctx)
		defer uploadFileCmd.SetContext(context.Background())

		start := time.Now()
		err = uploadFileCmd.RunE(uploadFileCmd, []string{path})
		took, puts = time.Since(start), attempts.Load()
	})
	return took, puts, err
}

// TestUploadGivesUpOnStalledStorage: the SDK ends an upload whose storage
// service goes quiet, two minutes into each of its three attempts.
func TestUploadGivesUpOnStalledStorage(t *testing.T) {
	neverAnswers := func(_ http.ResponseWriter, r *http.Request, released <-chan struct{}) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-released
	}
	stopsReading := func(_ http.ResponseWriter, r *http.Request, released <-chan struct{}) {
		_, _ = io.ReadFull(r.Body, make([]byte, 64<<10))
		<-released
	}

	for _, tt := range []struct {
		name    string
		size    int
		storage func(http.ResponseWriter, *http.Request, <-chan struct{})
		phase   string
	}{
		{"takes the file and never answers", 1 << 20, neverAnswers, "waiting for the storage service to answer"},
		{"never answers an empty file", 0, neverAnswers, "waiting for the storage service to answer"},
		{"stops taking the file", 1 << 20, stopsReading, "sending the file"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			took, puts, err := uploadInBubble(t, tt.size, tt.storage)

			var outErr *output.Error
			if !stderrors.As(err, &outErr) || outErr.Code != output.CodeNetwork || !outErr.Retryable {
				t.Fatalf("expected a retryable network error, got %#v", err)
			}
			if want := "stalled: no bytes moved for 2m0s while " + tt.phase; !strings.Contains(err.Error(), want) {
				t.Errorf("error %q doesn't say %q", err, want)
			}
			if !strings.Contains(outErr.Message, "file.bin") {
				t.Errorf("message %q doesn't name the file", outErr.Message)
			}
			if puts != 3 {
				t.Errorf("storage got %d PUTs, want 3", puts)
			}
			if took < 6*time.Minute || took > 7*time.Minute {
				t.Errorf("gave up after %s, want three two-minute stalls and the waits between them", took)
			}
		})
	}
}

// TestUploadOutlastsSlowStorage: the bound is on bytes not moving, so a file
// that takes longer than it in all still uploads.
func TestUploadOutlastsSlowStorage(t *testing.T) {
	const size, chunk = 1 << 20, 64 << 10
	took, puts, err := uploadInBubble(t, size, func(w http.ResponseWriter, r *http.Request, _ <-chan struct{}) {
		for buf := make([]byte, chunk); ; {
			if _, err := io.ReadFull(r.Body, buf); err != nil {
				break
			}
			time.Sleep(time.Minute)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err != nil {
		t.Fatalf("expected the upload to succeed, got %v", err)
	}
	if puts != 1 {
		t.Errorf("storage got %d PUTs, want 1", puts)
	}
	if want := size / chunk * time.Minute; took < want {
		t.Errorf("took %s, want at least %s", took, want)
	}
}

package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// uploadStallTimeout bounds how long the storage PUT may go without progress.
// The SDK's PUT has no timeout of its own, so a storage server that takes the
// body and never answers would otherwise hold the command until it's
// interrupted. The legacy client gave each request 30 s in all, which cut off
// large uploads on slow links; this resets with every chunk sent instead. It
// starts with the first chunk, so hashing a large file and the create (which
// has the client's own timeout) don't count. An empty file reports no progress
// until it's stored, so its timer starts at once.
var uploadStallTimeout = 2 * time.Minute

var errUploadStalled = errors.New("upload stalled")

// uploadFile stores a local file with the SDK's one-call upload: it creates the
// direct upload and PUTs the bytes to the storage URL Fizzy answers with. The
// SDK picks the content type from the file's extension.
func uploadFile(ctx context.Context, path string) (*fizzy.UploadedFile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// Open it first: the SDK reads an empty file as no bytes without opening
	// it, so an unreadable empty file would otherwise upload.
	f, err := os.Open(path)
	if err != nil {
		return nil, convertSDKError(err)
	}
	info, err := f.Stat()
	_ = f.Close()
	if err != nil {
		return nil, convertSDKError(err)
	}
	body, err := fizzy.FileBody("", path)
	if err != nil {
		return nil, convertSDKError(err)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	progress, stop := watchStalls(cancel, uploadStallTimeout)
	defer stop()
	if info.Size() == 0 {
		// An empty file reports no progress until it's stored and takes no
		// time to hash, so its timer starts now.
		progress(0, 0)
	}

	uploaded, err := getSDK().Uploads().Upload(ctx, body, &fizzy.UploadOptions{OnProgress: progress})
	if err != nil {
		if errors.Is(context.Cause(ctx), errUploadStalled) {
			return nil, convertSDKError(fmt.Errorf("upload of %s stalled: no progress for %s", path, uploadStallTimeout))
		}
		return nil, convertSDKError(err)
	}
	return uploaded, nil
}

// watchStalls returns a progress callback that cancels with errUploadStalled
// once d passes without a call, starting from the first call, and a stop.
func watchStalls(cancel context.CancelCauseFunc, d time.Duration) (progress func(sent, total int64), stop func() bool) {
	t := time.AfterFunc(time.Hour, func() { cancel(errUploadStalled) })
	t.Stop() // armed by the first chunk sent
	return func(int64, int64) { t.Reset(d) }, t.Stop
}

package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// uploadStallTimeout bounds how long an upload may go without progress. The
// SDK's storage PUT has no timeout of its own, so a storage server that takes
// the body and never answers would otherwise hold the command until it's
// interrupted. The legacy client gave each request 30 s in all, which cut off
// large uploads on slow links; this resets with every chunk sent instead.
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
	_ = f.Close()
	body, err := fizzy.FileBody("", path)
	if err != nil {
		return nil, convertSDKError(err)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	watchdog := time.AfterFunc(uploadStallTimeout, func() { cancel(errUploadStalled) })
	defer watchdog.Stop()

	uploaded, err := getSDK().Uploads().Upload(ctx, body, &fizzy.UploadOptions{
		OnProgress: func(sent, total int64) { watchdog.Reset(uploadStallTimeout) },
	})
	if err != nil {
		if errors.Is(context.Cause(ctx), errUploadStalled) {
			return nil, convertSDKError(fmt.Errorf("upload of %s stalled: nothing sent or answered for %s", path, uploadStallTimeout))
		}
		return nil, convertSDKError(err)
	}
	return uploaded, nil
}

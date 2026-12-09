package commands

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/basecamp/cli/output"
	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// uploadFile stores a local file with the SDK's one-call upload: it creates the
// direct upload and PUTs the bytes to the storage URL Fizzy answers with. The
// SDK picks the content type from the file's extension, and fails a PUT in
// which no bytes move for two minutes, after its resends, as a network error.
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

	uploaded, err := getSDK().Uploads().Upload(ctx, body, nil)
	if err != nil {
		err = convertSDKError(err)
		// The SDK's network errors name only the host, which doesn't say
		// which of several --attach files failed.
		var outErr *output.Error
		if errors.As(err, &outErr) && outErr.Code == output.CodeNetwork {
			outErr.Message = fmt.Sprintf("upload of %s: %s", path, outErr.Message)
		}
		return nil, err
	}
	return uploaded, nil
}

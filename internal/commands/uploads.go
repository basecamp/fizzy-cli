package commands

import (
	"context"
	"os"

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
		return nil, convertSDKError(err)
	}
	return uploaded, nil
}

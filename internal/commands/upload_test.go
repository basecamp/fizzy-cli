package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/basecamp/fizzy-cli/internal/client"
	"github.com/basecamp/fizzy-cli/internal/errors"
)

func TestUploadFile(t *testing.T) {
	t.Run("uploads file", func(t *testing.T) {
		mock := NewMockClient()
		mock.UploadFileResponse = &client.APIResponse{
			StatusCode: 200,
			Data: map[string]any{
				"signed_id":       "abc123",
				"attachable_sgid": "sgid-1",
			},
		}

		result := SetTestModeWithSDK(mock)
		SetTestConfig("token", "account", "https://api.example.com")
		defer resetTest()

		// Test with an existing file (mock_client_test.go exists for sure)
		err := uploadFileCmd.RunE(uploadFileCmd, []string{"mock_client_test.go"})
		assertExitCode(t, err, 0)
		if len(mock.UploadFileCalls) != 1 {
			t.Errorf("expected 1 UploadFile call, got %d", len(mock.UploadFileCalls))
		}
		if mock.UploadFileCalls[0] != "mock_client_test.go" {
			t.Errorf("expected file 'mock_client_test.go', got '%s'", mock.UploadFileCalls[0])
		}
		// The bytes went to the storage URL the create answered with.
		want, _ := os.ReadFile("mock_client_test.go")
		if len(mock.StoragePutBodies) != 1 || mock.StoragePutBodies[0] != string(want) {
			t.Errorf("expected one storage PUT of the file's bytes, got %d", len(mock.StoragePutBodies))
		}
		data, _ := result.Response.Data.(map[string]any)
		if data["signed_id"] != "abc123" || data["attachable_sgid"] != "sgid-1" {
			t.Errorf("unexpected upload output: %v", result.Response.Data)
		}
	})

	t.Run("refuses a create answer without attachable_sgid", func(t *testing.T) {
		mock := NewMockClient()
		mock.UploadFileResponse = &client.APIResponse{StatusCode: 200, Data: map[string]any{"signed_id": "abc123"}}
		SetTestModeWithSDK(mock)
		SetTestConfig("token", "account", "https://api.example.com")
		defer resetTest()

		err := uploadFileCmd.RunE(uploadFileCmd, []string{"mock_client_test.go"})
		if err == nil {
			t.Fatal("expected an error")
		}
		if len(mock.UploadFileCalls) != 1 {
			t.Errorf("expected the create to be sent once, got %d", len(mock.UploadFileCalls))
		}
		if !strings.Contains(err.Error(), "attachable_sgid") {
			t.Errorf("expected the missing attachable_sgid error, got %v", err)
		}
		if mock.StoragePutAttempts != 0 {
			t.Errorf("expected no storage PUT, got %d", mock.StoragePutAttempts)
		}
	})

	t.Run("gives up on a storage server that never answers", func(t *testing.T) {
		mock := NewMockClient()
		mock.UploadFileResponse = &client.APIResponse{StatusCode: 200, Data: map[string]any{
			"signed_id": "abc123", "attachable_sgid": "sgid-1",
		}}
		mock.StorageStall = make(chan struct{}, 1)
		SetTestModeWithSDK(mock)
		SetTestConfig("token", "account", "https://api.example.com")
		defer resetTest()
		defer func(d time.Duration) { uploadStallTimeout = d }(uploadStallTimeout)
		uploadStallTimeout = 200 * time.Millisecond

		done := make(chan error, 1)
		go func() { done <- uploadFileCmd.RunE(uploadFileCmd, []string{"mock_client_test.go"}) }()
		select {
		case err := <-done:
			if err == nil || !strings.Contains(err.Error(), "stalled") {
				t.Fatalf("expected a stalled upload error, got %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("upload still waiting on a storage server that never answers")
		}
		select {
		case <-mock.StorageStall:
		default:
			t.Error("expected the PUT to reach storage")
		}
	})

	t.Run("fails on an unreadable empty file", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads any file")
		}
		path := filepath.Join(t.TempDir(), "empty.txt")
		if err := os.WriteFile(path, nil, 0o000); err != nil {
			t.Fatal(err)
		}
		mock := NewMockClient()
		SetTestModeWithSDK(mock)
		SetTestConfig("token", "account", "https://api.example.com")
		defer resetTest()

		err := uploadFileCmd.RunE(uploadFileCmd, []string{path})
		if err == nil {
			t.Fatal("expected an error")
		}
		if len(mock.UploadFileCalls) != 0 {
			t.Errorf("expected no create, got %d", len(mock.UploadFileCalls))
		}
	})

	t.Run("returns error for missing file", func(t *testing.T) {
		mock := NewMockClient()
		SetTestModeWithSDK(mock)
		SetTestConfig("token", "account", "https://api.example.com")
		defer resetTest()

		err := uploadFileCmd.RunE(uploadFileCmd, []string{"/nonexistent/file.png"})
		assertExitCode(t, err, errors.ExitError)
	})
}

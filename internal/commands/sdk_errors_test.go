package commands

import (
	"testing"

	"github.com/basecamp/cli/output"
	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// Every SDK error code must land on a code the output package knows, so the
// envelope's code and the process exit code agree.
func TestMapSDKCodeCoversEverySDKCode(t *testing.T) {
	known := map[string]bool{
		output.CodeUsage: true, output.CodeNotFound: true, output.CodeAuth: true,
		output.CodeForbidden: true, output.CodeRateLimit: true, output.CodeNetwork: true,
		output.CodeAPI: true, output.CodeAmbiguous: true,
	}
	want := map[string]string{
		fizzy.CodeUsage:      output.CodeUsage,
		fizzy.CodeNotFound:   output.CodeNotFound,
		fizzy.CodeAuth:       output.CodeAuth,
		fizzy.CodeForbidden:  output.CodeForbidden,
		fizzy.CodeRateLimit:  output.CodeRateLimit,
		fizzy.CodeNetwork:    output.CodeNetwork,
		fizzy.CodeAPI:        output.CodeAPI,
		fizzy.CodeValidation: output.CodeAPI,
		fizzy.CodeAmbiguous:  output.CodeAmbiguous,
		fizzy.CodeCacheMiss:  output.CodeAPI,
	}
	for sdkCode, outCode := range want {
		got := mapSDKCode(sdkCode)
		if got != outCode {
			t.Errorf("mapSDKCode(%q) = %q, want %q", sdkCode, got, outCode)
		}
		if !known[got] {
			t.Errorf("mapSDKCode(%q) = %q, not an output code", sdkCode, got)
		}
	}
}

func TestConvertSDKErrorCarriesStatusAndHint(t *testing.T) {
	err := convertSDKError(&fizzy.Error{Code: fizzy.CodeAuth, Message: "nope", HTTPStatus: 401})
	e, ok := err.(*output.Error)
	if !ok {
		t.Fatalf("convertSDKError returned %T", err)
	}
	if e.Code != output.CodeAuth || e.HTTPStatus != 401 || e.Hint == "" {
		t.Errorf("got %+v", e)
	}
}

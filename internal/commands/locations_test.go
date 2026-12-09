package commands

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/basecamp/fizzy-cli/internal/client"
	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// useNumericAccount points the test SDK at account 123: Fizzy's account slugs
// are numbers, and the resolver reads a Location's first segment as one.
func useNumericAccount() {
	sdkAccount = func() *fizzy.AccountClient { return sdk.ForAccount("123") }
}

func TestCreatedCardNumber(t *testing.T) {
	SetTestModeWithSDK(NewMockClient())
	SetTestConfig("token", "123", testHTTPServer.URL)
	useNumericAccount()
	defer resetTest()
	ac := getSDK()
	base := testHTTPServer.URL

	accepted := map[string]string{
		// What Fizzy writes: card_path(@card, format: :json).
		"/123/cards/42.json": "42",
		"/123/cards/42":      "42",
		// The same as an absolute URL on the configured origin.
		base + "/123/cards/42.json": "42",
		// A query or fragment doesn't change the card.
		"/123/cards/42.json?x=1":                          "42",
		"/123/cards/42#comment_03f5m0o4ox0k2g4w8b8ozcbwn": "42",
		// The account slug read as Fizzy reads it.
		"/0123/cards/42.json": "42",
	}
	for location, want := range accepted {
		got, ok := createdCardNumber(ac, location)
		if !ok || got != want {
			t.Errorf("createdCardNumber(%q) = %q, %v; want %q", location, got, ok, want)
		}
	}

	// The last-segment reading took a number from each of these; none names
	// a card in this account on this Fizzy, so none is followed now.
	refused := []string{
		"",
		"42",
		"/cards/42",          // no account segment
		"/999/cards/42.json", // another account
		"https://elsewhere.example/123/cards/42.json", // another origin
		"//elsewhere.example/123/cards/42.json",       // scheme-relative
		"/123/boards/03f5m0o4ox0k2g4w8b8ozcbwn.json",  // a board, not a card
		"/123/cards/42/comments.json",                 // a list, not a card
		"/123/cards/abc.json",                         // not a card number
	}
	for _, location := range refused {
		if got, ok := createdCardNumber(ac, location); ok {
			t.Errorf("createdCardNumber(%q) = %q, want no card", location, got)
		}
	}
}

func TestCardCreateFollowsLocationToTheCreatedCard(t *testing.T) {
	// A 201 that sends no card back, as an empty body or as JSON null.
	for name, body := range map[string]string{"empty body": "", "null body": "null"} {
		t.Run(name, func(t *testing.T) {
			mock := NewMockClient()
			mock.OnGet("/cards/42", &client.APIResponse{StatusCode: 200, Data: map[string]any{
				"id": "c1", "number": 42, "title": "New Card",
			}})
			result := SetTestModeWithSDK(mock)
			defer resetTest()
			// Answer the create with the bare 201, before the server starts.
			testHTTPServer.Close()
			delegate := mockHandler(mock)
			testHTTPServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					delegate.ServeHTTP(w, r)
					return
				}
				w.Header().Set("Location", "/123/cards/42.json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(body))
			}))
			SetTestSDK(testHTTPServer.URL)
			SetTestConfig("token", "123", testHTTPServer.URL)
			useNumericAccount()

			cardCreateBoard = "123"
			cardCreateTitle = "New Card"
			err := cardCreateCmd.RunE(cardCreateCmd, []string{})
			cardCreateBoard = ""
			cardCreateTitle = ""

			assertExitCode(t, err, 0)
			data, _ := result.Response.Data.(map[string]any)
			if data["title"] != "New Card" {
				t.Fatalf("data = %v, want the card read from the Location", result.Response.Data)
			}
		})
	}
}

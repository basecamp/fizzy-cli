package commands

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"

	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// createdCardNumber reads the number of the card a 201's Location names.
// Fizzy writes it as the card's path ("/<account>/cards/42.json"), so a
// relative Location is read against the origin of the base URL the SDK sends
// to. The SDK's resolver does the reading: a Location that isn't a card in
// this client's account on this client's Fizzy names no card.
func createdCardNumber(ac *fizzy.AccountClient, location string) (string, bool) {
	ref, ok := resolveLocation(ac, location)
	if !ok || ref.Kind != fizzy.ResourceKindCard {
		return "", false
	}
	return ref.Param("cardNumber")
}

// resolveLocation resolves a Location header, absolute or a path, to the
// modeled read it addresses.
func resolveLocation(ac *fizzy.AccountClient, location string) (*fizzy.ResourceRef, bool) {
	if ac == nil || sdk == nil {
		return nil, false
	}
	link := location
	if strings.HasPrefix(location, "/") && !strings.HasPrefix(location, "//") {
		base, err := url.Parse(sdk.Config().BaseURL)
		if err != nil || base.Scheme == "" || base.Host == "" {
			return nil, false
		}
		link = base.Scheme + "://" + base.Host + location
	}
	resolved, err := ac.ResolveURL(link)
	if err != nil || resolved.Outcome != fizzy.ResolvedResource || resolved.Resource == nil {
		return nil, false
	}
	return resolved.Resource, true
}

// createdWithoutBody reports whether a create answered 201 Created with an
// empty body. The request succeeded; only decoding the missing body failed, so
// failing the command would invite a retry that creates a second resource.
func createdWithoutBody(resp *fizzy.Response) bool {
	return resp != nil && resp.StatusCode == http.StatusCreated && len(bytes.TrimSpace(resp.Data)) == 0
}

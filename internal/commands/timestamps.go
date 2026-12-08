package commands

import (
	"fmt"
	"strings"
	"time"

	"github.com/basecamp/fizzy-cli/internal/errors"
)

// createdAtLayouts are the forms --created-at accepts. The SDK now types the
// field as time.Time, so the value is parsed here rather than handed to the
// server as a string: an RFC 3339 instant (fractional seconds optional), or a
// calendar date, read as midnight UTC.
var createdAtLayouts = []string{time.RFC3339Nano, time.DateOnly}

// parseCreatedAt parses a --created-at value. An unset flag (the empty
// string) is the zero time, which the SDK omits from the request. Anything
// else must be a timestamp the request can carry: the zero instant would be
// omitted just the same, and an offset outside ±24h parses but can't be
// marshaled, so both are refused here, before any attachment uploads.
func parseCreatedAt(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	trimmed := strings.TrimSpace(value)
	for _, layout := range createdAtLayouts {
		if t, err := time.Parse(layout, trimmed); err == nil && sendableCreatedAt(t) {
			return t, nil
		}
	}
	return time.Time{}, errors.NewInvalidArgsError(fmt.Sprintf(
		"--created-at must be an RFC 3339 timestamp (2026-01-31T09:30:00Z) or a date (2026-01-31), got %q", value))
}

func sendableCreatedAt(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	_, err := t.MarshalJSON()
	return err == nil
}

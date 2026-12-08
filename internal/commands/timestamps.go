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
// marshaled, so both are refused here, before any attachment uploads. Go
// also accepts offset minutes of 60 or more and carries them into the hour
// (+05:60 becomes +06:00), so those are refused rather than shifted.
func parseCreatedAt(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	// RFC 3339 allows a lowercase "t" and "z"; Go's layouts want them upper.
	trimmed := strings.ToUpper(strings.TrimSpace(value))
	for _, layout := range createdAtLayouts {
		if t, err := time.Parse(layout, trimmed); err == nil && sendableCreatedAt(t) && validOffsetMinutes(trimmed) {
			return t, nil
		}
	}
	return time.Time{}, errors.NewInvalidArgsError(fmt.Sprintf(
		"--created-at must be an RFC 3339 timestamp (2026-01-31T09:30:00Z) or a date (2026-01-31), got %q", value))
}

// validOffsetMinutes reports whether a numeric zone offset's minutes, the
// value's last two characters after a "+hh:" or "-hh:", are below 60.
func validOffsetMinutes(value string) bool {
	n := len(value)
	if n < 6 || value[n-3] != ':' || (value[n-6] != '+' && value[n-6] != '-') {
		return true
	}
	return value[n-2:] < "60"
}

func sendableCreatedAt(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	_, err := t.MarshalJSON()
	return err == nil
}

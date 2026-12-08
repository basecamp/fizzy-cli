package commands

import (
	"strings"
	"time"

	"github.com/basecamp/fizzy-cli/internal/errors"
)

// createdAtLayouts are the forms --created-at accepts. The SDK now types the
// field as time.Time, so the value is parsed here rather than handed to the
// server as a string: an RFC 3339 instant (fractional seconds optional), or a
// calendar date, read as midnight UTC.
var createdAtLayouts = []string{time.RFC3339Nano, time.DateOnly}

// parseCreatedAt parses a --created-at value. An empty value is the zero
// time, which the SDK omits from the request.
func parseCreatedAt(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	for _, layout := range createdAtLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.NewInvalidArgsError(
		"--created-at must be an RFC 3339 timestamp (2026-01-31T09:30:00Z) or a date (2026-01-31), got " + value)
}

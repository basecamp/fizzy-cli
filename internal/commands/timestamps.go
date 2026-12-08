package commands

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/basecamp/fizzy-cli/internal/errors"
	"github.com/spf13/cobra"
)

// createdAtLayouts are the forms --created-at accepts. The SDK now types the
// field as time.Time, so the value is parsed here rather than handed to the
// server as a string: an RFC 3339 instant (fractional seconds optional), or a
// calendar date, read as midnight UTC.
var createdAtLayouts = []string{time.RFC3339Nano, time.DateOnly}

// createdAtGrammar is RFC 3339's date-time (section 5.6), uppercased, or a
// bare full-date. time.Parse is laxer than RFC 3339 (a one-digit hour, a comma
// before the fraction, offset minutes of 60 carried into the hour), so a value
// must match this first. Field ranges beyond digit counts are left to
// time.Parse, except the offset minutes, which it would carry.
var createdAtGrammar = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:[0-5]\d))?$`)

// parseCreatedAt parses a --created-at value. An omitted flag is the zero
// time, which the SDK omits from the request. A flag given, even blank (an
// empty shell variable, say), must be a timestamp the request can carry: the zero instant would be
// omitted just the same, and an offset outside ±24h parses but can't be
// marshaled, so both are refused here, before any attachment uploads.
func parseCreatedAt(cmd *cobra.Command, value string) (time.Time, error) {
	if value == "" && !cmd.Flags().Changed("created-at") {
		return time.Time{}, nil
	}
	// RFC 3339 allows a lowercase "t" and "z"; Go's layouts want them upper.
	trimmed := strings.ToUpper(strings.TrimSpace(value))
	if createdAtGrammar.MatchString(trimmed) {
		for _, layout := range createdAtLayouts {
			if t, err := time.Parse(layout, trimmed); err == nil && sendableCreatedAt(t) {
				return t, nil
			}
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

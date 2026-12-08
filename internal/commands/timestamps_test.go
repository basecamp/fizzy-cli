package commands

import (
	"testing"
	"time"

	"github.com/basecamp/cli/output"
	"github.com/spf13/cobra"
)

// createdAtCmd is a command carrying a --created-at flag, set when given is
// true, so parseCreatedAt can tell an omitted flag from a blank one.
func createdAtCmd(t *testing.T, value string, given bool) *cobra.Command {
	t.Helper()
	cmd := &cobra.Command{}
	cmd.Flags().String("created-at", "", "")
	if given {
		if err := cmd.Flags().Set("created-at", value); err != nil {
			t.Fatal(err)
		}
	}
	return cmd
}

func TestParseCreatedAt(t *testing.T) {
	cases := []struct {
		in   string
		want time.Time
	}{
		{"", time.Time{}},
		{"2020-01-01T00:00:00Z", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"2020-01-01T08:30:15.250Z", time.Date(2020, 1, 1, 8, 30, 15, 250_000_000, time.UTC)},
		{"2020-01-01T08:30:15-05:00", time.Date(2020, 1, 1, 13, 30, 15, 0, time.UTC)},
		{"2020-01-01", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"2020-01-01T10:00:00+05:30", time.Date(2020, 1, 1, 4, 30, 0, 0, time.UTC)},
		{"2020-01-01t00:00:00z", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
		{" 2020-01-01 ", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got, err := parseCreatedAt(createdAtCmd(t, c.in, c.in != ""), c.in)
		if err != nil {
			t.Fatalf("parseCreatedAt(%q): %v", c.in, err)
		}
		if !got.Equal(c.want) {
			t.Errorf("parseCreatedAt(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseCreatedAtRejectsUnparsable(t *testing.T) {
	for _, in := range []string{"yesterday", "2020-01-01 10:00", "01/02/2020", "2020-01-01T10:00:00",
		// Given but empty or blank, the zero instant, and an offset that parses but can't
		// be marshaled: each would otherwise be dropped or fail after uploads.
		"", " ", "0001-01-01T00:00:00Z", "0001-01-01", "2020-01-01T00:00:00+24:00", "2020-01-01T00:00:00-24:00", "2026-01-31T09:30:00+05:60", "2026-01-31T9:30:00Z", "2026-01-31T09:30:00,5Z"} {
		_, err := parseCreatedAt(createdAtCmd(t, in, true), in)
		e, ok := err.(*output.Error)
		if !ok || e.Code != output.CodeUsage {
			t.Errorf("parseCreatedAt(%q) = %v, want a usage error", in, err)
		}
	}
}

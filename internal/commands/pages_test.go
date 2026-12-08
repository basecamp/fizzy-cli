package commands

import (
	"context"
	"errors"
	"testing"

	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

func TestReadAllPagesFollowsContinuations(t *testing.T) {
	pages := map[string]*fizzy.Page[int]{
		"":   {Items: []int{1, 2}, Next: "p2"},
		"p2": {Items: []int{3}, Next: "p3"},
		"p3": {Items: []int{}},
	}
	var seen []string
	items, err := readAllPages(context.Background(), func(_ context.Context, continuation string) (*fizzy.Page[int], error) {
		seen = append(seen, continuation)
		return pages[continuation], nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0] != 1 || items[2] != 3 {
		t.Errorf("items = %v, want [1 2 3]", items)
	}
	if len(seen) != 3 || seen[1] != "p2" || seen[2] != "p3" {
		t.Errorf("continuations = %q, want each page's Next handed back verbatim", seen)
	}
}

func TestReadAllPagesStopsOnError(t *testing.T) {
	boom := errors.New("boom")
	calls := 0
	_, err := readAllPages(context.Background(), func(_ context.Context, continuation string) (*fizzy.Page[int], error) {
		calls++
		if continuation == "" {
			return &fizzy.Page[int]{Items: []int{1}, Next: "p2"}, nil
		}
		return nil, boom
	})
	if !errors.Is(err, boom) || calls != 2 {
		t.Errorf("err = %v after %d calls, want boom after 2", err, calls)
	}
}

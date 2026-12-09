package commands

import (
	"context"
	"fmt"

	fizzy "github.com/basecamp/fizzy-sdk/go/pkg/fizzy"
)

// maxPageWalk bounds readAllPages as the SDK bounds GetAll.
const maxPageWalk = fizzy.DefaultMaxPages

// readAllPages walks one of the SDK's page siblings (Boards().ListPage,
// Comments().ListPage, ...) to the last page, handing each continuation back
// verbatim, and returns every item, typed. It is for reads the CLI consumes
// itself; output that echoes the API keeps the raw GetAll path.
func readAllPages[T any](ctx context.Context, read func(ctx context.Context, continuation string) (*fizzy.Page[T], error)) ([]T, error) {
	var items []T
	next := ""
	for range maxPageWalk {
		page, err := read(ctx, next)
		if err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if !page.HasNext() {
			return items, nil
		}
		next = page.Next
	}
	return nil, fmt.Errorf("stopped after %d pages without reaching the last", maxPageWalk)
}

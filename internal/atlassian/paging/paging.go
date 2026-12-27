// Package paging reads the lists of Jira that are paged with nextPageToken.
// They give neither a total nor an offset.
package paging

import (
	"errors"
	"fmt"
)

const (
	// MaxItems is the most items that one call returns, whatever limit it asks
	// for: a larger one would mean many requests to Jira in a row. The CLI, the
	// MCP tools and REST share it, because the services apply it.
	MaxItems = 1000
	// PageSize is the most that one request asks for. Jira may return less.
	PageSize = 100
	// maxPages is a guard against a list that never ends.
	maxPages = 1000
)

// Page is one page of a list.
type Page[T any] struct {
	Items []T
	Next  string // token of the next page, "" if there is none
	Last  *bool  // isLast, nil if Jira does not say it
}

// Collect reads pages until it has limit items or there are no more. more says
// that Jira has other items after them. A failure in any page is an error: a
// part of the list is never returned as if it were all of it.
func Collect[T any](limit int, read func(token string, size int) (Page[T], error)) (items []T, more bool, err error) {
	items = []T{}
	seen := map[string]bool{}
	token := ""
	for n := 1; n <= maxPages; n++ {
		p, err := read(token, min(limit-len(items), PageSize))
		if err != nil {
			if n > 1 {
				err = fmt.Errorf("page %d of the results: %w", n, err)
			}
			return nil, false, err
		}
		items = append(items, p.Items...)
		last := p.Next == ""
		if p.Last != nil {
			last = *p.Last
		}
		switch {
		case len(items) > limit:
			return items[:limit], true, nil
		case last:
			return items, false, nil
		case len(items) == limit:
			return items, true, nil
		case p.Next == "":
			return nil, false, errors.New("Jira says that there are more results and gives no token for the next page")
		case seen[p.Next]:
			return nil, false, errors.New("Jira repeated the token of a page of the results: the list cannot be completed")
		}
		token = p.Next
		seen[token] = true
	}
	return nil, false, fmt.Errorf("the results have more than %d pages: use a smaller limit or a narrower search", maxPages)
}

// Total is how many items the list has, or nil if more follow: Jira does not
// say how many.
func Total(shown int, more bool) *int {
	if more {
		return nil
	}
	return &shown
}

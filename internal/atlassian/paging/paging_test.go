package paging

import (
	"strconv"
	"strings"
	"testing"
)

// Each page has a new token and nothing in it.
func TestCollectStopsInAListThatNeverEnds(t *testing.T) {
	n := 0
	items, _, err := Collect(5, func(string, int) (Page[int], error) {
		n++
		return Page[int]{Next: strconv.Itoa(n)}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "more than 1000 pages") || items != nil || n != maxPages {
		t.Errorf("%v %v after %d requests", items, err, n)
	}
}

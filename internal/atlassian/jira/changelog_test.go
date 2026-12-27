package jira_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

// changelogServer has total changes, oldest first, and gives at most 100 in a page.
func changelogServer(t *testing.T, total int, calls *int) *jira.JiraService {
	return newJira(t, func(w http.ResponseWriter, r *http.Request) {
		*calls++
		if r.URL.Path != "/rest/api/3/issue/A-1/changelog" {
			t.Errorf("path %s", r.URL.Path)
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("startAt"))
		size, _ := strconv.Atoi(r.URL.Query().Get("maxResults"))
		var values []string
		for i := start; i < min(total, start+min(size, 100)); i++ {
			values = append(values, fmt.Sprintf(`{"id":"%d","author":{"displayName":"Ana"},"created":"2026-12-01T10:00:00.000-0300","items":[{"field":"status","fromString":"To Do","toString":"Done"},{"field":"assignee","from":null,"to":"x"}]}`, i))
		}
		fmt.Fprintf(w, `{"startAt":%d,"maxResults":100,"total":%d,"values":[%s]}`, start, total, strings.Join(values, ","))
	})
}

func TestIssueChangelogReturnsTheLastChanges(t *testing.T) {
	for _, c := range []struct{ total, max, first, count, calls int }{
		{0, 50, 0, 0, 1}, {3, 50, 0, 3, 1}, {80, 10, 70, 10, 1}, {250, 50, 200, 50, 2}, {250, 1000, 0, 250, 3}, {150, 100, 50, 100, 2},
	} {
		calls := 0
		got, total, err := changelogServer(t, c.total, &calls).GetChangelog(context.Background(), "A-1", c.max)
		if err != nil || total != c.total || len(got) != c.count || got == nil || calls != c.calls {
			t.Errorf("%+v: %d changes, total %d, %d calls, %v", c, len(got), total, calls, err)
			continue
		}
		for i, ch := range got {
			if ch.ID != strconv.Itoa(c.first+i) {
				t.Errorf("%+v: change %d is %s", c, i, ch.ID)
				break
			}
		}
	}
	calls := 0
	got, _, _ := changelogServer(t, 1, &calls).GetChangelog(context.Background(), "A-1", 5)
	if ch := got[0]; ch.Author != "Ana" || ch.Created.Hour() != 13 || ch.Items[0] != (jira.ChangeItem{Field: "status", From: "To Do", To: "Done"}) || ch.Items[1].To != "x" {
		t.Errorf("%+v", ch)
	}
	if _, _, err := newJira(t, http.NotFound).GetChangelog(context.Background(), "A-1", 5); !errors.Is(err, jira.ErrNotFound) {
		t.Errorf("%v", err)
	}
}

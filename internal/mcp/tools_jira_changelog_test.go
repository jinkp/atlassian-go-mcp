package mcpserver_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
)

type changelogSvc struct {
	jira.Service
	max int
}

func (s *changelogSvc) GetChangelog(_ context.Context, key string, max int) ([]jira.Change, int, error) {
	s.max = max
	return []jira.Change{{ID: key, Author: "Ana", Created: time.Unix(0, 0).UTC(), Items: []jira.ChangeItem{{Field: "status", From: "To Do", To: "Done"}}}}, 9, nil
}

func TestGetIssueChangelogTool(t *testing.T) {
	svc := &changelogSvc{}
	for asked, want := range map[int]int{0: 50, 3: 3, 9999: 1000} {
		res, _ := mcpserver.ToolGetIssueChangelog(svc)(context.Background(), makeCallToolRequest(map[string]any{"issue_key": "A-1", "max_results": asked}))
		text := getResultText(t, res)
		for _, w := range []string{`"total":9`, `"more_results":true`, `"author":"Ana"`, `"created":"1970-01-01T00:00:00Z"`, `{"field":"status","from":"To Do","to":"Done"}`} {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %s", text, w)
			}
		}
		if svc.max != want {
			t.Errorf("%d: max %d", asked, svc.max)
		}
	}
	if res, _ := mcpserver.ToolGetIssueChangelog(svc)(context.Background(), makeCallToolRequest(nil)); !res.IsError {
		t.Error("issue_key is required")
	}
}

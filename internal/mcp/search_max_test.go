package mcpserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/agile"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
	"github.com/jinkp/atlassian-go-mcp/internal/mcp/features"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Jira has more issues than one call may bring. The tools go through the real
// services: the CLI and REST share that limit.
func TestListTools_MaximumOfOneCall(t *testing.T) {
	for _, c := range []struct{ asked, has, want int }{
		{999, 1500, 999}, {1000, 1500, 1000}, {1001, 1500, 1000}, {1000000, 1500, 1000}, {5000, 1000, 1000}, {5000, 3, 3},
	} {
		requests := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			first, _ := strconv.Atoi(r.URL.Query().Get("nextPageToken"))
			size, _ := strconv.Atoi(r.URL.Query().Get("maxResults"))
			var issues []string
			for n := first; n < min(first+size, c.has); n++ {
				issues = append(issues, fmt.Sprintf(`{"key":"P-%d","fields":{"summary":"s"}}`, n))
			}
			next := ""
			if first+size < c.has {
				next = fmt.Sprintf(`,"nextPageToken":"%d"`, first+size)
			}
			fmt.Fprintf(w, `{"issues":[%s]%s}`, strings.Join(issues, ","), next)
		}))
		for tool, handler := range map[string]server.ToolHandlerFunc{
			"search": mcpserver.ToolSearchJiraIssues(jira.NewService(srv.Client(), srv.URL)),
			"epics":  mcpserver.ToolGetJiraEpics(jira.NewService(srv.Client(), srv.URL)),
			"sprint": mcpserver.ToolGetJiraSprintIssues(agile.NewService(srv.Client(), srv.URL)),
		} {
			requests = 0
			args := map[string]any{"jql": "project = P", "project_key": "P", "sprint_id": float64(1), "max_results": float64(c.asked)}
			result, err := handler(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}})
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Issues      []any `json:"issues"`
				Total       *int  `json:"total"`
				MaxResults  int   `json:"max_results"`
				MoreResults bool  `json:"more_results"`
			}
			text := result.Content[0].(mcp.TextContent).Text
			if err := json.Unmarshal([]byte(text), &got); err != nil {
				t.Fatalf("%v: %.200s", err, text)
			}
			more := c.has > c.want
			if len(got.Issues) != c.want || got.MaxResults != min(c.asked, 1000) || got.MoreResults != more || (got.Total == nil) != more || requests > 10 {
				t.Errorf("%s, asked %d of %d: %d issues, max_results %d, more_results %v, total %v, %d requests", tool, c.asked, c.has, len(got.Issues), got.MaxResults, got.MoreResults, got.Total, requests)
			}
		}
		srv.Close()
	}
}

func TestListTools_DescriptionsSayTheMaximum(t *testing.T) {
	s := mcpserver.NewAtlassianServer(nil, nil, nil, nil, nil, nil, nil, nil, audit.NewNoopLogger(), features.Parse("jira,agile"))
	for name, narrower := range map[string]string{
		"search_jira_issues": "narrower jql",
		"get_jira_epics":     "search_jira_issues with a narrower jql",
		"get_sprint_issues":  "search_jira_issues with a narrower jql",
	} {
		tool := s.GetTool(name)
		if tool == nil {
			t.Fatalf("%s is not offered", name)
		}
		limit, _ := json.Marshal(tool.Tool.InputSchema.Properties["max_results"])
		if !strings.Contains(tool.Tool.Description, "at most 1000") || !strings.Contains(tool.Tool.Description, narrower) || !strings.Contains(string(limit), "default 50, at most 1000") {
			t.Errorf("%s: %s; max_results: %s", name, tool.Tool.Description, limit)
		}
	}
}

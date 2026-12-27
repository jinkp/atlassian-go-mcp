package mcpserver_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The search of Jira, seen from its two tools: the pages it asks for and what
// the agent is told about the results that it does not get.
func TestSearchTools_Pages(t *testing.T) {
	issue := func(n int) string {
		return fmt.Sprintf(`{"key":"P-%d","fields":{"summary":"s","customfield_10001":"x"}}`, n)
	}
	for _, c := range []struct {
		name  string
		limit int
		pages []string
		asked string
		want  []string
		err   string
	}{
		{"one page", 0, []string{`{"issues":[` + issue(1) + `],"isLast":true}`}, "/50", []string{`"total":1,"start_at":0,"max_results":50,"more_results":false`, `"customfield_10001":"x"`}, ""},
		{"none", 5, []string{`{"issues":[],"isLast":true}`}, "/5", []string{`"issues":[],"total":0,"start_at":0,"max_results":5,"more_results":false`}, ""},
		{"two pages", 5, []string{`{"issues":[` + issue(1) + `],"nextPageToken":"a","isLast":false}`, `{"issues":[` + issue(2) + `],"isLast":true}`}, "/5 a/4", []string{`P-1`, `P-2`, `"total":2,"start_at":0,"max_results":5,"more_results":false`}, ""},
		{"the limit is reached", 1, []string{`{"issues":[` + issue(1) + `],"nextPageToken":"a","isLast":false}`}, "/1", []string{`"total":null,"start_at":0,"max_results":1,"more_results":true`}, ""},
		{"a token that repeats", 5, []string{`{"issues":[` + issue(1) + `],"nextPageToken":"a"}`, `{"issues":[` + issue(2) + `],"nextPageToken":"a"}`}, "/5 a/4", nil, "repeated"},
		{"a failure in the middle", 5, []string{`{"issues":[` + issue(1) + `],"nextPageToken":"a"}`, "429"}, "/5 a/4", nil, "page 2"},
		{"a token that Jira refuses", 5, []string{`{"issues":[` + issue(1) + `],"nextPageToken":"a"}`, "400"}, "/5 a/4", nil, "page 2 of the results: jira: search 400"},
	} {
		for tool, handler := range map[string]func(jira.Service) server.ToolHandlerFunc{"search": mcpserver.ToolSearchJiraIssues, "epics": mcpserver.ToolGetJiraEpics} {
			t.Run(tool+"/"+c.name, func(t *testing.T) {
				var asked, fields []string
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					q := r.URL.Query()
					asked = append(asked, q.Get("nextPageToken")+"/"+q.Get("maxResults"))
					fields = strings.Split(q.Get("fields"), ",")
					if q.Get("jql") == "" || len(asked) > len(c.pages) {
						t.Errorf("unexpected request %s", r.URL)
						w.WriteHeader(http.StatusTeapot)
						return
					}
					body := c.pages[len(asked)-1]
					var status int
					if n, _ := fmt.Sscanf(body, "%d", &status); n == 1 {
						w.WriteHeader(status)
						return
					}
					fmt.Fprint(w, body)
				}))
				defer srv.Close()
				args := map[string]any{"jql": "project = P", "project_key": "P"}
				if c.limit > 0 {
					args["max_results"] = float64(c.limit)
				}
				result, err := handler(jira.NewService(srv.Client(), srv.URL))(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: args}})
				if err != nil {
					t.Fatal(err)
				}
				if got := strings.Join(asked, " "); got != c.asked {
					t.Errorf("requests (token/maxResults) = %q, want %q", got, c.asked)
				}
				// The custom fields are shown, and only *all brings them.
				for _, f := range []string{"*all", "-comment", "-description", "-worklog", "-attachment"} {
					if !slices.Contains(fields, f) {
						t.Errorf("fields = %v lacks %s", fields, f)
					}
				}
				for _, f := range []string{"summary", "status", "issuetype", "assignee", "priority", "labels", "created", "updated"} {
					if slices.Contains(fields, "-"+f) {
						t.Errorf("fields = %v leaves out %s, which is shown", fields, f)
					}
				}
				text := result.Content[0].(mcp.TextContent).Text
				if result.IsError != (c.err != "") || !strings.Contains(text, c.err) {
					t.Errorf("error %v: %s, want %q", result.IsError, text, c.err)
				}
				for _, w := range c.want {
					if !strings.Contains(text, w) {
						t.Errorf("%s lacks %s", text, w)
					}
				}
			})
		}
	}
}

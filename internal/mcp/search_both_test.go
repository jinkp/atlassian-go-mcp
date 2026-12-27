package mcpserver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
	"github.com/jinkp/atlassian-go-mcp/internal/mcp/features"
)

func TestSearchAtlassian(t *testing.T) {
	const issues, pages = "GET /rest/api/3/search/jql", "GET /wiki/rest/api/search"
	f := newFakeAPI(t, map[string]string{
		issues: `{"isLast":false,"nextPageToken":"t","issues":[{"key":"A-1","fields":{"summary":"Login","status":{"name":"Open"},"issuetype":{"name":"Bug"}}}]}`,
		pages:  `{"results":[{"title":"Login page","url":"/spaces/DEV/pages/7","excerpt":"how to","content":{"id":"7","type":"page"}}],"totalSize":9}`,
	})
	text := f.call("search_atlassian", args{"text": `log-in "now" (x)`, "max_results": 1})
	f.has(text, `"jira":{"results":[{"key":"A-1","summary":"Login","status":"Open","type":"Bug"}],"more_results":true}`,
		`"confluence":{"results":[{"id":"7","title":"Login page","type":"page","url":"/wiki/spaces/DEV/pages/7","excerpt":"how to"}],"more_results":true}`)
	slices.Sort(f.calls)
	f.has(f.calls[0], "jql=text+~+%22log-in+now+x%22+ORDER+BY+updated+DESC")
	f.has(f.calls[1], "GET /wiki/rest/api/search?cql=text+~+%22log-in+now+x%22&limit=1")

	f.answer[pages] = "403"
	f.answer[issues] = strings.Replace(f.answer[issues], `"isLast":false,"nextPageToken":"t"`, `"isLast":true`, 1)
	f.has(f.call("search_atlassian", args{"text": "a"}), `"key":"A-1"`, `"confluence":{"error":"confluence: unauthorized`)
	f.answer[issues] = "403"
	f.fails("search_atlassian", args{"text": "a"}, "Jira: ", "Confluence: ")
	f.fails("search_atlassian", args{"text": ` "*" `}, "text")
	f.sent()
}

// Without the Jira module, the tool does not read Jira.
func TestSearchAtlassianOnlyConfluence(t *testing.T) {
	s := mcpserver.NewAtlassianServer(nil, nil, nil, nil, nil, nil, nil, &mockServerConfluenceService{}, audit.NewNoopLogger(), features.Parse("confluence"))
	res, err := s.GetTool("search_atlassian").Handler(t.Context(), makeCallToolRequest(args{"text": "a"}))
	if err != nil || res.IsError {
		t.Fatal(err, res)
	}
	(&fakeAPI{t: t}).has(getResultText(t, res), `"jira":{"error":"the Jira module is not enabled"}`)
}

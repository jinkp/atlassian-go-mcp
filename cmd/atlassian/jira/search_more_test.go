package jira_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	jiracmd "github.com/jinkp/atlassian-go-mcp/cmd/atlassian/jira"
	jirasvc "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

// stdout is still the list of issues; the notice goes to stderr.
func TestSearchCmd_SaysWhenThereAreMore(t *testing.T) {
	for more, want := range map[bool]string{true: "more results: yes (these are the first 1; raise --max-results to get more)\n", false: ""} {
		cmd := jiracmd.NewSearchCmd(&mockJiraService{searchIssuesFunc: func(context.Context, string, int) (*jirasvc.SearchResult, error) {
			return &jirasvc.SearchResult{Issues: []jirasvc.Issue{{Key: "P-1"}}, MaxResults: 1, MoreResults: more}, nil
		}})
		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--jql", "project = P", "--max-results", "1", "-o", "json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var issues []jirasvc.Issue
		if err := json.Unmarshal(out.Bytes(), &issues); err != nil || len(issues) != 1 || errOut.String() != want {
			t.Errorf("more %v: stdout %q (%v), stderr %q", more, out.String(), err, errOut.String())
		}
	}
}

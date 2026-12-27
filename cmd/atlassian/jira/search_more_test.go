package jira_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	jiracmd "github.com/jinkp/atlassian-go-mcp/cmd/atlassian/jira"
	jirasvc "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

// stdout is still the list of issues; the notice goes to stderr.
func TestSearchCmd_SaysWhenThereAreMore(t *testing.T) {
	for _, c := range []struct {
		limit int
		more  bool
		want  string
	}{
		{1, true, "more results: yes (these are the first 1; raise --max-results, at most 1000, to get more)\n"},
		{1000, true, "more results: yes (these are the first 1000, the maximum of one call; to get the others, use a narrower --jql)\n"},
		{1, false, ""},
		{1000, false, ""},
	} {
		cmd := jiracmd.NewSearchCmd(&mockJiraService{searchIssuesFunc: func(context.Context, string, int) (*jirasvc.SearchResult, error) {
			return &jirasvc.SearchResult{Issues: make([]jirasvc.Issue, c.limit), MaxResults: c.limit, MoreResults: c.more}, nil
		}})
		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs([]string{"--jql", "project = P", "--max-results", "5000", "-o", "json"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		var issues []jirasvc.Issue
		if err := json.Unmarshal(out.Bytes(), &issues); err != nil || len(issues) != c.limit || errOut.String() != c.want {
			t.Errorf("limit %d, more %v: %d issues (%v), stderr %q", c.limit, c.more, len(issues), err, errOut.String())
		}
	}
}

func TestSearchCmd_HelpSaysTheMaximum(t *testing.T) {
	if usage := jiracmd.NewSearchCmd(nil).Flag("max-results").Usage; !strings.Contains(usage, "at most 1000") {
		t.Errorf("usage of --max-results: %q", usage)
	}
}

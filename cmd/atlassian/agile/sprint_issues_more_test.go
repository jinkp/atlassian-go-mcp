package agile_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	agilecmd "github.com/jinkp/atlassian-go-mcp/cmd/atlassian/agile"
	agilesvc "github.com/jinkp/atlassian-go-mcp/internal/atlassian/agile"
)

// The notice goes to stderr: stdout stays a document that a script can read.
func TestSprintIssuesCmd_SaysWhenThereAreMore(t *testing.T) {
	for _, more := range []bool{true, false} {
		for _, format := range []string{"table", "json"} {
			result := &agilesvc.SprintIssueResult{Issues: []agilesvc.SprintIssue{{Key: "P-1"}}, MaxResults: 1, MoreResults: more}
			if !more {
				result.Total = new(1)
			}
			cmd := agilecmd.NewSprintIssuesCmd(&mockAgileService{getSprintIssuesFunc: func(context.Context, int, int) (*agilesvc.SprintIssueResult, error) { return result, nil }})
			var out, errOut bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetArgs([]string{"--sprint-id", "10", "--max-results", "1", "-o", format})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			want := ""
			if more {
				want = "more results: yes (these are the first 1; raise --max-results, at most 1000, to get more)\n"
			}
			if errOut.String() != want || !strings.Contains(out.String(), "P-1") || strings.Contains(out.String(), "more results:") {
				t.Errorf("%s, more %v: stdout %q, stderr %q", format, more, out.String(), errOut.String())
			}
			if format == "json" && !strings.Contains(out.String(), map[bool]string{true: `"more_results": true`, false: `"more_results": false`}[more]) {
				t.Errorf("more %v: %s", more, out.String())
			}
		}
	}
}

func TestSprintIssuesCmd_SaysTheMaximum(t *testing.T) {
	cmd := agilecmd.NewSprintIssuesCmd(&mockAgileService{getSprintIssuesFunc: func(context.Context, int, int) (*agilesvc.SprintIssueResult, error) {
		return &agilesvc.SprintIssueResult{Issues: make([]agilesvc.SprintIssue, 1000), MaxResults: 1000, MoreResults: true}, nil
	}})
	if usage := cmd.Flag("max-results").Usage; !strings.Contains(usage, "at most 1000") {
		t.Errorf("usage of --max-results: %q", usage)
	}
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"--sprint-id", "10", "--max-results", "5000", "-o", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	want := "more results: yes (these are the first 1000, the maximum of one call; to get the others, use a narrower search: atlassian jira search --jql \"sprint = 10 AND ...\")\n"
	if errOut.String() != want {
		t.Errorf("stderr %q, want %q", errOut.String(), want)
	}
}

package mcpserver_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
)

type updateCommentSvc struct {
	jira.Service
	calls int
	lose  bool
}

func (s *updateCommentSvc) UpdateComment(_ context.Context, key, id, body string, loseFormat bool) (before, now *jira.Comment, err error) {
	s.calls++
	s.lose = loseFormat
	return &jira.Comment{ID: id, Body: "old of " + key}, &jira.Comment{ID: id, Body: body}, nil
}

func TestUpdateIssueCommentTool(t *testing.T) {
	svc, log := &updateCommentSvc{}, &bytes.Buffer{}
	tool := mcpserver.ToolUpdateIssueComment(svc, audit.NewJSONLogger(log))
	args := map[string]any{"issue_key": "A-1", "comment_id": "10", "body": "new text"}

	t.Setenv("ENABLE_WRITE", "")
	if res, _ := tool(context.Background(), makeCallToolRequest(args)); !res.IsError || svc.calls != 0 {
		t.Errorf("without ENABLE_WRITE: %+v", res)
	}
	t.Setenv("ENABLE_WRITE", "true")
	res, _ := tool(context.Background(), makeCallToolRequest(args))
	text := getResultText(t, res)
	if res.IsError || !strings.Contains(text, `"previous_body":"old of A-1"`) || !strings.Contains(text, `"body":"new text"`) {
		t.Error(text)
	}
	if l := log.String(); !strings.Contains(l, "update_issue_comment") || strings.Contains(l, "new text") {
		t.Errorf("log %s", l)
	}
	if svc.lose {
		t.Error("lose_format must be false by default")
	}
	args["lose_format"] = true
	if _, _ = tool(context.Background(), makeCallToolRequest(args)); !svc.lose {
		t.Error("lose_format was not used")
	}
	delete(args, "lose_format")
	for k := range args {
		less := map[string]any{"issue_key": "A-1", "comment_id": "10", "body": "new text"}
		delete(less, k)
		if res, _ := tool(context.Background(), makeCallToolRequest(less)); !res.IsError {
			t.Errorf("%s is required", k)
		}
	}
}

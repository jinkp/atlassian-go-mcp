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

type attachmentSvc struct {
	jira.Service
	calls []string
}

var anAttachment = jira.Attachment{ID: "5", Filename: "a.txt", Size: 3, Author: "Ana"}

func (s *attachmentSvc) ListAttachments(_ context.Context, key string) ([]jira.Attachment, error) {
	s.calls = append(s.calls, "list "+key)
	return []jira.Attachment{anAttachment}, nil
}

func (s *attachmentSvc) DownloadAttachment(_ context.Context, id, folder string) (*jira.Attachment, string, error) {
	s.calls = append(s.calls, "download "+id+" "+folder)
	return &anAttachment, folder + "/a.txt", nil
}

func (s *attachmentSvc) AddAttachment(_ context.Context, key, path string) (*jira.Attachment, error) {
	s.calls = append(s.calls, "add "+key+" "+path)
	return &anAttachment, nil
}

func TestGetIssueAttachmentTool(t *testing.T) {
	for _, c := range []struct {
		args       map[string]any
		call, want string
	}{
		{map[string]any{"issue_key": "A-1"}, "list A-1", `[{"id":"5","filename":"a.txt","size":3,"author":"Ana"}]`},
		{map[string]any{"attachment_id": "5", "folder": "/f"}, "download 5 /f", `"path":"/f/a.txt"`},
		{map[string]any{"attachment_id": "5"}, "", "folder"},
		{map[string]any{"folder": "/f"}, "", "attachment_id"},
		{nil, "", "issue_key"},
	} {
		svc := &attachmentSvc{}
		res, _ := mcpserver.ToolGetIssueAttachment(svc)(context.Background(), makeCallToolRequest(c.args))
		if got := strings.Join(svc.calls, ","); got != c.call || res.IsError != (c.call == "") || !strings.Contains(getResultText(t, res), c.want) {
			t.Errorf("%v: calls %s, %s", c.args, got, getResultText(t, res))
		}
	}
}

func TestAddIssueAttachmentTool(t *testing.T) {
	svc, log := &attachmentSvc{}, &bytes.Buffer{}
	tool := mcpserver.ToolAddIssueAttachment(svc, audit.NewJSONLogger(log))
	req := makeCallToolRequest(map[string]any{"issue_key": "A-1", "path": "/f/a.txt"})
	t.Setenv("ENABLE_WRITE", "")
	if res, _ := tool(context.Background(), req); !res.IsError || len(svc.calls) != 0 {
		t.Errorf("without ENABLE_WRITE: %+v", res)
	}
	t.Setenv("ENABLE_WRITE", "true")
	res, _ := tool(context.Background(), req)
	if res.IsError || strings.Join(svc.calls, ",") != "add A-1 /f/a.txt" || !strings.Contains(getResultText(t, res), `"id":"5"`) || !strings.Contains(log.String(), "add_issue_attachment") {
		t.Errorf("%v %+v %s", svc.calls, res, log)
	}
	if res, _ := tool(context.Background(), makeCallToolRequest(map[string]any{"issue_key": "A-1"})); !res.IsError {
		t.Error("path is required")
	}
}

package mcpserver_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	"github.com/jinkp/atlassian-go-mcp/internal/localfiles"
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

func (s *attachmentSvc) DownloadAttachment(_ context.Context, id string, folder *os.Root) (*jira.Attachment, string, error) {
	s.calls = append(s.calls, "download "+id+" "+filepath.Base(folder.Name()))
	return &anAttachment, "a.txt", nil
}

func (s *attachmentSvc) AddAttachment(_ context.Context, key string, f *os.File) (*jira.Attachment, error) {
	s.calls = append(s.calls, "add "+key+" "+filepath.Base(f.Name()))
	return &anAttachment, nil
}

// project is a folder with files that the tools can use.
func project(t *testing.T) (string, *localfiles.Dirs) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"f/a.txt", "f/.env"} {
		path := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("abc"), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return dir, localfiles.New(dir, "")
}

func TestGetIssueAttachmentTool(t *testing.T) {
	dir, files := project(t)
	for _, c := range []struct {
		args       map[string]any
		call, want string
	}{
		{map[string]any{"issue_key": "A-1"}, "list A-1", `[{"id":"5","filename":"a.txt","size":3,"author":"Ana"}]`},
		{map[string]any{"attachment_id": "5", "folder": filepath.Join(dir, "f")}, "download 5 f", `a.txt"}`},
		{map[string]any{"issue_key": "A-1", "attachment_id": "5", "folder": filepath.Join(dir, "f")}, "list A-1,download 5 f", `a.txt"}`},
		{map[string]any{"issue_key": "A-1", "attachment_id": "6", "folder": filepath.Join(dir, "f")}, "list A-1", "attachment 6 is not of A-1"},
		{map[string]any{"issue_key": "A-1", "attachment_id": "5"}, "", "give both attachment_id and folder"},
		{map[string]any{"attachment_id": "5", "folder": t.TempDir()}, "", localfiles.EnvDirs},
		{map[string]any{"attachment_id": "5"}, "", "folder"},
		{map[string]any{"folder": "/f"}, "", "attachment_id"},
		{nil, "", "issue_key"},
	} {
		svc := &attachmentSvc{}
		res, _ := mcpserver.ToolGetIssueAttachment(svc, files)(context.Background(), makeCallToolRequest(c.args))
		if got := strings.Join(svc.calls, ","); got != c.call || res.IsError == strings.Contains(getResultText(t, res), `"id"`) || !strings.Contains(getResultText(t, res), c.want) {
			t.Errorf("%v: calls %s, %s", c.args, got, getResultText(t, res))
		}
	}
}

func TestAddIssueAttachmentTool(t *testing.T) {
	dir, files := project(t)
	svc, log := &attachmentSvc{}, &bytes.Buffer{}
	tool := mcpserver.ToolAddIssueAttachment(svc, files, audit.NewJSONLogger(log))
	req := makeCallToolRequest(map[string]any{"issue_key": "A-1", "path": filepath.Join(dir, "f", "a.txt")})
	t.Setenv("ENABLE_WRITE", "")
	if res, _ := tool(context.Background(), req); !res.IsError || len(svc.calls) != 0 {
		t.Errorf("without ENABLE_WRITE: %+v", res)
	}
	t.Setenv("ENABLE_WRITE", "true")
	res, _ := tool(context.Background(), req)
	if res.IsError || strings.Join(svc.calls, ",") != "add A-1 a.txt" || !strings.Contains(getResultText(t, res), `"id":"5"`) || !strings.Contains(log.String(), "add_issue_attachment") {
		t.Errorf("%v %+v %s", svc.calls, res, log)
	}
	if res, _ := tool(context.Background(), makeCallToolRequest(map[string]any{"issue_key": "A-1"})); !res.IsError {
		t.Error("path is required")
	}
	// refused before Jira is called, and in the log
	log.Reset()
	for path, want := range map[string]string{filepath.Join(t.TempDir(), "k.txt"): localfiles.EnvDirs, filepath.Join(dir, "f", ".env"): "secrets"} {
		res, _ := tool(context.Background(), makeCallToolRequest(map[string]any{"issue_key": "A-1", "path": path}))
		if !res.IsError || !strings.Contains(getResultText(t, res), want) || len(svc.calls) != 1 {
			t.Errorf("%s: %s, %v", path, getResultText(t, res), svc.calls)
		}
	}
	if strings.Count(log.String(), "add_issue_attachment") != 2 {
		t.Errorf("log %s", log)
	}
}

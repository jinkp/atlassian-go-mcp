package mcpserver_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
)

type reviewSvc struct {
	bitbucket.BitbucketService
	calls int
}

func (s *reviewSvc) RequestChanges(_ context.Context, ws, repo string, id int) error {
	if s.calls++; ws != "w" || repo != "r" || id != 7 {
		return bitbucket.ErrNotFound
	}
	return nil
}

func TestBitbucketRequestChangesTool(t *testing.T) {
	svc, log := &reviewSvc{}, &bytes.Buffer{}
	tool := mcpserver.ToolBitbucketRequestChanges(svc, audit.NewJSONLogger(log))
	req := makeCallToolRequest(map[string]any{"workspace": "w", "repo": "r", "pr_id": 7})

	t.Setenv("ENABLE_WRITE", "")
	if res, _ := tool(context.Background(), req); !res.IsError || svc.calls != 0 {
		t.Errorf("without ENABLE_WRITE: %+v, %d calls", res, svc.calls)
	}
	t.Setenv("ENABLE_WRITE", "true")
	res, _ := tool(context.Background(), req)
	if res.IsError || !strings.Contains(getResultText(t, res), "PR #7") || !strings.Contains(log.String(), "bb_request_changes") {
		t.Errorf("%+v, log %s", res, log)
	}
}

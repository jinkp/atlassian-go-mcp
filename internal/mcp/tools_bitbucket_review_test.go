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

type myPRsSvc struct {
	bitbucket.BitbucketService
	max int
}

func (s *myPRsSvc) ListMyPullRequests(_ context.Context, ws, state string, max int) ([]bitbucket.PullRequest, bool, error) {
	s.max = max
	return []bitbucket.PullRequest{{ID: 5, Title: ws + state}}, true, nil
}

func TestBitbucketMyPRsTool(t *testing.T) {
	t.Setenv("BITBUCKET_WORKSPACE", "w")
	t.Setenv("BITBUCKET_REPO", "") // no repository is needed
	svc := &myPRsSvc{}
	for asked, want := range map[int]int{0: 50, 7: 7, 5000: 1000} {
		res, _ := mcpserver.ToolBitbucketMyPRs(svc)(context.Background(), makeCallToolRequest(map[string]any{"state": "OPEN", "max_results": asked}))
		text := getResultText(t, res)
		if res.IsError || svc.max != want || !strings.Contains(text, `"title":"wOPEN"`) || !strings.Contains(text, `"more_results":true`) {
			t.Errorf("%d: max %d, %s", asked, svc.max, text)
		}
	}
}

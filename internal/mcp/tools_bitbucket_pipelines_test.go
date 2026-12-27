package mcpserver_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
)

type pipelineSvc struct {
	bitbucket.BitbucketService
	max   int
	start bool
}

func (s *pipelineSvc) ListPipelineSteps(_ context.Context, ws, repo, id string) ([]bitbucket.PipelineStep, error) {
	return []bitbucket.PipelineStep{{UUID: ws + repo + id, Name: "Build"}}, nil
}

func (s *pipelineSvc) GetPipelineStepLog(_ context.Context, _, _, _, step string, max int, start bool) (*bitbucket.StepLog, error) {
	s.max, s.start = max, start
	return &bitbucket.StepLog{Text: "log of " + step, Cut: true, TotalBytes: 99}, nil
}

func TestBitbucketPipelineTools(t *testing.T) {
	svc := &pipelineSvc{}
	args := map[string]any{"workspace": "w", "repo": "r", "pipeline_uuid": "p", "step_uuid": "s"}
	res, err := mcpserver.ToolBitbucketPipelineSteps(svc)(context.Background(), makeCallToolRequest(args))
	if err != nil || res.IsError || !strings.Contains(getResultText(t, res), `"uuid":"wrp"`) {
		t.Errorf("%+v %v", res, err)
	}
	call := func(extra map[string]any) string {
		for k, v := range extra {
			args[k] = v
		}
		res, err := mcpserver.ToolBitbucketPipelineLog(svc)(context.Background(), makeCallToolRequest(args))
		if err != nil {
			t.Fatal(err)
		}
		return getResultText(t, res)
	}
	got := call(nil)
	for _, want := range []string{`"log":"log of s"`, `"cut":true`, `"total_bytes":99`, "the end"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %s", got, want)
		}
	}
	if svc.max != 50_000 || svc.start {
		t.Errorf("by default %d bytes, start %t", svc.max, svc.start)
	}
	call(map[string]any{"max_bytes": 9_000_000, "from": "start"})
	if svc.max != 500_000 || !svc.start {
		t.Errorf("%d bytes, start %t", svc.max, svc.start)
	}
	if got := call(map[string]any{"from": "middle"}); !strings.Contains(got, "from must be") {
		t.Error(got)
	}
	// a secret that Bitbucket did not mask can be in it: the tool says so
	s := mcpserver.NewAtlassianServer(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if d := s.GetTool("bb_pipeline_log").Tool.Description; !strings.Contains(d, "secrets") {
		t.Error(d)
	}
}

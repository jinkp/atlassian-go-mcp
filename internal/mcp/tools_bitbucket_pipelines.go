package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
)

const (
	defaultLogBytes = 50_000
	maxLogBytes     = 500_000
)

// ToolBitbucketPipelineSteps lists the steps of a pipeline.
func ToolBitbucketPipelineSteps(svc bitbucket.BitbucketService) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		ws, repo, err := resolveBitbucketWorkspaceRepo(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		steps, err := svc.ListPipelineSteps(ctx, ws, repo, mcp.ParseString(req, "pipeline_uuid", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return bitbucketJSON(steps)
	}
}

// ToolBitbucketPipelineLog returns the end of the log of a step, or its start.
func ToolBitbucketPipelineLog(svc bitbucket.BitbucketService) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		ws, repo, err := resolveBitbucketWorkspaceRepo(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		from := mcp.ParseString(req, "from", "end")
		if from != "end" && from != "start" {
			return mcp.NewToolResultError("from must be end or start"), nil
		}
		limit := mcp.ParseInt(req, "max_bytes", defaultLogBytes)
		if limit <= 0 {
			limit = defaultLogBytes
		}
		limit = min(limit, maxLogBytes)
		log, err := svc.GetPipelineStepLog(ctx, ws, repo, mcp.ParseString(req, "pipeline_uuid", ""), mcp.ParseString(req, "step_uuid", ""), limit, from == "start")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		out := map[string]any{"log": log.Text, "cut": log.Cut}
		if log.TotalBytes >= 0 {
			out["total_bytes"] = log.TotalBytes
		}
		if log.Cut {
			out["note"] = "this is only the " + from + " of the log: raise max_bytes or change from to see more"
		}
		return bitbucketJSON(out)
	}
}

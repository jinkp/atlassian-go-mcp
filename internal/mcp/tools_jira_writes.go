package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

func addJiraWriteTools(s *server.MCPServer, svc jira.Service, log audit.Logger) {
	s.AddTool(mcp.NewTool("watch_issue",
		mcp.WithDescription("Follow a Jira issue as the owner of the token, or stop following it. Requires ENABLE_WRITE=true."),
		mcp.WithString("issue_key", mcp.Required(), mcp.Description("Issue key, e.g. PROJ-123")),
		mcp.WithBoolean("stop", mcp.Description("Stop following it (default false)"))),
		writeTool(log, "watch_issue", "jira", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			key, err := req.RequireString("issue_key")
			if err != nil {
				return nil, err
			}
			stop := mcp.ParseBoolean(req, "stop", false)
			fields["issue_key"], fields["stop"] = key, stop
			if stop {
				err = svc.UnwatchIssue(ctx, key)
			} else {
				err = svc.WatchIssue(ctx, key)
			}
			return map[string]any{"issue_key": key, "watching": !stop}, err
		}))
}

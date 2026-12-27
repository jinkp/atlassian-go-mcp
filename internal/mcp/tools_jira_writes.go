package mcpserver

import (
	"context"
	"errors"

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
			stop, err := boolArg(req, "stop")
			if err != nil {
				return nil, err
			}
			fields["issue_key"], fields["stop"] = key, stop
			if stop {
				err = svc.UnwatchIssue(ctx, key)
			} else {
				err = svc.WatchIssue(ctx, key)
			}
			return map[string]any{"issue_key": key, "watching": !stop}, err
		}))
	s.AddTool(mcp.NewTool("convert_issue",
		mcp.WithDescription("Convert a Jira issue into a subtask of another one, or a subtask into an issue of its own, in the same project. before is the type, status and parent it had; show it to the user. If the new type does not have the status of the issue, it is refused unless lose_status, and status_changed says that Jira put another one. An issue that becomes a subtask leaves its epic, and a subtask that stops being one leaves its parent. Jira may also drop the values of fields that the new type does not have, and fill its mandatory ones with defaults, and this tool cannot tell which: if the issue has values in fields of its own type, warn the user first. Requires ENABLE_WRITE=true."),
		mcp.WithString("issue_key", mcp.Required(), mcp.Description("Issue key, e.g. PROJ-123")),
		mcp.WithString("issue_type", mcp.Required(), mcp.Description("Name or ID of the new type, e.g. Sub-task or Task")),
		mcp.WithString("parent_key", mcp.Description("Key of the parent. Required to make a subtask")),
		mcp.WithBoolean("lose_status", mcp.Description("Accept that the status changes when the new type does not have it (default false)"))),
		writeTool(log, "convert_issue", "jira", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			key, err := req.RequireString("issue_key")
			if err != nil {
				return nil, err
			}
			lose, err := boolArg(req, "lose_status")
			if err != nil {
				return nil, err
			}
			r := jira.ConvertRequest{Key: key, IssueType: mcp.ParseString(req, "issue_type", ""), ParentKey: mcp.ParseString(req, "parent_key", ""), LoseStatus: lose}
			fields["issue_key"], fields["issue_type"], fields["parent_key"], fields["lose_status"] = r.Key, r.IssueType, r.ParentKey, r.LoseStatus
			if r.IssueType == "" {
				return nil, errors.New("issue_type is required")
			}
			return svc.ConvertIssue(ctx, r)
		}))
}

package mcpserver

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

// ToolUpdateIssueComment replaces the text of a comment. Requires ENABLE_WRITE=true.
func ToolUpdateIssueComment(svc jira.Service, log audit.Logger) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := WriteGuardCheck(); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		key, err := req.RequireString("issue_key")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("issue_key is required: %v", err)), nil
		}
		id, err := req.RequireString("comment_id")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("comment_id is required: %v", err)), nil
		}
		body, err := req.RequireString("body")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("body is required: %v", err)), nil
		}

		before, now, svcErr := svc.UpdateComment(ctx, key, id, body, mcp.ParseBoolean(req, "lose_format", false))
		log.Log(audit.NewEntry("update_issue_comment", "jira",
			map[string]any{"issue_key": key, "comment_id": id}, svcErr))
		if svcErr != nil && before != nil {
			return mcp.NewToolResultError(fmt.Sprintf("%v\nThe text that the comment had before, to show to the user:\n%s", svcErr, before.Body)), nil
		}
		if svcErr != nil {
			return mcp.NewToolResultError(svcErr.Error()), nil
		}
		return jiraJSON(struct {
			commentJSON
			PreviousBody string `json:"previous_body"`
		}{toCommentJSON(*now), before.Body})
	}
}

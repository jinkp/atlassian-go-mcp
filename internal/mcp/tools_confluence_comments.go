package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

func addConfluenceCommentTools(s *server.MCPServer, svc confluence.Service, log audit.Logger) {
	s.AddTool(mcp.NewTool("resolve_confluence_comment",
		mcp.WithDescription("Resolve an inline comment of a Confluence page, or open it again. The comments at the foot of the page cannot be resolved. Requires ENABLE_WRITE=true."),
		mcp.WithString("comment_id", mcp.Required(), mcp.Description("Comment ID, from get_page_inline_comments")),
		mcp.WithBoolean("reopen", mcp.Description("Open it again (default false)"))),
		writeTool(log, "resolve_confluence_comment", "confluence", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			id := mcp.ParseString(req, "comment_id", "")
			reopen, err := boolArg(req, "reopen")
			if err != nil {
				return nil, err
			}
			fields["comment_id"], fields["reopen"] = id, reopen
			return svc.ResolveComment(ctx, id, !reopen)
		}))
	s.AddTool(mcp.NewTool("update_confluence_comment",
		mcp.WithDescription("Replace the whole text of a comment of a Confluence page, of the foot or inline. If the new text loses format, a macro, a mention, a link or an image of the old one, it is refused unless lose_format. previous_body is the text it had before; show it to the user. Requires ENABLE_WRITE=true."),
		mcp.WithString("comment_id", mcp.Required(), mcp.Description("Comment ID, from get_page_footer_comments or get_page_inline_comments")),
		mcp.WithString("body", mcp.Required(), mcp.Description("New text in Confluence storage format (XHTML)")),
		mcp.WithBoolean("lose_format", mcp.Description("Accept that parts of the old text are lost (default false)"))),
		writeTool(log, "update_confluence_comment", "confluence", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			id := mcp.ParseString(req, "comment_id", "")
			lose, err := boolArg(req, "lose_format")
			if err != nil {
				return nil, err
			}
			fields["comment_id"], fields["lose_format"] = id, lose
			out, err := svc.UpdateComment(ctx, id, mcp.ParseString(req, "body", ""), lose)
			if err != nil && out != nil {
				err = &keepsError{err, "The old text of the comment", out.PreviousBody}
			}
			return out, err
		}))
}

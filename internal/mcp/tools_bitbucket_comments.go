package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

func repoArgs(desc string, more ...mcp.ToolOption) []mcp.ToolOption {
	return append([]mcp.ToolOption{
		mcp.WithDescription(desc),
		mcp.WithString("workspace", mcp.Description("Workspace slug (overrides BITBUCKET_WORKSPACE env)")),
		mcp.WithString("repo", mcp.Description("Repository slug (overrides BITBUCKET_REPO env)")),
	}, more...)
}

func addBitbucketCommentTools(s *server.MCPServer, svc bitbucket.BitbucketService, log audit.Logger) {
	prID := mcp.WithNumber("pr_id", mcp.Required(), mcp.Description("Pull request ID"))
	commentID := mcp.WithNumber("comment_id", mcp.Required(), mcp.Description("ID of the comment, from bb_pr_comments"))

	s.AddTool(mcp.NewTool("bb_resolve_pr_comment", repoArgs(
		"Resolve a comment of a Bitbucket pull request, or open it again with reopen. Only a comment that starts a thread, not an answer. Requires ENABLE_WRITE=true.",
		prID, commentID, mcp.WithBoolean("reopen", mcp.Description("true to open again a comment that is resolved (default false)")))...),
		writeTool(log, "bb_resolve_pr_comment", "bitbucket", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			c, err := prCommentArgs(req, fields)
			if err != nil {
				return nil, err
			}
			reopen, err := boolArg(req, "reopen")
			if err != nil {
				return nil, err
			}
			fields["reopen"] = reopen
			if err := svc.ResolvePRComment(ctx, c.workspace, c.repo, c.prID, c.id, reopen); err != nil {
				return nil, err
			}
			return map[string]any{"pr_id": c.prID, "comment_id": c.id, "resolved": !reopen}, nil
		}))

	s.AddTool(mcp.NewTool("bb_update_pr_comment", repoArgs(
		"Replace the whole text of a comment of a Bitbucket pull request. previous_message is the text that it had; show it to the user. Requires ENABLE_WRITE=true.",
		prID, commentID, mcp.WithString("message", mcp.Required(), mcp.Description("The new text of the comment, complete (Markdown)")))...),
		writeTool(log, "bb_update_pr_comment", "bitbucket", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			c, err := prCommentArgs(req, fields)
			if err != nil {
				return nil, err
			}
			before, now, err := svc.UpdatePRComment(ctx, c.workspace, c.repo, c.prID, c.id, mcp.ParseString(req, "message", ""))
			if err != nil && before != nil {
				err = &keepsError{err, "The text that the comment had before", before.Raw()}
			}
			if err != nil {
				return nil, err
			}
			return map[string]any{"pr_id": c.prID, "comment_id": c.id, "message": now.Raw(), "previous_message": before.Raw()}, nil
		}))
}

type prComment struct {
	workspace, repo string
	prID, id        int
}

func prCommentArgs(req mcp.CallToolRequest, fields map[string]any) (c prComment, err error) {
	if c.workspace, c.repo, err = resolveBitbucketWorkspaceRepo(req); err != nil {
		return c, err
	}
	if c.prID, err = requireID(req, "pr_id"); err != nil {
		return c, err
	}
	if c.id, err = requireID(req, "comment_id"); err != nil {
		return c, err
	}
	fields["workspace"], fields["repo"], fields["pr_id"], fields["comment_id"] = c.workspace, c.repo, c.prID, c.id
	return c, nil
}

package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

func addBitbucketBranchTools(s *server.MCPServer, svc bitbucket.BitbucketService, log audit.Logger) {
	s.AddTool(mcp.NewTool("bb_create_branch", repoArgs(
		"Create a branch in a Bitbucket repository. Requires ENABLE_WRITE=true.",
		mcp.WithString("name", mcp.Required(), mcp.Description("Name of the new branch, e.g. feature/login")),
		mcp.WithString("from", mcp.Required(), mcp.Description("Hash of a commit, or name of a branch, where it starts")))...),
		writeTool(log, "bb_create_branch", "bitbucket", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			ws, repo, err := resolveBitbucketWorkspaceRepo(req)
			if err != nil {
				return nil, err
			}
			name, from := mcp.ParseString(req, "name", ""), mcp.ParseString(req, "from", "")
			fields["workspace"], fields["repo"], fields["name"], fields["from"] = ws, repo, name, from
			return svc.CreateBranch(ctx, ws, repo, name, from)
		}))
}

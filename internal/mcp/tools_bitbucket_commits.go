package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/paging"
)

func addBitbucketCommitTools(s *server.MCPServer, svc bitbucket.BitbucketService) {
	s.AddTool(mcp.NewTool("bb_list_commits", repoArgs(
		"List the commits of a Bitbucket repository, the newest first. more_results is true when there are others",
		mcp.WithString("revision", mcp.Description("Branch, tag or hash to start from (default: all the branches)")),
		mcp.WithString("exclude", mcp.Description("Branch, tag or hash whose commits are left out, e.g. main to see what a branch adds")),
		mcp.WithString("path", mcp.Description("Only the commits that changed this file or folder")),
		mcp.WithNumber("max_results", mcp.Description("Most commits to return (default 30, at most 1000)")))...),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			ws, repo, err := resolveBitbucketWorkspaceRepo(req)
			if err != nil {
				return nil, err
			}
			commits, more, err := svc.ListCommits(ctx, ws, repo, bitbucket.CommitQuery{
				Revision: mcp.ParseString(req, "revision", ""), Exclude: mcp.ParseString(req, "exclude", ""), Path: mcp.ParseString(req, "path", ""),
				MaxResults: limitArg(req, 30, paging.MaxItems),
			})
			return map[string]any{"commits": commits, "more_results": more}, err
		}))

	s.AddTool(mcp.NewTool("bb_get_commit", repoArgs(
		"Get a commit of a Bitbucket repository: message, author, parents, and the files that it changed with their added and removed lines",
		mcp.WithString("commit", mcp.Required(), mcp.Description("Hash of the commit")))...),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			ws, repo, err := resolveBitbucketWorkspaceRepo(req)
			if err != nil {
				return nil, err
			}
			return svc.GetCommit(ctx, ws, repo, mcp.ParseString(req, "commit", ""))
		}))
}

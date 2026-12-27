package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
)

func addConfluenceVersionTools(s *server.MCPServer, svc confluence.Service) {
	s.AddTool(mcp.NewTool("get_page_versions",
		mcp.WithDescription("List the versions of a Confluence page, the last one first"),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("Page ID")),
		mcp.WithNumber("limit", mcp.Description("Most versions to list (default 25, at most 250)")),
		mcp.WithString("cursor", mcp.Description("next_cursor of the previous list"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			return svc.GetVersions(ctx, mcp.ParseString(req, "page_id", ""), mcp.ParseInt(req, "limit", 0), mcp.ParseString(req, "cursor", ""))
		}))
	s.AddTool(mcp.NewTool("compare_page_versions",
		mcp.WithDescription("Compare two versions of a Confluence page. In changes, \"- \" is a line that was removed, \"+ \" one that was added, and \"...\" the equal ones that are left out. If truncated is true, there are more changes than the 50 KB that it shows."),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("Page ID")),
		mcp.WithNumber("from", mcp.Required(), mcp.Description("Number of the old version, from get_page_versions")),
		mcp.WithNumber("to", mcp.Description("Number of the new version (default: the current one)"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			from, err := requireID(req, "from")
			if err != nil {
				return nil, err
			}
			to, err := optionalID(req, "to")
			if err != nil {
				return nil, err
			}
			return svc.CompareVersions(ctx, mcp.ParseString(req, "page_id", ""), from, to)
		}))
}

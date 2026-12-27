package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/paging"
)

func addJiraPeopleTools(s *server.MCPServer, svc jira.Service) {
	s.AddTool(mcp.NewTool("get_current_user",
		mcp.WithDescription("Get the Jira user who owns the token: account ID, name, email and time zone")),
		readTool(func(ctx context.Context, _ mcp.CallToolRequest) (any, error) { return svc.GetMyself(ctx) }))

	s.AddTool(mcp.NewTool("search_assignable_users",
		mcp.WithDescription("List the users who can be assigned to a Jira issue, or to a new issue of a project. Jira may leave out some without saying it: if somebody is missing, search by name with query"),
		mcp.WithString("issue_key", mcp.Description("Issue key, e.g. PROJ-123 (this or project_key)")),
		mcp.WithString("project_key", mcp.Description("Project key, e.g. PROJ (this or issue_key)")),
		mcp.WithString("query", mcp.Description("Start of the name or of the email (default: all)")),
		mcp.WithNumber("max_results", mcp.Description("Most users to return (default 50, at most 1000)"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			return svc.SearchAssignable(ctx, mcp.ParseString(req, "issue_key", ""), mcp.ParseString(req, "project_key", ""), mcp.ParseString(req, "query", ""), limitArg(req, 50, paging.MaxItems))
		}))
}

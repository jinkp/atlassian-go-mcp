package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/paging"
)

func addJiraReadTools(s *server.MCPServer, svc jira.Service) {
	s.AddTool(mcp.NewTool("get_issue_worklogs",
		mcp.WithDescription("List the last worklogs of a Jira issue: who logged how much time, when, and the comment. seconds is the sum of the listed ones; if more_results is true, the issue has older ones that are not in it."),
		mcp.WithString("issue_key", mcp.Required(), mcp.Description("Issue key, e.g. PROJ-123")),
		mcp.WithNumber("max_results", mcp.Description("How many of the last ones (default 50, at most 1000)"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			key, err := req.RequireString("issue_key")
			if err != nil {
				return nil, err
			}
			return svc.GetWorklogs(ctx, key, limitArg(req, 50, paging.MaxItems))
		}))
	s.AddTool(mcp.NewTool("get_project_components",
		mcp.WithDescription("List the components of a Jira project"),
		mcp.WithString("project_key", mcp.Required(), mcp.Description("Project key, e.g. PROJ"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			key, err := req.RequireString("project_key")
			if err != nil {
				return nil, err
			}
			return svc.GetComponents(ctx, key)
		}))
	s.AddTool(mcp.NewTool("get_jira_statuses",
		mcp.WithDescription("List the statuses of a Jira project for each issue type, or, without a project, the ones of all the active workflows"),
		mcp.WithString("project_key", mcp.Description("Project key, e.g. PROJ"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			if key := mcp.ParseString(req, "project_key", ""); key != "" {
				return svc.GetProjectStatuses(ctx, key)
			}
			return svc.GetStatuses(ctx)
		}))
	s.AddTool(mcp.NewTool("search_filters",
		mcp.WithDescription("List the saved filters of Jira, with the JQL that search_jira_issues takes. If more_results is true, there are others: give a name."),
		mcp.WithString("name", mcp.Description("Part of the name (default: any)")),
		mcp.WithBoolean("mine", mcp.Description("Only the ones of the owner of the token, and their favourites (default false)")),
		mcp.WithNumber("max_results", mcp.Description("Most filters to return (default 50, at most 100)"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			mine, err := boolArg(req, "mine")
			if err != nil {
				return nil, err
			}
			return svc.SearchFilters(ctx, mcp.ParseString(req, "name", ""), mine, limitArg(req, 50, paging.PageSize))
		}))
}

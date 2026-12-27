package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

func addJiraPeopleTools(s *server.MCPServer, svc jira.Service) {
	s.AddTool(mcp.NewTool("get_current_user",
		mcp.WithDescription("Get the Jira user who owns the token: account ID, name, email and time zone")),
		readTool(func(ctx context.Context, _ mcp.CallToolRequest) (any, error) { return svc.GetMyself(ctx) }))
}

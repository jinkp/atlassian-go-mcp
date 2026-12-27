package mcpserver

import (
	"context"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

func addConfluenceLabelTools(s *server.MCPServer, svc confluence.Service) {
	s.AddTool(mcp.NewTool("get_page_labels",
		mcp.WithDescription("List the labels of a Confluence page"),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("Page ID")),
		mcp.WithNumber("limit", mcp.Description("Most labels to list (default 50, at most 250)")),
		mcp.WithString("cursor", mcp.Description("next_cursor of the previous list"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			return svc.GetLabels(ctx, mcp.ParseString(req, "page_id", ""), mcp.ParseInt(req, "limit", 0), mcp.ParseString(req, "cursor", ""))
		}))
}

func addConfluenceLabelWriteTools(s *server.MCPServer, svc confluence.Service, log audit.Logger) {
	s.AddTool(mcp.NewTool("add_page_labels",
		mcp.WithDescription("Add labels to a Confluence page. It keeps the ones it has. Requires ENABLE_WRITE=true."),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("Page ID")),
		mcp.WithString("labels", mcp.Required(), mcp.Description("Labels separated by commas, without spaces inside, e.g. api,how-to"))),
		writeTool(log, "add_page_labels", "confluence", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			page, labels := mcp.ParseString(req, "page_id", ""), mcp.ParseString(req, "labels", "")
			fields["page_id"], fields["labels"] = page, labels
			has, err := svc.AddLabels(ctx, page, strings.Split(labels, ","))
			return struct {
				PageID string   `json:"page_id"`
				Labels []string `json:"labels"`
			}{page, has}, err
		}))
}

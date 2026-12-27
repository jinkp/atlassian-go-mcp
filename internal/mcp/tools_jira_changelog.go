package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/paging"
)

type changeJSON struct {
	ID      string           `json:"id"`
	Author  string           `json:"author"`
	Created string           `json:"created,omitempty"`
	Items   []changeItemJSON `json:"items"`
}

type changeItemJSON struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// ToolGetIssueChangelog returns the last changes of an issue.
func ToolGetIssueChangelog(svc jira.Service) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		key, err := req.RequireString("issue_key")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("issue_key is required: %v", err)), nil
		}
		limit := mcp.ParseInt(req, "max_results", 50)
		if limit <= 0 {
			limit = 50
		}
		changes, total, svcErr := svc.GetChangelog(ctx, key, min(limit, paging.MaxItems))
		if svcErr != nil {
			return mcp.NewToolResultError(svcErr.Error()), nil
		}
		out := make([]changeJSON, len(changes))
		for i, c := range changes {
			out[i] = changeJSON{ID: c.ID, Author: c.Author, Items: make([]changeItemJSON, len(c.Items))}
			if !c.Created.IsZero() {
				out[i].Created = c.Created.Format(time.RFC3339)
			}
			for j, it := range c.Items {
				out[i].Items[j] = changeItemJSON(it)
			}
		}
		return jiraJSON(map[string]any{"changes": out, "total": total, "more_results": total > len(out)})
	}
}

func jiraJSON(v any) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("serialization error: %v", err)), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

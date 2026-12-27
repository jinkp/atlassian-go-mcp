package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/paging"
)

// foundIn is what one of the two gave, or why it gave nothing.
type foundIn struct {
	Results     any    `json:"results,omitempty"`
	MoreResults *bool  `json:"more_results,omitempty"`
	Error       string `json:"error,omitempty"`
}

type foundIssue struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
	Status  string `json:"status"`
	Type    string `json:"type"`
}

// addSearchBothTool searches in Jira and in Confluence. jiraSvc is nil when the
// Jira module is not enabled.
func addSearchBothTool(s *server.MCPServer, jiraSvc jira.Service, confluenceSvc confluence.Service) {
	s.AddTool(mcp.NewTool("search_atlassian",
		mcp.WithDescription("Search a text in Jira issues and in Confluence at once. If one of the two fails, it has an error in place of its results: tell the user. For anything finer, use search_jira_issues or search_confluence."),
		mcp.WithString("text", mcp.Required(), mcp.Description("Words to look for. Quotes and operators such as * or AND are not used as such")),
		mcp.WithNumber("max_results", mcp.Description("Most results of each one (default 10, at most 100)"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			text, limit := searchWords(mcp.ParseString(req, "text", "")), limitArg(req, 10, paging.PageSize)
			if text == "" {
				return nil, errors.New("text is required, with some word")
			}
			var issues, pages foundIn
			var issuesErr, pagesErr error
			var both sync.WaitGroup
			both.Go(func() { issues, issuesErr = searchIssues(ctx, jiraSvc, text, limit) })
			both.Go(func() { pages, pagesErr = searchPages(ctx, confluenceSvc, text, limit) })
			both.Wait()
			if issuesErr != nil && pagesErr != nil {
				return nil, fmt.Errorf("Jira: %w\nConfluence: %w", issuesErr, pagesErr)
			}
			if issuesErr != nil {
				issues.Error = issuesErr.Error()
			}
			if pagesErr != nil {
				pages.Error = pagesErr.Error()
			}
			return struct {
				Jira       foundIn `json:"jira"`
				Confluence foundIn `json:"confluence"`
			}{issues, pages}, nil
		}))
}

func searchIssues(ctx context.Context, svc jira.Service, text string, limit int) (foundIn, error) {
	if svc == nil {
		return foundIn{}, errors.New("the Jira module is not enabled")
	}
	found, err := svc.SearchIssues(ctx, fmt.Sprintf(`text ~ "%s" ORDER BY updated DESC`, text), limit)
	if err != nil {
		return foundIn{}, err
	}
	out := make([]foundIssue, len(found.Issues))
	for i, is := range found.Issues {
		out[i] = foundIssue{is.Key, is.Summary, is.Status, is.IssueType}
	}
	return foundIn{Results: out, MoreResults: &found.MoreResults}, nil
}

func searchPages(ctx context.Context, svc confluence.Service, text string, limit int) (foundIn, error) {
	found, more, err := svc.SearchText(ctx, text, limit)
	if err != nil {
		return foundIn{}, err
	}
	return foundIn{Results: found, MoreResults: &more}, nil
}

// searchWords leaves the words of a text. The other characters are operators of
// the searches of Jira and Confluence, or would end the text in them.
func searchWords(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return r < ' ' || strings.ContainsRune(" \t\n\"'\\+&|!(){}[]^~*?:/", r)
	})
	kept := words[:0]
	for _, w := range words {
		if w = strings.Trim(w, "-"); w != "" { // a - at the start leaves out the word
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " ")
}

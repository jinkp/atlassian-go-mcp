package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
)

func addConfluencePlaceTools(s *server.MCPServer, svc confluence.Service, log audit.Logger) {
	s.AddTool(mcp.NewTool("move_confluence_page",
		mcp.WithDescription("Move a Confluence page, with the pages below it, to another place or space. before is where it was, and put_back the arguments of this tool that put it back; show them to the user. If same_order is false, it goes back as the last one under its parent; if parent_type is not page, Confluence may refuse it. put_back_note says when going back needs wider_access, because the new place is restricted and the old one is not: ask the user before you use it. A page may be restricted by the ones above it, and it leaves that when it leaves them: if one of them has a restriction and is not above the new place too, or if that cannot be read, it is refused unless wider_access. The permissions of the space are not compared: in another space, other people may see it. Requires ENABLE_WRITE=true."),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("ID of the page to move")),
		mcp.WithString("target_id", mcp.Required(), mcp.Description("ID of the page that gives the new place")),
		mcp.WithString("position", mcp.Description("append: under the target, the last one (default); before or after: next to it")),
		mcp.WithBoolean("lose_place", mcp.Description("Move a page that has no parent, which cannot be put back later (default false)")),
		mcp.WithBoolean("wider_access", mcp.Description("Accept that more people than now may see or edit the page and the ones below it. Ask the user first (default false)"))),
		writeTool(log, "move_confluence_page", "confluence", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			losePlace, err := boolArg(req, "lose_place")
			if err != nil {
				return nil, err
			}
			wider, err := boolArg(req, "wider_access")
			if err != nil {
				return nil, err
			}
			r := confluence.MoveRequest{PageID: mcp.ParseString(req, "page_id", ""), TargetID: mcp.ParseString(req, "target_id", ""), Position: mcp.ParseString(req, "position", "append"), LosePlace: losePlace, WiderAccess: wider}
			fields["page_id"], fields["target_id"], fields["position"], fields["lose_place"], fields["wider_access"] = r.PageID, r.TargetID, r.Position, r.LosePlace, r.WiderAccess
			return svc.MovePage(ctx, r)
		}))
	s.AddTool(mcp.NewTool("copy_confluence_page",
		mcp.WithDescription("Copy one Confluence page under another page, with its attachments, labels, properties, content of apps and restrictions. The pages below it are not copied, and Confluence does not say that it copies comments or versions. The original may also be restricted by the pages above it, and the copy does not take that: if one of them has a restriction and is not above the copy too, or if that cannot be read, it is refused unless wider_access. The permissions of the space are not compared: in another space, other people may see the copy. Requires ENABLE_WRITE=true."),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("ID of the page to copy")),
		mcp.WithString("parent_id", mcp.Required(), mcp.Description("ID of the page that the copy goes under")),
		mcp.WithString("title", mcp.Required(), mcp.Description("Title of the copy. A space cannot have two pages with the same title")),
		mcp.WithBoolean("wider_access", mcp.Description("Accept that more people than now may see or edit the copy; the pages above are not looked at. Ask the user first (default false)"))),
		writeTool(log, "copy_confluence_page", "confluence", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			page, parent, title := mcp.ParseString(req, "page_id", ""), mcp.ParseString(req, "parent_id", ""), mcp.ParseString(req, "title", "")
			wider, err := boolArg(req, "wider_access")
			if err != nil {
				return nil, err
			}
			fields["page_id"], fields["parent_id"], fields["title"], fields["wider_access"] = page, parent, title, wider
			return svc.CopyPage(ctx, page, parent, title, wider)
		}))
}

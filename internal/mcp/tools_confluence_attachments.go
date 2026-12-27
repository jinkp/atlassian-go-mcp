package mcpserver

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	"github.com/jinkp/atlassian-go-mcp/internal/localfiles"
)

func addConfluenceAttachmentTools(s *server.MCPServer, svc confluence.Service, files *localfiles.Dirs) {
	s.AddTool(mcp.NewTool("get_page_attachments",
		mcp.WithDescription("List the attachments of a Confluence page (page_id), or download one (attachment_id and folder). It never replaces a file."),
		mcp.WithString("page_id", mcp.Description("Page ID. To download, it is optional: the attachment must be of this page")),
		mcp.WithString("attachment_id", mcp.Description("ID of the attachment to download, e.g. att123")),
		mcp.WithString("folder", mcp.Description("Whole path of an existing folder where the file is saved")),
		mcp.WithNumber("limit", mcp.Description("Most attachments to list (default 50, at most 250)")),
		mcp.WithString("cursor", mcp.Description("next_cursor of the previous list"))),
		readTool(func(ctx context.Context, req mcp.CallToolRequest) (any, error) {
			page, id, folder := mcp.ParseString(req, "page_id", ""), mcp.ParseString(req, "attachment_id", ""), mcp.ParseString(req, "folder", "")
			switch {
			case id != "" && folder != "":
				root, path, err := files.Folder(folder)
				if err != nil {
					return nil, err
				}
				defer root.Close()
				a, name, err := svc.DownloadAttachment(ctx, id, page, root)
				if err != nil {
					return nil, err
				}
				return struct {
					*confluence.Attachment
					Path string `json:"path"`
				}{a, filepath.Join(path, name)}, nil
			case id != "" || folder != "":
				return nil, errors.New("to download, give both attachment_id and folder")
			case page == "":
				return nil, errors.New("give page_id to list the attachments, or attachment_id and folder to download one")
			}
			return svc.ListAttachments(ctx, page, mcp.ParseInt(req, "limit", 0), mcp.ParseString(req, "cursor", ""))
		}))
}

func addConfluenceAttachmentWriteTools(s *server.MCPServer, svc confluence.Service, files *localfiles.Dirs, log audit.Logger) {
	s.AddTool(mcp.NewTool("add_page_attachment",
		mcp.WithDescription("Attach a local file to a Confluence page. Requires ENABLE_WRITE=true."),
		mcp.WithString("page_id", mcp.Required(), mcp.Description("Page ID")),
		mcp.WithString("path", mcp.Required(), mcp.Description("Whole path of the file (at most 100 MB)")),
		mcp.WithBoolean("new_version", mcp.Description("If the page has a file with the same name, add a new version to it; without this it is refused (default false)"))),
		writeTool(log, "add_page_attachment", "confluence", func(ctx context.Context, req mcp.CallToolRequest, fields map[string]any) (any, error) {
			page, path := mcp.ParseString(req, "page_id", ""), mcp.ParseString(req, "path", "")
			fields["page_id"], fields["path"] = page, path
			if path == "" {
				return nil, errors.New("path is required")
			}
			newVersion, err := boolArg(req, "new_version")
			if err != nil {
				return nil, err
			}
			fields["new_version"] = newVersion
			f, err := files.Open(path)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			return svc.AddAttachment(ctx, page, f, newVersion)
		}))
}

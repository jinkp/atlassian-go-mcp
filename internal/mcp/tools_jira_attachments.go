package mcpserver

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	jira "github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	"github.com/jinkp/atlassian-go-mcp/internal/localfiles"
)

type attachmentJSON struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type,omitempty"`
	Author   string `json:"author,omitempty"`
	Created  string `json:"created,omitempty"`
	Path     string `json:"path,omitempty"` // of the file that was written
}

func toAttachmentJSON(a jira.Attachment) attachmentJSON {
	out := attachmentJSON{ID: a.ID, Filename: a.Filename, Size: a.Size, MimeType: a.MimeType, Author: a.Author}
	if !a.Created.IsZero() {
		out.Created = a.Created.Format(time.RFC3339)
	}
	return out
}

// ToolGetIssueAttachment lists the files of an issue, or downloads one.
func ToolGetIssueAttachment(svc jira.Service, files *localfiles.Dirs) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		key, id, folder := mcp.ParseString(req, "issue_key", ""), mcp.ParseString(req, "attachment_id", ""), mcp.ParseString(req, "folder", "")
		switch {
		case id != "" && folder != "":
			root, path, err := files.Folder(folder)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			defer root.Close()
			if key != "" {
				list, err := svc.ListAttachments(ctx, key)
				if err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
				if !slices.ContainsFunc(list, func(a jira.Attachment) bool { return a.ID == id }) {
					return mcp.NewToolResultError(fmt.Sprintf("attachment %s is not of %s: nothing was downloaded", id, key)), nil
				}
			}
			a, name, err := svc.DownloadAttachment(ctx, id, root)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			out := toAttachmentJSON(*a)
			out.Path = filepath.Join(path, name)
			return jiraJSON(out)
		case id != "" || folder != "":
			return mcp.NewToolResultError("to download, give both attachment_id and folder"), nil
		case key != "":
			list, err := svc.ListAttachments(ctx, key)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			out := make([]attachmentJSON, len(list))
			for i, a := range list {
				out[i] = toAttachmentJSON(a)
			}
			return jiraJSON(out)
		}
		return mcp.NewToolResultError("give issue_key to list the attachments, or attachment_id and folder to download one"), nil
	}
}

// ToolAddIssueAttachment sends a file to an issue. Requires ENABLE_WRITE=true.
func ToolAddIssueAttachment(svc jira.Service, files *localfiles.Dirs, log audit.Logger) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if err := WriteGuardCheck(); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		key, err := req.RequireString("issue_key")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("issue_key is required: %v", err)), nil
		}
		path, err := req.RequireString("path")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("path is required: %v", err)), nil
		}
		var a *jira.Attachment
		f, svcErr := files.Open(path)
		if svcErr == nil {
			defer f.Close()
			a, svcErr = svc.AddAttachment(ctx, key, f)
		}
		log.Log(audit.NewEntry("add_issue_attachment", "jira",
			map[string]any{"issue_key": key, "path": path}, svcErr))
		if svcErr != nil {
			return mcp.NewToolResultError(svcErr.Error()), nil
		}
		return jiraJSON(toAttachmentJSON(*a))
	}
}

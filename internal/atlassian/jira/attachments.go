package jira

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/transfer"
)

// Attachment is a file of an issue, without its content.
type Attachment struct {
	ID       string
	Filename string
	Size     int64
	MimeType string
	Author   string
	Created  time.Time
}

type attachmentJSON struct {
	ID       json.RawMessage `json:"id"` // a number or a text: it depends on the endpoint
	Filename string          `json:"filename"`
	Size     int64           `json:"size"`
	MimeType string          `json:"mimeType"`
	Author   authorJSON      `json:"author"`
	Created  string          `json:"created"`
}

func (a attachmentJSON) toAttachment() Attachment {
	out := Attachment{ID: strings.Trim(string(a.ID), `"`), Filename: a.Filename, Size: a.Size, MimeType: a.MimeType, Author: a.Author.DisplayName}
	if t, err := time.Parse(jiraTimeLayout, a.Created); err == nil {
		out.Created = t.UTC()
	}
	return out
}

// ListAttachments lists the files of an issue.
func (s *JiraService) ListAttachments(ctx context.Context, key string) ([]Attachment, error) {
	var issue struct {
		Fields struct {
			Attachment []attachmentJSON `json:"attachment"`
		} `json:"fields"`
	}
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/issue/"+url.PathEscape(key)+"?fields=attachment", nil, &issue); err != nil {
		return nil, err
	}
	out := make([]Attachment, len(issue.Fields.Attachment))
	for i, a := range issue.Fields.Attachment {
		out[i] = a.toAttachment()
	}
	return out, nil
}

// DownloadAttachment writes a file of an issue in a folder, and returns the name
// that it has there. It never replaces a file.
func (s *JiraService) DownloadAttachment(ctx context.Context, id string, folder *os.Root) (*Attachment, string, error) {
	if !numericID.MatchString(id) {
		return nil, "", errors.New("jira: the ID of an attachment is a number")
	}
	var meta attachmentJSON
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/attachment/"+id, nil, &meta); err != nil {
		return nil, "", err
	}
	a := meta.toAttachment()
	name, n, err := s.files().Download(ctx, "/rest/api/3/attachment/content/"+id, folder, a.Filename, "attachment-"+id, a.Size)
	if err != nil {
		return nil, "", err
	}
	a.Size = n
	return &a, name, nil
}

// AddAttachment sends one file to an issue, with the name that it has.
func (s *JiraService) AddAttachment(ctx context.Context, key string, f *os.File) (*Attachment, error) {
	req, err := s.files().Upload(ctx, http.MethodPost, "/rest/api/3/issue/"+url.PathEscape(key)+"/attachments", f, nil)
	if err != nil {
		return nil, err
	}
	var added []attachmentJSON
	if err := s.send(req, &added); err != nil {
		return nil, err
	}
	if len(added) == 0 {
		return nil, errors.New("jira: the answer does not have the attachment")
	}
	a := added[0].toAttachment()
	return &a, nil
}

func (s *JiraService) files() transfer.Files {
	return transfer.Files{API: "jira", BaseURL: s.baseURL, Doer: s.doer, Check: statusError}
}

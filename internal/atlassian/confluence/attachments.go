package confluence

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/transfer"
)

// Attachment is a file of a page, without its content.
type Attachment struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type,omitempty"`
	PageID   string `json:"page_id,omitempty"`
	Version  int    `json:"version"`
	Comment  string `json:"comment,omitempty"`
	Created  string `json:"created,omitempty"`
}

// AttachmentList is a page of the files of a page.
type AttachmentList struct {
	Results    []Attachment `json:"results"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type attachmentJSON struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	PageID     string `json:"pageId"`
	BlogPostID string `json:"blogPostId"`
	MediaType  string `json:"mediaType"`
	FileSize   int64  `json:"fileSize"`
	Comment    string `json:"comment"`
	CreatedAt  string `json:"createdAt"`
	Version    struct {
		Number int `json:"number"`
	} `json:"version"`
}

func (a attachmentJSON) toAttachment() Attachment {
	return Attachment{ID: a.ID, Filename: a.Title, Size: a.FileSize, MimeType: a.MediaType, PageID: a.PageID, Version: a.Version.Number, Comment: a.Comment, Created: a.CreatedAt}
}

// ListAttachments lists the files of a page.
func (s *ConfluenceService) ListAttachments(ctx context.Context, pageID string, limit int, cursor string) (*AttachmentList, error) {
	if err := checkID("page_id", pageID); err != nil {
		return nil, err
	}
	var list struct {
		Results []attachmentJSON `json:"results"`
		Links   confLinks        `json:"_links"`
	}
	if err := s.call(ctx, http.MethodGet, apiV2+"/pages/"+pageID+"/attachments?"+pageOf(limit, 50, cursor).Encode(), nil, &list); err != nil {
		return nil, err
	}
	out := &AttachmentList{Results: make([]Attachment, len(list.Results)), NextCursor: extractCursor(list.Links.Next)}
	for i, a := range list.Results {
		out.Results[i] = a.toAttachment()
	}
	return out, nil
}

var attachmentID = regexp.MustCompile(`^(att)?([0-9]+)$`)

// DownloadAttachment writes a file of a page in a folder, and returns the name
// that it has there. With a pageID, the file must be of that page. It never
// replaces a file.
func (s *ConfluenceService) DownloadAttachment(ctx context.Context, id, pageID string, folder *os.Root) (*Attachment, string, error) {
	m := attachmentID.FindStringSubmatch(id)
	if m == nil {
		return nil, "", errors.New("confluence: the ID of an attachment is like att123")
	}
	id = "att" + m[2]
	var meta attachmentJSON
	if err := s.call(ctx, http.MethodGet, apiV2+"/attachments/"+id, nil, &meta); err != nil {
		return nil, "", err
	}
	if pageID != "" && meta.PageID != pageID {
		return nil, "", fmt.Errorf("confluence: attachment %s is not of page %s: nothing was downloaded", id, pageID)
	}
	owner := meta.PageID
	if owner == "" {
		owner = meta.BlogPostID
	}
	if !numericID.MatchString(owner) {
		return nil, "", fmt.Errorf("confluence: attachment %s is not of a page or a blog post", id)
	}
	a := meta.toAttachment()
	name, n, err := s.files().Download(ctx, apiV1+"/content/"+owner+"/child/attachment/"+id+"/download", folder, a.Filename, "attachment-"+id, a.Size)
	if err != nil {
		return nil, "", err
	}
	a.Size = n
	return &a, name, nil
}

// AddAttachment sends one file to a page, with the name that it has. If the page
// has a file with that name, newVersion adds a version to it, and without it the
// file is refused.
func (s *ConfluenceService) AddAttachment(ctx context.Context, pageID string, f *os.File, newVersion bool) (*Attachment, error) {
	if err := checkID("page_id", pageID); err != nil {
		return nil, err
	}
	method := http.MethodPost
	if newVersion {
		method = http.MethodPut
	}
	req, err := s.files().Upload(ctx, method, apiV1+"/content/"+pageID+"/child/attachment", f, map[string]string{"minorEdit": "false"})
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Atlassian-Token", "nocheck") // as the specification of Confluence writes it
	var added struct {
		Results []struct {
			attachmentJSON
			Extensions struct {
				MediaType string `json:"mediaType"`
				FileSize  int64  `json:"fileSize"`
			} `json:"extensions"`
		} `json:"results"`
	}
	if err := s.send(req, &added); err != nil {
		var status *client.StatusError
		if errors.As(err, &status) && status.Code == http.StatusBadRequest && !newVersion {
			err = fmt.Errorf("%w. If the page has a file with that name, new_version adds a version to it", err)
		}
		if mayBeDone(err) {
			err = fmt.Errorf("%w. It is not known whether the file was added: list the attachments before you try again", err)
		}
		return nil, err
	}
	if len(added.Results) == 0 {
		return nil, errors.New("confluence: the answer does not have the attachment")
	}
	r := added.Results[0]
	a := r.toAttachment()
	a.PageID, a.MimeType, a.Size = pageID, r.Extensions.MediaType, r.Extensions.FileSize
	return &a, nil
}

func (s *ConfluenceService) files() transfer.Files {
	return transfer.Files{API: "confluence", BaseURL: s.baseURL, Doer: s.doer, Check: statusError}
}

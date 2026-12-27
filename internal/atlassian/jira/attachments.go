package jira

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/localfiles"
)

// maxAttachmentBytes is the most that a file can have, to send it or to get it.
var maxAttachmentBytes int64 = 100 << 20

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
	if meta.Size > maxAttachmentBytes {
		return nil, "", tooBig(meta.Size)
	}
	a := meta.toAttachment()
	name := safeName(a.Filename, "attachment-"+id)
	if localfiles.IsSecret(name) {
		return nil, "", fmt.Errorf("jira: %s is refused: files with a name like it hold secrets", name)
	}

	exists := fmt.Errorf("jira: %s already exists, and it is not replaced: use another folder", name)
	if _, err := folder.Lstat(name); err == nil {
		return nil, "", exists
	}

	// documented: 303 to the storage of the files
	ctx = client.AllowReadRedirect(client.AllowSlowTransfer(ctx))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/rest/api/3/attachment/content/"+id, nil)
	if err != nil {
		return nil, "", fmt.Errorf("jira: building request: %w", err)
	}
	resp, err := s.doer.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("jira: request failed: %w", err)
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return nil, "", err
	}

	part := "attachment-" + id + "-" + rand.Text() + ".part"
	f, err := folder.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, "", fmt.Errorf("jira: creating the file: %w", err)
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxAttachmentBytes+1))
	if err == nil && n > maxAttachmentBytes {
		err = tooBig(n)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, "", fmt.Errorf("jira: downloading the attachment: %w", errors.Join(err, discard(folder, part)))
	}
	// Renaming replaces a file that exists. An empty file takes the name first,
	// which fails if somebody has it, and the rename replaces only that one.
	f, err = folder.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil, "", errors.Join(exists, discard(folder, part))
	}
	if err != nil {
		return nil, "", fmt.Errorf("jira: creating the file: %w", errors.Join(err, discard(folder, part)))
	}
	err = f.Close()
	if err == nil {
		err = folder.Rename(part, name)
	}
	if err != nil {
		return nil, "", fmt.Errorf("jira: naming the file: %w", errors.Join(err, discard(folder, part), discard(folder, name)))
	}
	a.Size = n
	return &a, name, nil
}

// AddAttachment sends one file to an issue, with the name that it has.
func (s *JiraService) AddAttachment(ctx context.Context, key string, f *os.File) (*Attachment, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("jira: reading the file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("jira: %s is not a file", f.Name())
	}
	if info.Size() > maxAttachmentBytes {
		return nil, tooBig(info.Size())
	}

	// The form without the file, to send the file from the disk.
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	if _, err := w.CreateFormFile("file", filepath.Base(f.Name())); err != nil {
		return nil, fmt.Errorf("jira: building the form: %w", err)
	}
	head := form.Len()
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("jira: building the form: %w", err)
	}
	body := func() (io.ReadCloser, error) {
		return io.NopCloser(io.MultiReader(bytes.NewReader(form.Bytes()[:head]), io.NewSectionReader(f, 0, info.Size()), bytes.NewReader(form.Bytes()[head:]))), nil
	}
	req, err := http.NewRequestWithContext(client.AllowSlowTransfer(ctx), http.MethodPost, s.baseURL+"/rest/api/3/issue/"+url.PathEscape(key)+"/attachments", nil)
	if err != nil {
		return nil, fmt.Errorf("jira: building request: %w", err)
	}
	req.Body, _ = body()
	req.GetBody = body // to send it again after a 429
	req.ContentLength = int64(form.Len()) + info.Size()
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Atlassian-Token", "no-check") // documented: Jira refuses it without this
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

var removePart = (*os.Root).Remove

// discard removes a file that a download created, or says that it stays.
func discard(folder *os.Root, name string) error {
	if err := removePart(folder, name); err != nil {
		return fmt.Errorf("%s stays in the folder, incomplete: %w", name, err)
	}
	return nil
}

func tooBig(size int64) error {
	return fmt.Errorf("jira: the file is too big: %d bytes, and the limit is %d", size, maxAttachmentBytes)
}

const maxNameBytes = 200

var deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³])\s*(\.|$)`)

// safeName is the last part of name as a file name that is valid in Windows,
// Linux and macOS, or other when nothing of it is left.
func safeName(name, other string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	ext := filepath.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	if len(name) > maxNameBytes {
		n := maxNameBytes - len(ext)
		for !utf8.RuneStart(name[n]) {
			n--
		}
		name = name[:n] + ext
	}
	name = strings.TrimRight(strings.TrimSpace(name), ". ") // Windows drops them
	if name == "" {
		return other
	}
	if deviceName.MatchString(name) || name[0] == '.' && !localfiles.IsSecret(name) { // or a hidden file that configures a program
		name = "_" + name
	}
	return name
}

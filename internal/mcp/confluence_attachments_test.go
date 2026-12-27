package mcpserver_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const anAtt = `{"id":"att5","title":"a.txt","pageId":"7","mediaType":"text/plain","fileSize":3,"comment":"c","createdAt":"2026-12-01T10:00:00.000Z","version":{"number":2}}`

func attachmentsAPI(t *testing.T) (*fakeAPI, string) {
	t.Helper()
	dir, _ := project(t)
	t.Chdir(dir)
	return newFakeAPI(t, map[string]string{
		"GET /wiki/api/v2/pages/7/attachments":                        `{"results":[` + anAtt + `],"_links":{"next":"/wiki/api/v2/pages/7/attachments?cursor=n2"}}`,
		"GET /wiki/api/v2/attachments/att5":                           anAtt,
		"GET /wiki/rest/api/content/7/child/attachment/att5/download": "abc",
		"POST /wiki/rest/api/content/7/child/attachment":              `{"results":[{"id":"att6","title":"a.txt","version":{"number":1},"extensions":{"mediaType":"text/plain","fileSize":3}}]}`,
		"PUT /wiki/rest/api/content/7/child/attachment":               `{"results":[{"id":"att6","title":"a.txt","version":{"number":4},"extensions":{"mediaType":"text/plain","fileSize":3}}]}`,
	}), dir
}

func TestConfluenceAttachments(t *testing.T) {
	f, dir := attachmentsAPI(t)
	f.has(f.call("get_page_attachments", args{"page_id": "7"}),
		`{"id":"att5","filename":"a.txt","size":3,"mime_type":"text/plain","page_id":"7","version":2,"comment":"c","created":"2026-12-01T10:00:00.000Z"}`, `"next_cursor":"n2"`)
	f.sent("GET /wiki/api/v2/pages/7/attachments?limit=50")
	f.call("get_page_attachments", args{"page_id": "7", "limit": 900, "cursor": "n2"})
	f.sent("GET /wiki/api/v2/pages/7/attachments?cursor=n2&limit=250")

	f.has(f.call("get_page_attachments", args{"attachment_id": "5", "folder": dir, "page_id": "7"}), `"id":"att5"`, `"path":`)
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "abc" {
		t.Errorf("%q", b)
	}
	f.fails("get_page_attachments", args{"attachment_id": "att5", "folder": dir}, "already exists")
	f.fails("get_page_attachments", args{"attachment_id": "att5", "folder": dir, "page_id": "8"}, "not of page 8")
	for want, a := range map[string]args{
		"ATLASSIAN_UPLOAD_DIRS":           {"attachment_id": "5", "folder": t.TempDir()},
		"both attachment_id and folder":   {"attachment_id": "5"},
		"page_id":                         {},
		"the ID of an attachment is like": {"attachment_id": "../5", "folder": dir},
	} {
		f.fails("get_page_attachments", a, want)
		f.sent()
	}
}

func TestConfluenceAddAttachment(t *testing.T) {
	f, dir := attachmentsAPI(t)
	path := filepath.Join(dir, "f", "a.txt")
	f.has(f.call("add_page_attachment", args{"page_id": "7", "path": path}), `"id":"att6"`, `"page_id":"7"`, `"version":1`)
	if len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "POST ") || !strings.Contains(f.calls[0], `name="minorEdit"`) || !strings.Contains(f.calls[0], `filename="a.txt"`) || !strings.Contains(f.calls[0], "abc") {
		t.Errorf("%q", f.calls)
	}
	f.has(f.log.String(), "add_page_attachment", `"page_id":"7"`)
	f.has(f.call("add_page_attachment", args{"page_id": "7", "path": path, "new_version": true}), `"version":4`)
	f.has(f.log.String(), `"new_version":true`)
	if !strings.HasPrefix(f.calls[0], "PUT ") {
		t.Errorf("%q", f.calls)
	}
	f.answer["POST /wiki/rest/api/content/7/child/attachment"] = `400 {"message":"same file name"}`
	f.fails("add_page_attachment", args{"page_id": "7", "path": path}, "same file name", "new_version")
	f.fails("add_page_attachment", args{"page_id": "7", "path": filepath.Join(dir, "f", ".env")}, "secrets")
	f.sent()
	f.fails("add_page_attachment", args{"page_id": "7/x", "path": path}, "page_id")
	f.sent()
}

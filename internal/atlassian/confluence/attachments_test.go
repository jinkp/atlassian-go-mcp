package confluence_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
)

// Confluence answers a download with a redirect to another host, which must not
// receive the credentials.
func TestAttachmentTransfers(t *testing.T) {
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the storage received the credentials")
		}
		_, _ = io.WriteString(w, "abc")
	}))
	defer storage.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Error("Confluence did not receive the credentials")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /wiki/api/v2/attachments/att5":
			_, _ = io.WriteString(w, `{"id":"att5","title":"a.txt","blogPostId":"9"}`)
		case "GET /wiki/rest/api/content/9/child/attachment/att5/download":
			http.Redirect(w, r, storage.URL+"/f?sig=1", http.StatusFound)
		case "POST /wiki/rest/api/content/7/child/attachment":
			if r.Header.Get("X-Atlassian-Token") != "nocheck" || r.FormValue("minorEdit") != "false" {
				t.Errorf("%v %v", r.Header, r.Form)
			}
			_, _ = io.WriteString(w, `{"results":[{"id":"att6"}]}`)
		default:
			t.Errorf("%s %s", r.Method, r.URL)
		}
	}))
	defer api.Close()
	c, err := client.NewClient(client.Config{BaseURL: api.URL, Email: "u", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	svc, dir := confluence.NewService(c, api.URL), t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, name, err := svc.DownloadAttachment(context.Background(), "att5", "", root); err != nil || name != "a.txt" {
		t.Fatal(name, err)
	}
	f, err := os.Open(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if a, err := svc.AddAttachment(context.Background(), "7", f, false); err != nil || a.ID != "att6" {
		t.Errorf("%+v %v", a, err)
	}
}

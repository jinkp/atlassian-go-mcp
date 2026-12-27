package jira_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

// attachmentServer serves the attachment 5, called name, from a storage in another
// host that must not receive the credentials.
func attachmentServer(t *testing.T, name string, size int, storage http.HandlerFunc) *jira.JiraService {
	t.Helper()
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the storage received the credentials")
		}
		storage(w, r)
	}))
	t.Cleanup(files.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Error("Jira did not receive the credentials")
		}
		switch r.URL.Path {
		case "/rest/api/3/attachment/5":
			fmt.Fprintf(w, `{"id":5,"filename":%q,"size":%d,"mimeType":"text/plain","author":{"displayName":"Ana"},"created":"2026-12-01T10:00:00.000+0000"}`, name, size)
		case "/rest/api/3/attachment/content/5":
			http.Redirect(w, r, files.URL+"/f?sig=1", http.StatusSeeOther)
		case "/rest/api/3/issue/A-1":
			if r.URL.Query().Get("fields") != "attachment" {
				t.Errorf("query %s", r.URL.RawQuery)
			}
			fmt.Fprintf(w, `{"fields":{"attachment":[{"id":"5","filename":%q,"size":%d,"author":{"displayName":"Ana"}}]}}`, name, size)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(api.Close)
	c, err := client.NewClient(client.Config{BaseURL: api.URL, Email: "u", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	return jira.NewService(c, api.URL)
}

func send(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) }
}

func openRoot(t *testing.T, folder string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(folder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestListAttachments(t *testing.T) {
	got, err := attachmentServer(t, "a.txt", 3, nil).ListAttachments(context.Background(), "A-1")
	if err != nil || len(got) != 1 || got[0].ID != "5" || got[0].Filename != "a.txt" || got[0].Size != 3 || got[0].Author != "Ana" {
		t.Errorf("%+v %v", got, err)
	}
}

func TestDownloadAttachmentStaysInTheFolder(t *testing.T) {
	for name, want := range map[string]string{
		"a.txt": "a.txt", "informe año.pdf": "informe año.pdf",
		"../../up.txt": "up.txt", `..\..\up.txt`: "up.txt", "/etc/passwd": "passwd", `C:\x\y.dll`: "y.dll",
		"a.txt:stream": "a.txt_stream", "a\nb?.txt": "a_b_.txt", "..": "attachment-5", "": "attachment-5", " . ": "attachment-5",
		"CON": "_CON", "nul.txt": "_nul.txt", "x.txt. ": "x.txt", ".bashrc": "_.bashrc", "..a": "_..a",
		strings.Repeat("ñ", 300) + ".txt": strings.Repeat("ñ", 98) + ".txt",
	} {
		folder := t.TempDir()
		a, file, err := attachmentServer(t, name, 3, send("abc")).DownloadAttachment(context.Background(), "5", openRoot(t, folder))
		if err != nil {
			t.Errorf("%.40q: %v", name, err)
			continue
		}
		b, _ := os.ReadFile(filepath.Join(folder, want))
		if file != want || string(b) != "abc" || a.Filename != name {
			t.Errorf("%.40q: %s %q", name, file, b)
		}
		if all, _ := os.ReadDir(folder); len(all) != 1 {
			t.Errorf("%.40q: %v", name, all)
		}
	}
}

func TestDownloadAttachmentRefuses(t *testing.T) {
	folder := t.TempDir()
	old := filepath.Join(folder, "a.txt")
	if err := os.WriteFile(old, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := attachmentServer(t, "a.txt", 3, send("abc"))
	if _, _, err := svc.DownloadAttachment(context.Background(), "5", openRoot(t, folder)); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("%v", err)
	}
	if b, _ := os.ReadFile(old); string(b) != "mine" {
		t.Errorf("the file was replaced: %q", b)
	}
	for _, id := range []string{"", "../5", "x"} {
		if _, _, err := svc.DownloadAttachment(context.Background(), id, openRoot(t, folder)); err == nil {
			t.Errorf("%q: no error", id)
		}
	}
	if _, _, err := svc.DownloadAttachment(context.Background(), "6", openRoot(t, t.TempDir())); !errors.Is(err, jira.ErrNotFound) {
		t.Errorf("%v", err)
	}
}

func TestDownloadAttachmentRefusesNamesOfSecrets(t *testing.T) {
	for _, name := range []string{".env", "id_rsa", "x.pem"} {
		folder := t.TempDir()
		_, _, err := attachmentServer(t, name, 3, send("abc")).DownloadAttachment(context.Background(), "5", openRoot(t, folder))
		if all, _ := os.ReadDir(folder); err == nil || !strings.Contains(err.Error(), "secrets") || len(all) != 0 {
			t.Errorf("%s: %v, %v", name, err, all)
		}
	}
}

// What is left of a download that fails does not stay.
func TestDownloadAttachmentLeavesNoPart(t *testing.T) {
	old := jira.SetMaxAttachmentBytes(10)
	defer jira.SetMaxAttachmentBytes(old)
	for name, c := range map[string]struct {
		size    int
		storage http.HandlerFunc
		want    string
	}{
		"broken": {8, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "8")
			_, _ = io.WriteString(w, "abc")
		}, "EOF"},
		"too big":             {11, send("abc"), "too big"},
		"bigger than it says": {3, send(strings.Repeat("x", 500)), "too big"},
		"refused":             {3, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusGone) }, "410"},
	} {
		folder := t.TempDir()
		_, _, err := attachmentServer(t, "a.txt", c.size, c.storage).DownloadAttachment(context.Background(), "5", openRoot(t, folder))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if all, _ := os.ReadDir(folder); len(all) != 0 {
			t.Errorf("%s: left %v", name, all)
		}
	}
}

func TestAddAttachment(t *testing.T) {
	path := filepath.Join(t.TempDir(), `informe "año".txt`)
	if os.PathSeparator == '\\' {
		path = filepath.Join(t.TempDir(), "informe año.txt")
	}
	if err := os.WriteFile(path, []byte("the content"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc := newJira(t, func(w http.ResponseWriter, r *http.Request) {
		if calls++; r.Method != http.MethodPost || r.URL.Path != "/rest/api/3/issue/A-1/attachments" || r.Header.Get("X-Atlassian-Token") != "no-check" || r.ContentLength <= 0 {
			t.Errorf("%s %s %v", r.Method, r.URL.Path, r.Header)
		}
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		b, _ := io.ReadAll(f)
		if h.Filename != filepath.Base(path) || string(b) != "the content" {
			t.Errorf("%q %q", h.Filename, b)
		}
		fmt.Fprintf(w, `[{"id":"8","filename":%q,"size":%d}]`, h.Filename, len(b))
	})
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	a, err := svc.AddAttachment(context.Background(), "A-1", f)
	if err != nil || a.ID != "8" || a.Size != 11 || calls != 1 {
		t.Errorf("%+v %v", a, err)
	}

	old := jira.SetMaxAttachmentBytes(10)
	defer jira.SetMaxAttachmentBytes(old)
	if _, err := svc.AddAttachment(context.Background(), "A-1", f); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Errorf("%v", err)
	}
	folder, err := os.Open(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer folder.Close()
	if _, err := svc.AddAttachment(context.Background(), "A-1", folder); err == nil || !strings.Contains(err.Error(), "not a file") {
		t.Errorf("%v", err)
	}
	if calls != 1 {
		t.Errorf("%d calls", calls)
	}
}

// The final name exists only when the file is whole.
func TestDownloadAttachmentHasItsNameAtTheEnd(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "a.txt")
	svc := attachmentServer(t, "a.txt", 6, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "abc")
		w.(http.Flusher).Flush()
		time.Sleep(200 * time.Millisecond)
		if _, err := os.Stat(path); err == nil {
			t.Error("a part has the final name")
		}
		_, _ = io.WriteString(w, "def")
	})
	if _, _, err := svc.DownloadAttachment(context.Background(), "5", openRoot(t, folder)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "abcdef" {
		t.Errorf("%q", b)
	}

	// somebody else takes the name during the download
	folder = t.TempDir()
	path = filepath.Join(folder, "a.txt")
	svc = attachmentServer(t, "a.txt", 3, func(w http.ResponseWriter, _ *http.Request) {
		_ = os.WriteFile(path, []byte("mine"), 0o600)
		_, _ = io.WriteString(w, "abc")
	})
	if _, _, err := svc.DownloadAttachment(context.Background(), "5", openRoot(t, folder)); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Errorf("%v", err)
	}
	all, _ := os.ReadDir(folder)
	if b, _ := os.ReadFile(path); string(b) != "mine" || len(all) != 1 {
		t.Errorf("%q, %v", b, all)
	}
}

func TestDownloadAttachmentSaysThatAPartStays(t *testing.T) {
	old := jira.SetRemovePart(func(*os.Root, string) error { return errors.New("in use") })
	defer jira.SetRemovePart(old)
	folder := t.TempDir()
	_, _, err := attachmentServer(t, "a.txt", 8, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "8")
		_, _ = io.WriteString(w, "abc")
	}).DownloadAttachment(context.Background(), "5", openRoot(t, folder))
	all, _ := os.ReadDir(folder)
	if err == nil || len(all) != 1 || !strings.Contains(err.Error(), all[0].Name()) || !strings.Contains(err.Error(), "in use") || !strings.Contains(err.Error(), "EOF") {
		t.Errorf("%v, %v", err, all)
	}
}

// Over HTTP/2, as Atlassian, an upload that gets a 429 sends the whole form again.
func TestAddAttachmentAgainAfterA429(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("the content"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var forms []string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if forms = append(forms, string(b)); len(forms) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `[{"id":"8"}]`)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	hc := &http.Client{Transport: &client.RetryTransport{Transport: srv.Client().Transport, MaxRetries: 2, BaseDelay: time.Millisecond}}
	if _, err := jira.NewService(hc, srv.URL).AddAttachment(context.Background(), "A-1", f); err != nil {
		t.Fatal(err)
	}
	if len(forms) != 2 || forms[0] != forms[1] || !strings.Contains(forms[1], "the content") {
		t.Errorf("%q", forms)
	}
}

package bitbucket_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// Bitbucket documents a redirect for the diff and diffstat of a pull request
// (to the repository's own) and for files kept in LFS (to a media host).
func TestDocumentedRedirectsStillWork(t *testing.T) {
	var mediaCalls int
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaCalls++
		if r.Header.Get("Authorization") != "" {
			t.Error("the media host received the credentials")
		}
		_, _ = io.WriteString(w, "large file")
	}))
	defer media.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Errorf("%s arrived without credentials", r.URL.Path)
		}
		switch r.URL.Path {
		case "/repositories/w/r/pullrequests/1/diff":
			http.Redirect(w, r, "/repositories/w/r/diff/a..b", http.StatusFound)
		case "/repositories/w/r/pullrequests/1/diffstat":
			http.Redirect(w, r, "/repositories/w/r/diffstat/a..b", http.StatusFound)
		case "/repositories/w/r/diff/a..b":
			_, _ = io.WriteString(w, "the diff")
		case "/repositories/w/r/diffstat/a..b":
			_, _ = io.WriteString(w, `{"values":[{"status":"modified"}]}`)
		case "/repositories/w/r/src/main/big.bin":
			http.Redirect(w, r, media.URL+"/big?sig=abc", http.StatusMovedPermanently)
		default: // an endpoint with no documented redirect
			http.Redirect(w, r, media.URL+"/x?sig=abc", http.StatusFound)
		}
	}))
	defer api.Close()

	c, err := client.NewClient(client.Config{BaseURL: api.URL, Email: "u", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	svc, ctx := bitbucket.NewService(c, api.URL), context.Background()

	if got, err := svc.GetPRDiff(ctx, "w", "r", 1); err != nil || got != "the diff" {
		t.Errorf("GetPRDiff = %q, %v", got, err)
	}
	if got, err := svc.ListPRFiles(ctx, "w", "r", 1); err != nil || len(got) != 1 {
		t.Errorf("ListPRFiles = %v, %v", got, err)
	}
	if got, err := svc.GetFileContent(ctx, "w", "r", "main", "big.bin"); err != nil || got != "large file" {
		t.Errorf("GetFileContent = %q, %v", got, err)
	}
	if mediaCalls != 1 {
		t.Errorf("media host calls = %d, want 1", mediaCalls)
	}

	refused := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "redirect refused") || strings.Contains(err.Error(), "sig=") {
			t.Errorf("%s: err = %v, want a refused redirect without its query", name, err)
		}
	}
	_, err = svc.GetPullRequest(ctx, "w", "r", 1)
	refused("GetPullRequest", err)
	_, err = svc.MergePullRequest(ctx, "w", "r", 1, "", "")
	refused("MergePullRequest", err)
	refused("ApprovePullRequest", svc.ApprovePullRequest(ctx, "w", "r", 1))
	if mediaCalls != 1 {
		t.Errorf("media host calls = %d after refusals, want 1", mediaCalls)
	}
}

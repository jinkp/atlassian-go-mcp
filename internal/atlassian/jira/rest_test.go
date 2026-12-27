package jira_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

func newJira(t *testing.T, h http.HandlerFunc) *jira.JiraService {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return jira.NewService(srv.Client(), srv.URL)
}

// An error of permissions says what Jira says of it, as the scope that is missing.
func TestUnauthorizedSaysWhy(t *testing.T) {
	for body, want := range map[string]string{
		`{"code":401,"message":"Unauthorized; scope does not match"}`:  "scope does not match",
		`{"errorMessages":["You cannot see it."],"errors":{}}`:         "You cannot see it.",
		`{"errorMessages":[],"errors":{"comment":"It is not yours."}}`: "It is not yours.",
		`<html>no</html>`: "ATLASSIAN_TOKEN",
		``:                "ATLASSIAN_TOKEN",
	} {
		svc := newJira(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, body)
		})
		for name, call := range map[string]func() error{
			"get":    func() error { _, err := svc.GetIssue(context.Background(), "A-1"); return err },
			"search": func() error { _, err := svc.SearchIssues(context.Background(), "x = 1", 5); return err },
			"link":   func() error { return svc.LinkIssues(context.Background(), "A-1", "A-2", "Blocks") },
		} {
			err := call()
			if !errors.Is(err, jira.ErrUnauthorized) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "html") {
				t.Errorf("%s, %s: %v", name, body, err)
			}
		}
	}
}

// Without it, an API can refuse a POST that has no body.
func TestAPostWithoutBodyHasContentType(t *testing.T) {
	svc := newJira(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Content-Type"); r.Method != http.MethodPost || r.ContentLength != 0 || got != "application/json" {
			t.Errorf("%s with %d bytes and Content-Type %q", r.Method, r.ContentLength, got)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := svc.WatchIssue(context.Background(), "A-1"); err != nil {
		t.Error(err)
	}
}

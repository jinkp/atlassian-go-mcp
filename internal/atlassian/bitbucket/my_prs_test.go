package bitbucket_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
)

func TestListMyPullRequests(t *testing.T) {
	const me = "{11111111-2222-3333-4444-555555555555}"
	var states []string
	pages := 0
	svc := newSvc(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user":
			fmt.Fprintf(w, `{"uuid":%q}`, me)
		case "/workspaces/acme/pullrequests/" + me:
			pages++
			states = r.URL.Query()["state"]
			fmt.Fprintf(w, `{"values":[{"id":1,"destination":{"repository":{"full_name":"acme/a"}}},{"id":2,"destination":{"repository":{"full_name":"acme/b"}}}],"next":"http://%s%s?page=2"}`,
				r.Host, r.URL.EscapedPath())
		default:
			t.Errorf("path %s", r.URL.Path)
		}
	})
	prs, more, err := svc.ListMyPullRequests(context.Background(), "acme", "merged", 3)
	if err != nil || len(prs) != 3 || !more || pages != 2 {
		t.Fatalf("%d pull requests, more %t, %d pages, %v", len(prs), more, pages, err)
	}
	if prs[1].Destination.Repository.FullName != "acme/b" {
		t.Errorf("%+v", prs[1])
	}
	pages = 0
	if _, _, err := svc.ListMyPullRequests(context.Background(), "acme", "merged", 1); err != nil || len(states) != 1 || states[0] != "MERGED" || pages != 1 {
		t.Errorf("states %v, %d pages, %v", states, pages, err)
	}
	if _, _, err := svc.ListMyPullRequests(context.Background(), "acme", "closed", 3); err == nil || !strings.Contains(err.Error(), "SUPERSEDED") {
		t.Errorf("%v", err)
	}
}

func TestListMyPullRequestsAllAndNone(t *testing.T) {
	body := `{"values":[{"id":1}]}`
	svc := newSvc(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			fmt.Fprint(w, `{"uuid":"{x}"}`)
			return
		}
		fmt.Fprint(w, body)
	})
	if prs, more, err := svc.ListMyPullRequests(context.Background(), "acme", "", 1); err != nil || len(prs) != 1 || more {
		t.Errorf("%v %t %v", prs, more, err)
	}
	body = `{"values":[]}`
	if prs, _, err := svc.ListMyPullRequests(context.Background(), "acme", "", 1); err != nil || prs == nil {
		t.Errorf("an empty list must not be null: %v %v", prs, err)
	}
	// without the scope to know who the user is
	svc = newSvc(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	if _, _, err := svc.ListMyPullRequests(context.Background(), "acme", "", 1); !errors.Is(err, bitbucket.ErrUnauthorized) || !strings.Contains(err.Error(), "read:user:bitbucket") {
		t.Errorf("%v", err)
	}
}

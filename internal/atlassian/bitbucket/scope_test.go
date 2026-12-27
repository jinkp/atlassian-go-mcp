package bitbucket_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
)

// An error of permissions says what Bitbucket says of the scopes of the token.
func TestErrorNamesTheMissingScope(t *testing.T) {
	for body, want := range map[string][]string{
		`{"type":"error","error":{"message":"Your credentials lack one or more required privilege scopes.","detail":{"granted":["read:repository:bitbucket"],"required":["read:pipeline:bitbucket"]}}}`: {
			"credentials lack", "needs the scopes: read:pipeline:bitbucket", "has: read:repository:bitbucket"},
		`{"type":"error","error":{"message":"Access denied.","detail":"You need admin."}}`: {"Access denied.", "You need admin."},
		`<html>no</html>`: {"BITBUCKET_API_TOKEN"},
		``:                {"BITBUCKET_API_TOKEN"},
		`{"type":"error","error":{"message":"` + strings.Repeat("x", 5000) + `\n"}}`: {"xxx"},
	} {
		svc := newSvc(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, body)
		})
		_, err := svc.ListBranches(context.Background(), "acme", "repo")
		if !errors.Is(err, bitbucket.ErrUnauthorized) || len(err.Error()) > 1000 || strings.Contains(err.Error(), "html") {
			t.Errorf("%.60s: %v", body, err)
			continue
		}
		for _, w := range want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%.60s: %v lacks %q", body, err, w)
			}
		}
	}
}

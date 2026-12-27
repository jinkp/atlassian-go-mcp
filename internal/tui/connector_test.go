package tui

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/envstore"
	"github.com/jinkp/atlassian-go-mcp/internal/mcp/features"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The connectivity screen calls hosts other than the tenant site: each one must
// still receive its credentials.
func TestConnectivityTests_EveryModuleIsAuthenticated(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	seen := map[string]bool{}
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		seen[r.URL.Host] = true
		status := http.StatusOK
		if r.Header.Get("Authorization") == "" {
			status = http.StatusUnauthorized
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Request: r,
			Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})
	creds := envstore.Credentials{BaseURL: "https://acme.example", Email: "u", Token: "tok", OrgID: "org"}
	bb := envstore.BitbucketCredentials{Username: "u", APIToken: "tok"}
	for _, r := range runConnectivityTests(creds, bb, features.Parse("jira,teams,bitbucket,confluence"))().results {
		if !r.OK {
			t.Errorf("%s: %s", r.Module, r.Message)
		}
	}
	for _, host := range []string{"acme.example", "api.atlassian.com", "api.bitbucket.org"} {
		if !seen[host] {
			t.Errorf("no request to %s: %v", host, seen)
		}
	}
}

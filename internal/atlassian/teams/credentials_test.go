package teams_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/teams"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The Teams API lives at api.atlassian.com, while every entry point hands this
// service the client of the tenant site, whose credentials stay at that site.
func TestNewService_TenantClientIsAuthenticatedAtTheTeamsHost(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	var host string
	var auth bool
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		host, auth = r.URL.Scheme+"://"+r.URL.Host, r.Header.Get("Authorization") != ""
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r,
			Body: io.NopCloser(strings.NewReader(`{"entities":[]}`))}, nil
	})
	c, err := client.NewClient(client.Config{BaseURL: "https://acme.example", Email: "u", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := teams.NewService(c, "org").GetTeams(context.Background(), "", 1); err != nil {
		t.Fatal(err)
	}
	if host != "https://api.atlassian.com" || !auth {
		t.Errorf("request to %s, authenticated = %v", host, auth)
	}
}

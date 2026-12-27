package client_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// A write that is retried after a 429 sends its body again.
func TestRetrySendsTheBodyAgain(t *testing.T) {
	var bodies []string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if len(bodies) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	srv.EnableHTTP2 = true // as Atlassian; HTTP/1 hides the error
	srv.StartTLS()
	defer srv.Close()
	hc := &http.Client{Transport: &client.RetryTransport{Transport: srv.Client().Transport, MaxRetries: 2, BaseDelay: time.Millisecond}}
	resp, err := hc.Post(srv.URL, "text/plain", strings.NewReader("the body"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(bodies) != 2 || bodies[1] != "the body" {
		t.Errorf("status %d, bodies %q", resp.StatusCode, bodies)
	}
}

// A body that cannot be read twice is not retried: the 429 is the answer.
func TestRetryNeedsABodyToSendAgain(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	hc := &http.Client{Transport: &client.RetryTransport{MaxRetries: 2, BaseDelay: time.Millisecond}}
	resp, err := hc.Post(srv.URL, "text/plain", io.MultiReader(strings.NewReader("once")))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests || calls != 1 {
		t.Errorf("status %d, %d calls", resp.StatusCode, calls)
	}
}

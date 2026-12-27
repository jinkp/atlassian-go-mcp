package client_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// A transfer of a file has more time than a normal call.
func TestAllowSlowTransfer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "a")
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond)
		fmt.Fprint(w, "b")
	}))
	defer srv.Close()
	c, err := client.NewClient(client.Config{BaseURL: srv.URL, Timeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	get := func(ctx context.Context) (string, error) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		resp, err := c.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return string(b), err
	}
	if _, err := get(context.Background()); err == nil {
		t.Error("a normal call must keep its timeout")
	}
	if b, err := get(client.AllowSlowTransfer(context.Background())); err != nil || b != "ab" {
		t.Errorf("%q %v", b, err)
	}
}

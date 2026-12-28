package confluence_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
)

// What cannot be read now, and may be later, is no reason to accept it.
func TestCopyPageAdvice(t *testing.T) {
	for status, want := range map[int]string{
		http.StatusTooManyRequests:    "try again",
		http.StatusServiceUnavailable: "try again",
		http.StatusForbidden:          "use wider_access",
		http.StatusNotFound:           "use wider_access",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method != http.MethodGet:
				t.Errorf("%d: %s %s", status, r.Method, r.URL)
			case strings.HasSuffix(r.URL.Path, "/ancestors"):
				_, _ = io.WriteString(w, map[bool]string{true: `{"results":[{"id":"3","type":"page"}]}`, false: `{"results":[]}`}[strings.Contains(r.URL.Path, "/7/")])
			default:
				w.WriteHeader(status)
			}
		}))
		_, err := confluence.NewService(srv.Client(), srv.URL).CopyPage(context.Background(), "7", "9", "Copy", false)
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "try again") == strings.Contains(err.Error(), "wider_access") {
			t.Errorf("%d: %v", status, err)
		}
	}
}

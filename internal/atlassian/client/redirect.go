package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

const maxRedirects = 10

type allowReadRedirectKey struct{}

// AllowReadRedirect marks the requests made with ctx as calls to an endpoint
// that is documented to answer with a redirect. Only a GET or HEAD is ever
// followed, and the credentials stay at the configured base URL. Every other
// redirect is refused with a *RedirectError.
func AllowReadRedirect(ctx context.Context) context.Context {
	return context.WithValue(ctx, allowReadRedirectKey{}, true)
}

// RedirectError is a redirect the client refused to follow. From and To are
// scheme and host only: a path or a query string may carry private data.
type RedirectError struct {
	Method string // of the original request
	From   string
	To     string
	Reason string
}

func (e *RedirectError) Error() string {
	return fmt.Sprintf("redirect refused: %s to %s was redirected to %s: %s", e.Method, e.From, e.To, e.Reason)
}

// checkRedirect is the http.Client.CheckRedirect of a client whose credentials
// belong to baseURL. via holds the requests already made, oldest first.
func checkRedirect(baseURL string) func(req *http.Request, via []*http.Request) error {
	base := parseOrigin(baseURL)
	return func(req *http.Request, via []*http.Request) error {
		first, last := via[0], via[len(via)-1]
		refuse := func(reason string) error {
			return &RedirectError{
				Method: first.Method,
				From:   last.URL.Scheme + "://" + last.URL.Host,
				To:     req.URL.Scheme + "://" + req.URL.Host,
				Reason: reason,
			}
		}
		if first.Method != http.MethodGet && first.Method != http.MethodHead {
			return refuse("a write is never redirected")
		}
		if allowed, _ := req.Context().Value(allowReadRedirectKey{}).(bool); !allowed {
			return refuse("this endpoint is not expected to redirect; check the configured base URL")
		}
		if last.URL.Scheme == "https" && req.URL.Scheme != "https" {
			return refuse("the target is not https")
		}
		if origin(req.URL) == base && origin(last.URL) != base {
			return refuse("another host may not choose a request to this one")
		}
		if len(via) >= maxRedirects {
			return refuse("too many redirects")
		}
		return nil
	}
}

// origin is the scheme, host and port of u in a comparable form, or "" when u
// has no scheme or host. A host outside ASCII has none either: net/http dials
// its IDNA form, so its lowercase text can look like a host it is not.
func origin(u *url.URL) string {
	if u == nil || u.Scheme == "" || u.Hostname() == "" {
		return ""
	}
	for _, r := range u.Hostname() {
		if r > unicode.MaxASCII {
			return ""
		}
	}
	scheme, port := strings.ToLower(u.Scheme), u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[scheme]
	}
	return scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

func parseOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return origin(u)
}

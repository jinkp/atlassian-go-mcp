package client

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// BasicAuthTransport is an http.RoundTripper that injects an Authorization: Basic
// header on the requests to BaseURL. It wraps an inner transport (typically http.DefaultTransport).
// A request to any other scheme, host or port, or one that a redirect brought
// back from there, is sent without the header whatever the http.Client follows.
// The API token is NEVER included in error messages — errors come from the inner transport.
type BasicAuthTransport struct {
	BaseURL   string // the header goes only to this scheme, host and port; empty means never
	Email     string
	APIToken  string
	Transport http.RoundTripper // inner; defaults to http.DefaultTransport if nil
}

// RoundTrip clones the request, injects the Basic Auth header, and delegates to the
// inner transport. The original request is never mutated (safe for retries).
func (t *BasicAuthTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	inner := t.Transport
	if inner == nil {
		inner = http.DefaultTransport
	}

	// Clone to avoid mutating the original request (required by http.RoundTripper contract).
	req := r.Clone(r.Context())
	creds := t.Email + ":" + t.APIToken
	encoded := base64.StdEncoding.EncodeToString([]byte(creds))
	if t.ownRequest(r) {
		req.Header.Set("Authorization", "Basic "+encoded)
	} else {
		req.Header.Del("Authorization")
	}

	return inner.RoundTrip(req)
}

// ownRequest reports whether r, and every request whose redirect led to it,
// goes to BaseURL. net/http links each redirected request to the response that
// caused it.
func (t *BasicAuthTransport) ownRequest(r *http.Request) bool {
	base := parseOrigin(t.BaseURL)
	if base == "" {
		return false
	}
	for r != nil {
		if origin(r.URL) != base {
			return false
		}
		if r.Response == nil {
			return true
		}
		r = r.Response.Request
	}
	return false
}

// IdempotencyTransport is an http.RoundTripper that injects an Idempotency-Key header
// on every POST request. The key is a fresh UUID v4 per request, ensuring that retries
// of the same logical operation carry the same key (because RetryTransport clones the
// already-modified request, preserving the header set here).
type IdempotencyTransport struct {
	Transport http.RoundTripper // inner; defaults to http.DefaultTransport if nil
}

// RoundTrip injects Idempotency-Key on POST requests only, then delegates to inner transport.
// For non-POST methods the request is forwarded unchanged.
func (t *IdempotencyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	inner := t.Transport
	if inner == nil {
		inner = http.DefaultTransport
	}
	if r.Method == http.MethodPost {
		req := r.Clone(r.Context())
		req.Header.Set("Idempotency-Key", uuid.New().String())
		return inner.RoundTrip(req)
	}
	return inner.RoundTrip(r)
}

// RetryTransport is an http.RoundTripper that retries requests on HTTP 429
// (Too Many Requests) with exponential backoff. It respects the Retry-After
// response header when present. It does NOT retry on any other 4xx or 5xx codes.
// The wait ends with the context of the request; when it would last longer than
// its deadline, a RateLimitError is returned at once.
type RetryTransport struct {
	Transport  http.RoundTripper // inner transport; defaults to http.DefaultTransport if nil
	MaxRetries int               // number of retries (not counting the initial attempt)
	BaseDelay  time.Duration     // initial backoff delay; doubled each retry
	MaxDelay   time.Duration     // backoff cap
}

// RoundTrip sends the request, retrying on 429 up to MaxRetries times.
// Each retry closes the previous response body to avoid resource leaks.
func (t *RetryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	inner := t.Transport
	if inner == nil {
		inner = http.DefaultTransport
	}

	baseDelay := t.BaseDelay
	if baseDelay == 0 {
		baseDelay = 1 * time.Second
	}
	maxDelay := t.MaxDelay
	if maxDelay == 0 {
		maxDelay = 30 * time.Second
	}

	var (
		resp  *http.Response
		err   error
		delay = baseDelay
	)

	for attempt := 0; attempt <= t.MaxRetries; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-r.Context().Done():
				timer.Stop()
				return nil, r.Context().Err()
			case <-timer.C:
			}
			delay *= 2
			if delay > maxDelay {
				delay = maxDelay
			}
		}

		// The first attempt reads the body: the next ones need another copy of it.
		// Without this, HTTP/2 sends the request again with an empty body.
		req := r.Clone(r.Context())
		if attempt > 0 && r.GetBody != nil {
			if req.Body, err = r.GetBody(); err != nil {
				return nil, err
			}
		}
		resp, err = inner.RoundTrip(req)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode != http.StatusTooManyRequests {
			// Not a 429 — return immediately regardless of status code.
			return resp, nil
		}
		if r.Body != nil && r.Body != http.NoBody && r.GetBody == nil {
			return resp, nil // the body cannot be sent again
		}

		// 429: check for Retry-After header before using exponential backoff.
		if attempt < t.MaxRetries {
			asked := false
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, parseErr := strconv.Atoi(ra); parseErr == nil {
					delay, asked = time.Duration(secs)*time.Second, true
				}
			}
			if deadline, ok := r.Context().Deadline(); ok && time.Until(deadline) < delay {
				resp.Body.Close()
				return nil, &RateLimitError{Wait: delay, Asked: asked}
			}
			// Drain and close the 429 body before retrying.
			resp.Body.Close()
		}
	}

	// All retries exhausted — return the last 429 response.
	return resp, nil
}

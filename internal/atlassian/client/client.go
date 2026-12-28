// Package client provides a reusable HTTP client for Atlassian REST APIs.
// It composes BasicAuthTransport and RetryTransport for auth injection and
// retry-with-backoff without exposing those concerns to callers.
package client

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"
)

const (
	defaultTimeout    = 30 * time.Second
	defaultMaxRetries = 3
	userAgent         = "atlassian-go-mcp/0.1.0"
)

// HTTPDoer is the minimal interface JiraService (and any other service) needs.
// *http.Client satisfies it; httptest mocks satisfy it too.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Config holds all parameters needed to create an Atlassian API client.
type Config struct {
	BaseURL    string
	CloudID    string // only for NewCloud
	Email      string
	APIToken   string
	MaxRetries int
	Timeout    time.Duration
}

// Client wraps an http.Client with Atlassian-specific configuration.
type Client struct {
	cfg        Config
	baseURL    string
	httpClient *http.Client
	maxRetries int
	timeout    time.Duration
	secret     *regexp.Regexp // the credential, to hide it in errors; nil is nothing
	before     func(context.Context) error // what must be right before a request; nil is nothing
}

// NewClient constructs a Client from a Config. Returns an error if the
// base URL is empty. Applies sensible defaults for timeout and max retries.
func NewClient(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" {
		return nil, errors.New("base URL must not be empty")
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}

	maxRetries := cfg.MaxRetries
	if maxRetries == 0 {
		maxRetries = defaultMaxRetries
	}

	inner := http.DefaultTransport
	auth := &BasicAuthTransport{
		BaseURL:   cfg.BaseURL,
		Email:     cfg.Email,
		APIToken:  cfg.APIToken,
		Transport: inner,
	}
	idempotency := &IdempotencyTransport{
		Transport: auth,
	}
	retry := &RetryTransport{
		Transport:  idempotency,
		MaxRetries: maxRetries,
		BaseDelay:  1 * time.Second,
		MaxDelay:   30 * time.Second,
	}

	return &Client{
		cfg:     cfg,
		baseURL: cfg.BaseURL,
		secret:  secretPattern(cfg),
		httpClient: &http.Client{
			Transport:     retry,
			Timeout:       timeout,
			CheckRedirect: checkRedirect(cfg.BaseURL),
		},
		maxRetries: maxRetries,
		timeout:    timeout,
	}, nil
}

// ForBaseURL returns a client with the same credentials and settings for another
// Atlassian API host. The credentials go to a host only when a client was built
// for it on purpose.
func (c *Client) ForBaseURL(baseURL string) (*Client, error) {
	cfg := c.cfg
	cfg.BaseURL = baseURL
	return NewClient(cfg)
}

// Do executes an HTTP request using the underlying http.Client. A refused
// redirect is a *RedirectError, and a 429 that cannot be waited for a
// *RateLimitError. The text of an error never has the credential.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if c.before != nil {
		if err := c.before(req.Context()); err != nil {
			return nil, err
		}
	}
	req.Header.Set("User-Agent", userAgent)
	hc := c.httpClient
	if slow, _ := req.Context().Value(allowSlowTransferKey{}).(bool); slow {
		other := *hc
		other.Timeout = max(transferTimeout, hc.Timeout)
		hc = &other
	}
	resp, err := hc.Do(req)
	var refused *RedirectError
	if errors.As(err, &refused) {
		return nil, refused // without the *url.Error, which prints the query string
	}
	var limit *RateLimitError
	if errors.As(err, &limit) {
		return nil, limit
	}
	if err == nil {
		c.hideSecret(resp)
	}
	return resp, err
}

// BaseURL returns the configured base URL.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// Timeout returns the configured HTTP timeout.
func (c *Client) Timeout() time.Duration {
	return c.timeout
}

// MaxRetries returns the configured max retry count.
func (c *Client) MaxRetries() int {
	return c.maxRetries
}

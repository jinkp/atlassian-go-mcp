package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const cloudID = "11223344-a1b2-3c4d-5e6f-aabbccddeeff"

func TestCloudAddresses(t *testing.T) {
	cfg := Config{BaseURL: "https://acme.atlassian.net", Email: "a", APIToken: "tok"}
	c, err := NewCloud(cfg)
	if err != nil || c.JiraURL != cfg.BaseURL || c.ConfluenceURL != cfg.BaseURL || c.SiteURL != cfg.BaseURL || c.API != c.Site {
		t.Errorf("without a cloud ID nothing changes: %+v, %v", c, err)
	}
	cfg.CloudID = " " + cloudID + " "
	c, err = NewCloud(cfg)
	if err != nil || c.JiraURL != "https://api.atlassian.com/ex/jira/"+cloudID || c.ConfluenceURL != "https://api.atlassian.com/ex/confluence/"+cloudID || c.SiteURL != cfg.BaseURL {
		t.Errorf("%+v, %v", c, err)
	}
	for _, bad := range []string{"acme", "https://acme.atlassian.net", cloudID + "/../x", cloudID + "  # mine", strings.Repeat("a", 36)} {
		cfg.CloudID = bad
		if _, err := NewCloud(cfg); err == nil || !strings.Contains(err.Error(), "ATLASSIAN_CLOUD_ID") || !strings.Contains(err.Error(), "_edge/tenant_info") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// Each client sends the token only to its own address.
func TestCloudCredentials(t *testing.T) {
	seen, asked := map[string]bool{}, 0
	server := func(name string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _, ok := r.BasicAuth()
			if r.URL.Path == "/_edge/tenant_info" {
				if ok {
					t.Error("the site was asked for its ID with the token")
				}
				asked++
				_, _ = io.WriteString(w, `{"cloudId":"`+strings.ToUpper(cloudID)+`"}`)
				return
			}
			seen[name+r.URL.Path] = ok
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	site, gateway := server("site"), server("gateway")
	old := gatewayURL
	gatewayURL = gateway
	defer func() { gatewayURL = old }()
	c, err := NewCloud(Config{BaseURL: site, Email: "a", APIToken: "tok", CloudID: cloudID})
	if err != nil {
		t.Fatal(err)
	}
	get := func(cl *Client, url string) {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		resp, err := cl.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	get(c.API, c.JiraURL+"/a")
	get(c.API, c.ConfluenceURL+"/b")
	get(c.API, c.SiteURL+"/c")
	get(c.Site, c.SiteURL+"/d")
	get(c.Site, c.JiraURL+"/e")
	if asked != 1 {
		t.Errorf("the site was asked %d times for its ID, want 1", asked)
	}
	want := map[string]bool{"gateway/ex/jira/" + cloudID + "/a": true, "gateway/ex/confluence/" + cloudID + "/b": true, "site/c": false, "site/d": true, "gateway/ex/jira/" + cloudID + "/e": false}
	for k, w := range want {
		if got, ok := seen[k]; !ok || got != w {
			t.Errorf("%s: token %v (seen %v), want %v", k, got, ok, w)
		}
	}
}

// An ID that the site does not confirm as its own sends nothing to the API,
// and a write that was not sent is not one whose result is unknown.
func TestCloudIDOfAnotherSite(t *testing.T) {
	sent := 0
	gateway := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent++ }))
	defer gateway.Close()
	old := gatewayURL
	gatewayURL = gateway.URL
	defer func() { gatewayURL = old }()
	for name, answer := range map[string]http.HandlerFunc{
		"another ID": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"cloudId":"99999999-a1b2-3c4d-5e6f-aabbccddeeff"}`)
		},
		"no ID":       func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{}`) },
		"not found":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
		"redirection": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, gateway.URL, http.StatusFound) },
	} {
		site := httptest.NewServer(answer)
		c, err := NewCloud(Config{BaseURL: site.URL, Email: "a", APIToken: "tok", CloudID: cloudID})
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest(http.MethodPost, c.JiraURL+"/a", nil)
		_, err = c.API.Do(req)
		if !errors.Is(err, ErrCloudID) || !strings.Contains(err.Error(), "ATLASSIAN_CLOUD_ID") || !strings.Contains(err.Error(), "nothing was sent") || MayBeDone(err) || sent != 0 {
			t.Errorf("%s: sent %d, %v", name, sent, err)
		}
		site.Close()
	}
}

// A slow site makes each request wait only for its own time, not in a queue.
func TestCloudIDCheckOfASlowSite(t *testing.T) {
	release := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer site.Close()
	defer close(release)
	c, err := NewCloud(Config{BaseURL: site.URL, Email: "a", APIToken: "tok", CloudID: cloudID, Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	do := func(wait time.Duration) error {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.JiraURL+"/a", nil)
		_, err := c.API.Do(req)
		return err
	}
	first := make(chan error, 1)
	go func() { first <- do(3 * time.Second) }()
	time.Sleep(200 * time.Millisecond) // the first one is asking
	start := time.Now()
	if err := do(100 * time.Millisecond); !errors.Is(err, ErrCloudID) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v", err)
	}
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Errorf("it waited %s for the other request", took)
	}
	if err := <-first; !errors.Is(err, ErrCloudID) {
		t.Errorf("first: %v", err)
	}
}

// A 429 of the site is waited for as one of the API.
func TestCloudIDCheckWaitsFor429(t *testing.T) {
	asked := 0
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"cloudId":"`+cloudID+`"}`)
	}))
	defer site.Close()
	sent := 0
	gateway := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent++ }))
	defer gateway.Close()
	old := gatewayURL
	gatewayURL = gateway.URL
	defer func() { gatewayURL = old }()
	c, err := NewCloud(Config{BaseURL: site.URL, Email: "a", APIToken: "tok", CloudID: cloudID})
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, c.JiraURL+"/a", nil)
	resp, err := c.API.Do(req)
	if err != nil || asked != 2 || sent != 1 {
		t.Fatalf("asked %d, sent %d, %v", asked, sent, err)
	}
	resp.Body.Close()
}

// The wait that a 429 asks for ends with the request: it is not slept in vain.
func TestRetryDoesNotOutlastTheRequest(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "4")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "slow down")
	}))
	defer s.Close()
	c, err := NewClient(Config{BaseURL: s.URL, Email: "a", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	_, err = c.Do(req)
	var limit *RateLimitError
	if !errors.As(err, &limit) || !errors.Is(err, RateLimited("of any service")) || MayBeDone(err, RateLimited("of any service")) ||
		!strings.Contains(err.Error(), "rate limited") || !strings.Contains(err.Error(), "Retry-After: 4s") || strings.Contains(err.Error(), s.URL) || time.Since(start) > time.Second {
		t.Errorf("%v after %s", err, time.Since(start))
	}

	ctx, cancel = context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start = time.Now()
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if _, err := c.Do(req); !errors.Is(err, context.Canceled) || time.Since(start) > 2*time.Second {
		t.Errorf("canceled: %v after %s", err, time.Since(start))
	}
}

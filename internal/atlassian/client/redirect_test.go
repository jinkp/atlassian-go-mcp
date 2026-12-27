package client_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

const testToken = "tok-never-shown"

// hit is one request as a fake host received it.
type hit struct {
	method, host, path string
	auth               bool
}

// fakeNet serves made-up host names from local servers only: every name not
// registered fails to dial.
type fakeNet struct {
	t     *testing.T
	addrs map[string]string // "host:port" -> listener address
	hits  []hit
}

func newFakeNet(t *testing.T) *fakeNet {
	t.Helper()
	n := &fakeNet{t: t, addrs: map[string]string{}}
	old := http.DefaultTransport
	http.DefaultTransport = &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, // local test certificates
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			local, ok := n.addrs[strings.ToLower(addr)]
			if !ok {
				return nil, errors.New("fakeNet: unknown host " + addr)
			}
			return (&net.Dialer{}).DialContext(ctx, network, local)
		},
	}
	t.Cleanup(func() { http.DefaultTransport = old })
	return n
}

// serve registers origin ("https://a.example", "http://a.example:81").
func (n *fakeNet) serve(origin string, h http.HandlerFunc) {
	n.t.Helper()
	rec := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.hits = append(n.hits, hit{r.Method, origin, r.URL.Path, r.Header.Get("Authorization") != ""})
		h(w, r)
	})
	scheme, addr, _ := strings.Cut(origin, "://")
	if !strings.Contains(addr, ":") {
		addr += map[string]string{"https": ":443", "http": ":80"}[scheme]
	}
	var srv *httptest.Server
	if scheme == "https" {
		srv = httptest.NewTLSServer(rec)
	} else {
		srv = httptest.NewServer(rec)
	}
	n.t.Cleanup(srv.Close)
	n.addrs[addr] = srv.Listener.Addr().String()
}

func ok(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "content") }

func to(status int, location string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", location)
		w.WriteHeader(status)
	}
}

func newTestClient(t *testing.T, base string) *client.Client {
	t.Helper()
	c, err := client.NewClient(client.Config{BaseURL: base, Email: "user@example.com", APIToken: testToken})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func send(t *testing.T, c client.HTTPDoer, ctx context.Context, method, url string) (string, error) {
	t.Helper()
	var body io.Reader
	if method != http.MethodGet {
		body = strings.NewReader(`{"a":1}`)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b), nil
}

const base = "https://acme.example"

var elsewhere = map[string]string{
	"another host":  "https://evil.example",
	"subdomain":     "https://sub.acme.example",
	"suffix":        "https://acme.example.evil.example",
	"another port":  "https://acme.example:8443",
	"https to http": "http://acme.example",
}

// wantRefused checks the error: typed, names the target host, and carries
// neither the token nor any query string.
func wantRefused(t *testing.T, err error, target string) {
	t.Helper()
	var re *client.RedirectError
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a *RedirectError", err)
	}
	if !strings.Contains(err.Error(), target) {
		t.Errorf("error %q does not name %s", err, target)
	}
	for _, secret := range []string{testToken, "sig=", "jql=", "?"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q contains %q", err, secret)
		}
	}
}

func TestRedirect_ReadsAreRefusedByDefault(t *testing.T) {
	targets := map[string]string{"same host": base}
	for name, origin := range elsewhere {
		targets[name] = origin
	}
	for name, origin := range targets {
		t.Run(name, func(t *testing.T) {
			n := newFakeNet(t)
			if origin != base {
				n.serve(origin, ok)
			}
			n.serve(base, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/start" {
					to(http.StatusFound, origin+"/next?sig=abc")(w, r)
					return
				}
				ok(w, r)
			})
			_, err := send(t, newTestClient(t, base), context.Background(), http.MethodGet, base+"/start?jql=secret")
			wantRefused(t, err, origin)
			if len(n.hits) != 1 {
				t.Errorf("requests = %+v, want only the first", n.hits)
			}
		})
	}
}

func TestRedirect_WritesAreNeverFollowed(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, status := range []int{301, 302, 303, 307, 308} {
			for _, origin := range []string{base, "https://evil.example"} {
				t.Run(method+" "+http.StatusText(status)+" "+origin, func(t *testing.T) {
					n := newFakeNet(t)
					n.serve("https://evil.example", ok)
					n.serve(base, func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/start" {
							to(status, origin+"/next")(w, r)
							return
						}
						ok(w, r)
					})
					// Even a context that allows redirects allows only reads.
					ctx := client.AllowReadRedirect(context.Background())
					_, err := send(t, newTestClient(t, base), ctx, method, base+"/start")
					wantRefused(t, err, origin)
					if len(n.hits) != 1 {
						t.Errorf("requests = %+v, want only the write", n.hits)
					}
				})
			}
		}
	}
}

func TestRedirect_NeededReadSameHostKeepsTheHeader(t *testing.T) {
	// The explicit default port and the letter case are the same origin.
	for _, origin := range []string{base, "https://ACME.example:443"} {
		n := newFakeNet(t)
		n.serve(base, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/start" {
				to(http.StatusFound, origin+"/next")(w, r)
				return
			}
			ok(w, r)
		})
		body, err := send(t, newTestClient(t, base), client.AllowReadRedirect(context.Background()), http.MethodGet, base+"/start")
		if err != nil || body != "content" {
			t.Fatalf("body, err = %q, %v", body, err)
		}
		if len(n.hits) != 2 || !n.hits[0].auth || !n.hits[1].auth {
			t.Errorf("hits = %+v, want the header on both", n.hits)
		}
	}
}

func TestRedirect_NeededReadElsewhereHasNoHeader(t *testing.T) {
	for name, origin := range elsewhere {
		if name == "https to http" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			n := newFakeNet(t)
			n.serve(base, to(http.StatusMovedPermanently, origin+"/file?sig=abc"))
			n.serve(origin, ok)
			body, err := send(t, newTestClient(t, base), client.AllowReadRedirect(context.Background()), http.MethodGet, base+"/start")
			if err != nil || body != "content" {
				t.Fatalf("body, err = %q, %v", body, err)
			}
			if len(n.hits) != 2 || !n.hits[0].auth || n.hits[1].auth {
				t.Errorf("hits = %+v, want the header only on the first", n.hits)
			}
		})
	}
}

func TestRedirect_NeededReadNeverDropsToHTTP(t *testing.T) {
	for _, origin := range []string{"http://acme.example", "http://media.example"} {
		n := newFakeNet(t)
		n.serve(base, to(http.StatusFound, origin+"/file?sig=abc"))
		n.serve(origin, ok)
		_, err := send(t, newTestClient(t, base), client.AllowReadRedirect(context.Background()), http.MethodGet, base+"/start")
		wantRefused(t, err, origin)
		if len(n.hits) != 1 {
			t.Errorf("requests = %+v, want only the first", n.hits)
		}
	}
}

// The other host would choose which authenticated request is made.
func TestRedirect_LeavingAndComingBackIsRefused(t *testing.T) {
	n := newFakeNet(t)
	n.serve(base, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			to(http.StatusFound, "https://evil.example/hop")(w, r)
			return
		}
		ok(w, r)
	})
	n.serve("https://evil.example", to(http.StatusFound, base+"/chosen?sig=abc"))
	_, err := send(t, newTestClient(t, base), client.AllowReadRedirect(context.Background()), http.MethodGet, base+"/start")
	wantRefused(t, err, base)
	if len(n.hits) != 2 || n.hits[1].auth {
		t.Errorf("hits = %+v, want two and no header on the second", n.hits)
	}
}

func TestRedirect_LoopEnds(t *testing.T) {
	n := newFakeNet(t)
	n.serve(base, to(http.StatusFound, base+"/start"))
	_, err := send(t, newTestClient(t, base), client.AllowReadRedirect(context.Background()), http.MethodGet, base+"/start")
	wantRefused(t, err, base)
	if len(n.hits) > 10 {
		t.Errorf("%d requests", len(n.hits))
	}
}

// Second layer: the transport alone, in an http.Client that follows everything.
func TestBasicAuthTransport_HeaderStaysAtBaseURL(t *testing.T) {
	bare := func(b string) *http.Client {
		return &http.Client{Transport: &client.BasicAuthTransport{BaseURL: b, Email: "user@example.com", APIToken: testToken}}
	}
	for name, origin := range elsewhere {
		t.Run("redirect to "+name, func(t *testing.T) {
			n := newFakeNet(t)
			n.serve(base, to(http.StatusFound, origin+"/next"))
			n.serve(origin, ok)
			if _, err := send(t, bare(base), context.Background(), http.MethodGet, base+"/start"); err != nil {
				t.Fatal(err)
			}
			if len(n.hits) != 2 || !n.hits[0].auth || n.hits[1].auth {
				t.Errorf("hits = %+v, want the header only on the first", n.hits)
			}
		})
		// A pagination link is a first request, not a redirect.
		t.Run("direct to "+name, func(t *testing.T) {
			n := newFakeNet(t)
			n.serve(origin, ok)
			if _, err := send(t, bare(base), context.Background(), http.MethodGet, origin+"/page2"); err != nil {
				t.Fatal(err)
			}
			if len(n.hits) != 1 || n.hits[0].auth {
				t.Errorf("hits = %+v, want no header", n.hits)
			}
		})
	}
	t.Run("leaves and comes back", func(t *testing.T) {
		n := newFakeNet(t)
		n.serve("https://evil.example", to(http.StatusFound, base+"/chosen"))
		n.serve(base, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/start" {
				to(http.StatusFound, "https://evil.example/hop")(w, r)
				return
			}
			ok(w, r)
		})
		if _, err := send(t, bare(base), context.Background(), http.MethodGet, base+"/start"); err != nil {
			t.Fatal(err)
		}
		if len(n.hits) != 3 || !n.hits[0].auth || n.hits[1].auth || n.hits[2].auth {
			t.Errorf("hits = %+v, want the header only on the first", n.hits)
		}
	})
	t.Run("no base URL means no header", func(t *testing.T) {
		n := newFakeNet(t)
		n.serve(base, ok)
		if _, err := send(t, bare(""), context.Background(), http.MethodGet, base+"/start"); err != nil {
			t.Fatal(err)
		}
		if len(n.hits) != 1 || n.hits[0].auth {
			t.Errorf("hits = %+v, want no header", n.hits)
		}
	})
}

func TestForBaseURL_MovesTheHeaderToTheOtherHost(t *testing.T) {
	const other = "https://api.example"
	n := newFakeNet(t)
	n.serve(base, ok)
	n.serve(other, ok)
	c := newTestClient(t, base)
	o, err := c.ForBaseURL(other)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		c    *client.Client
		url  string
		auth bool
	}{{c, base, true}, {c, other, false}, {o, other, true}, {o, base, false}} {
		n.hits = nil
		if _, err := send(t, step.c, context.Background(), http.MethodGet, step.url+"/x"); err != nil {
			t.Fatal(err)
		}
		if n.hits[0].auth != step.auth {
			t.Errorf("client of %s to %s: header = %v, want %v", step.c.BaseURL(), step.url, n.hits[0].auth, step.auth)
		}
	}
	if o.BaseURL() != other || o.Timeout() != c.Timeout() || o.MaxRetries() != c.MaxRetries() {
		t.Errorf("ForBaseURL changed more than the base URL: %+v", o)
	}
	if _, err := c.ForBaseURL(""); err == nil {
		t.Error("an empty base URL was accepted")
	}
}

// U+0130 lowercases to an ASCII "i", but net/http dials it as another (IDNA) host.
func TestBasicAuthTransport_LookAlikeHostGetsNoHeader(t *testing.T) {
	const site, dialed = "http://atlassian.example", "http://xn--atlassian-ckf.example"
	for _, lookAlike := range []string{"http://atlass\u0130an.example", "http://atlass%C4%B0an.example"} {
		n := newFakeNet(t)
		n.serve(site, to(http.StatusFound, lookAlike+"/next"))
		n.serve(dialed, ok)
		c := newTestClient(t, site)
		ctx := client.AllowReadRedirect(context.Background())
		for _, start := range []string{site, lookAlike} { // a redirect, and a direct link
			n.hits = nil
			if _, err := send(t, c, ctx, http.MethodGet, start+"/start"); err != nil {
				t.Fatal(err)
			}
			if last := n.hits[len(n.hits)-1]; last.host != dialed || last.auth {
				t.Errorf("from %s: last request = %+v, want %s without the header", start, last, dialed)
			}
		}
	}
}

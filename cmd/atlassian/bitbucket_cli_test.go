package main_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	fakeToken  = "ATATT-fake-token-value"
	addressVar = "github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket.CloudBaseURL"
	prPath     = "/repositories/acme/shop/pullrequests"
)

// cli is the real binary, built to talk to a fake Bitbucket.
type cli struct {
	t    *testing.T
	bin  string
	home string
	env  []string
	url  string
	// answer handles the requests; the test sets it.
	answer http.HandlerFunc
	seen   []string // "GET /path?query"
	bodies []string
}

func buildCLI(t *testing.T, ldflags string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "atlassian")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-ldflags", ldflags, "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	c := &cli{t: t, home: t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.seen = append(c.seen, r.Method+" "+r.URL.RequestURI())
		b, _ := io.ReadAll(r.Body)
		c.bodies = append(c.bodies, string(b))
		if u, p, _ := r.BasicAuth(); u != "ana" || p != fakeToken {
			t.Errorf("credentials not sent to %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		c.answer(w, r)
	}))
	t.Cleanup(srv.Close)
	c.url = srv.URL
	c.bin = buildCLI(t, "-X "+addressVar+"="+srv.URL+" -X main.version=v9.9.9")
	c.env = []string{"BITBUCKET_USERNAME=ana", "BITBUCKET_API_TOKEN=" + fakeToken}
	return c
}

// run runs the binary with a home of its own and only the credentials of c.
func (c *cli) run(args ...string) (stdout, stderr string, code int) {
	c.t.Helper()
	c.seen, c.bodies = nil, nil
	cmd := exec.Command(c.bin, args...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "HOME=" + c.home, "USERPROFILE=" + c.home,
		// a request that is not for the fake server never leaves this machine
		"HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1"}, c.env...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		c.t.Fatal(err)
	}
	if strings.Contains(out.String()+errOut.String(), fakeToken) {
		c.t.Errorf("%v shows the token", args)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// bb runs a command of the repository acme/shop that must succeed, and returns
// what it printed as JSON.
func (c *cli) bb(args ...string) any {
	c.t.Helper()
	out, errOut, code := c.run(append(append([]string{"bitbucket"}, args...), "--workspace", "acme", "--repo", "shop", "-o", "json")...)
	if code != 0 {
		c.t.Fatalf("%v: exit %d: %s", args, code, errOut)
	}
	var v any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		c.t.Fatalf("%v does not print JSON: %v\n%s", args, err, out)
	}
	return v
}

// at reads a path such as "0.source.commit.hash".
func at(v any, path string) any {
	for _, k := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[k]
		case []any:
			var i int
			if _, err := fmt.Sscan(k, &i); err != nil || i >= len(x) {
				return nil
			}
			v = x[i]
		default:
			return nil
		}
	}
	return v
}

func (c *cli) want(v any, fields map[string]any) {
	c.t.Helper()
	for path, w := range fields {
		if got := at(v, path); got != w {
			c.t.Errorf("%s = %v, want %v", path, got, w)
		}
	}
}

func reply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// The shapes are those of the OpenAPI file of Bitbucket Cloud (2026-12-27). It
// gives the commits of a pull request with 12 digits.
const (
	anaJSON = `{"type":"user","display_name":"Ana López","nickname":"ana","uuid":"{a-1}","account_id":"557058:1","links":{"self":{"href":"https://x"}}}`
	prJSON  = `{"type":"pullrequest","id":7,"title":"PRDPAY-7 Reporte","state":"OPEN","draft":false,
 "source":{"branch":{"name":"feature/PRDPAY-7"},"commit":{"type":"commit","hash":"728c8bad1813"},"repository":{"type":"repository","full_name":"acme/shop","uuid":"{r}"}},
 "destination":{"branch":{"name":"integration"},"commit":{"type":"commit","hash":"6a2c16e4a152"},"repository":{"type":"repository","full_name":"acme/shop","uuid":"{r}"}},
 "author":` + anaJSON + `,"merge_commit":null,"closed_by":null,"reason":"",
 "participants":[{"type":"participant","user":` + anaJSON + `,"role":"REVIEWER","approved":true,"state":"approved","participated_on":"2026-12-27T10:00:00+00:00"},
  {"type":"participant","user":` + anaJSON + `,"role":"REVIEWER","approved":false,"state":null,"participated_on":null}],
 "created_on":"2026-12-26T10:00:00+00:00","updated_on":"2026-12-27T10:00:00+00:00","links":{"html":{"href":"https://bitbucket.org/acme/shop/pull-requests/7"}}}`
)

func TestVersion(t *testing.T) {
	bin := buildCLI(t, "-X main.version=v9.9.9")
	c := &cli{t: t, bin: bin, home: t.TempDir()} // no credentials
	out, errOut, code := c.run("version", "-o", "json")
	var v map[string]string
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || len(v) != 1 || v["version"] != "v9.9.9" {
		t.Errorf("exit %d, %q, %q", code, out, errOut)
	}
	if out, _, code := c.run("version"); code != 0 || strings.TrimSpace(out) != "v9.9.9" {
		t.Errorf("exit %d, %q", code, out)
	}
	if e, _ := os.ReadDir(c.home); len(e) != 0 {
		t.Errorf("it wrote in the home: %v", e)
	}
	if _, _, code := c.run("bitbucket", "whoami"); code != 1 {
		t.Errorf("without credentials: exit %d", code)
	}
}

func TestBitbucketCommands(t *testing.T) {
	c := newCLI(t)
	inPR := map[string]any{"id": 7.0, "source.commit.hash": "728c8bad1813", "destination.commit.hash": "6a2c16e4a152",
		"source.branch.name": "feature/PRDPAY-7", "destination.repository.full_name": "acme/shop", "author.uuid": "{a-1}",
		"participants.0.user.uuid": "{a-1}", "participants.0.state": "approved", "participants.0.participated_on": "2026-12-27T10:00:00+00:00"}

	t.Run("every command that prints a pull request has its commits", func(t *testing.T) {
		for _, args := range [][]string{
			{"pr", "get", "7"},
			{"pr", "create", "--title", "t", "--source", "a", "--destination", "integration"},
			{"pr", "update", "7", "--title", "t"},
			{"pr", "merge", "7", "--strategy", "merge_commit", "--message", "m"},
		} {
			c.answer = reply(200, prJSON)
			c.want(c.bb(args...), inPR)
		}
		c.answer = reply(200, `{"values":[`+prJSON+`]}`)
		c.want(at(c.bb("pr", "list"), "0"), inPR)
	})

	t.Run("a merge that goes to the queue prints the pull request", func(t *testing.T) {
		c.answer = func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.Header().Set("Location", "https://x/task-status/1")
				w.WriteHeader(202)
				return
			}
			reply(200, prJSON)(w, r)
		}
		c.want(c.bb("pr", "merge", "7"), map[string]any{"id": 7.0, "state": "OPEN"})
	})

	t.Run("a merge that was accepted and cannot be read again is not known", func(t *testing.T) {
		for _, status := range []int{403, 404, 429, 500} {
			c.answer = func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					w.WriteHeader(202)
					return
				}
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(status)
			}
			out, errOut, code := c.run("bitbucket", "pr", "merge", "7", "--workspace", "acme", "--repo", "shop", "-o", "json")
			if code != 9 || out != "" || !strings.Contains(errOut, "Bitbucket accepted the merge") {
				t.Errorf("%d: exit %d, %q, %q", status, code, out, errOut)
			}
		}
	})

	t.Run("list by several states and a query", func(t *testing.T) {
		c.answer = reply(200, `{"values":[]}`)
		if v := c.bb("pr", "list", "--state", "open", "--state", "MERGED", "--query", `source.branch.name ~ "PRDPAY-123"`); len(v.([]any)) != 0 {
			t.Errorf("%v", v)
		}
		if want := `GET ` + prPath + `?pagelen=50&q=source.branch.name+~+%22PRDPAY-123%22&state=OPEN&state=MERGED`; len(c.seen) != 1 || c.seen[0] != want {
			t.Errorf("asked %q, want %q", c.seen, want)
		}
		if _, errOut, code := c.run("bitbucket", "pr", "list", "--state", "ALL", "--workspace", "acme", "--repo", "shop"); code == 0 || len(c.seen) != 0 || !strings.Contains(errOut, "SUPERSEDED") {
			t.Errorf("a state that does not exist: exit %d, %q, %v", code, errOut, c.seen)
		}
	})

	t.Run("comments say who wrote them", func(t *testing.T) {
		c.answer = reply(200, `{"values":[{"type":"pullrequest_comment","id":1,"created_on":"2026-12-27T10:00:00+00:00","content":{"raw":"hi"},"user":`+anaJSON+`,"deleted":false,"pending":true,"inline":{"path":"a.go","to":3}},
 {"id":2,"created_on":"2026-12-27T10:00:00+00:00","content":{"raw":"ok"},"user":`+anaJSON+`,"deleted":true,"pending":false,"resolution":{"type":"x","user":`+anaJSON+`}}]}`)
		c.want(c.bb("pr", "comments", "7"), map[string]any{"0.user.uuid": "{a-1}", "0.user.nickname": "ana", "0.user.display_name": "Ana López", "0.pending": true, "0.inline.path": "a.go",
			"0.content.raw": "hi", "1.deleted": true, "1.pending": nil, "1.resolution.user.uuid": "{a-1}"})
	})

	t.Run("tasks, all the pages", func(t *testing.T) {
		c.answer = func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "" {
				fmt.Fprintf(w, `{"values":[{"id":11,"state":"UNRESOLVED","content":{"raw":"one"},"creator":%s,"comment":{"id":5}}],"next":"%s%s/7/tasks?page=2"}`, anaJSON, c.url, prPath)
				return
			}
			fmt.Fprint(w, `{"values":[{"id":12,"state":"RESOLVED","content":{"raw":"two"}}]}`)
		}
		v := c.bb("pr", "task", "list", "7")
		c.want(v, map[string]any{"0.id": 11.0, "0.state": "UNRESOLVED", "0.content.raw": "one", "0.creator.uuid": "{a-1}", "0.comment.id": 5.0, "1.id": 12.0, "1.state": "RESOLVED"})
		if len(c.seen) != 2 || !strings.HasPrefix(c.seen[0], "GET "+prPath+"/7/tasks") {
			t.Errorf("asked %v", c.seen)
		}
	})

	activity := func(last http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("ctx") == "" {
				fmt.Fprintf(w, `{"pagelen":20,"values":[{"approval":{"date":"2026-12-27T10:00:00+00:00","user":%s},"pull_request":{"type":"pullrequest","id":7,"title":"t"}},
 {"something_new":{"n":118571088},"pull_request":{"id":7}}],"next":"%s%s/7/activity?ctx=x"}`, anaJSON, c.url, prPath)
				return
			}
			last(w, r)
		}
	}
	t.Run("activity, all the pages, in order, with what it does not know", func(t *testing.T) {
		c.answer = activity(reply(200, `{"values":[{"update":{"date":"2026-12-26T10:00:00+00:00","state":"OPEN","source":{"commit":{"hash":"728c8bad1813"},"branch":{"name":"a"}},"destination":{"branch":{"name":"integration"}}}},{"comment":{"id":3}},{"changes_requested":{"date":"d"}}]}`))
		v := c.bb("pr", "activity", "7")
		c.want(v, map[string]any{"0.approval.date": "2026-12-27T10:00:00+00:00", "0.approval.user.uuid": "{a-1}", "1.something_new.n": 118571088.0, "2.update.state": "OPEN",
			"2.update.source.commit.hash": "728c8bad1813", "2.update.destination.branch.name": "integration", "3.comment.id": 3.0, "4.changes_requested.date": "d", "5": nil})
		if len(c.seen) != 2 || c.seen[0] != "GET "+prPath+"/7/activity?pagelen=50" {
			t.Errorf("asked %v", c.seen)
		}
		// an id is the same number in every format, also one that a float64 cannot hold
		c.answer = reply(200, `{"values":[{"comment":{"id":118571088,"big":9007199254740993,"ratio":0.5}}]}`)
		for _, format := range []string{"json", "yaml", "table"} {
			out, errOut, code := c.run("bitbucket", "pr", "activity", "7", "--workspace", "acme", "--repo", "shop", "-o", format)
			for _, want := range []string{"118571088", "9007199254740993", "0.5"} {
				if code != 0 || !strings.Contains(out, want) || strings.Contains(out, `"`+want+`"`) {
					t.Errorf("%s: exit %d, %q lacks the number %s: %s", format, code, out, want, errOut)
				}
			}
		}
	})

	t.Run("a page that fails is never a shorter list", func(t *testing.T) {
		for name, last := range map[string]http.HandlerFunc{
			"error":          reply(500, `{}`),
			"empty":          reply(200, ``),
			"another object": reply(200, `{"message":"maintenance"}`),
			"not JSON":       reply(200, `<html>`),
			"a loop": func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"values":[],"next":"%s%s"}`, c.url, r.URL.RequestURI())
			},
		} {
			c.answer = activity(last)
			out, errOut, code := c.run("bitbucket", "pr", "activity", "7", "--workspace", "acme", "--repo", "shop", "-o", "json")
			if code == 0 || out != "" || !strings.Contains(errOut, "error: ") {
				t.Errorf("%s: exit %d, %q, %q", name, code, out, errOut)
			}
		}
	})

	t.Run("whoami", func(t *testing.T) {
		c.answer = reply(200, anaJSON)
		out, errOut, code := c.run("bitbucket", "whoami", "-o", "json")
		var v map[string]any
		if code != 0 || json.Unmarshal([]byte(out), &v) != nil || len(v) != 3 || v["uuid"] != "{a-1}" || v["nickname"] != "ana" || v["display_name"] != "Ana López" {
			t.Errorf("exit %d, %q, %q", code, out, errOut)
		}
		if len(c.seen) != 1 || c.seen[0] != "GET /user" {
			t.Errorf("asked %v", c.seen)
		}
		c.answer = reply(200, `{"message":"maintenance"}`)
		if out, _, code := c.run("bitbucket", "whoami", "-o", "json"); code == 0 || out != "" {
			t.Errorf("an answer that names nobody: exit %d, %q", code, out)
		}
	})

	t.Run("the other writes", func(t *testing.T) {
		c.answer = reply(200, `{"id":5,"content":{"raw":"hi"},"user":`+anaJSON+`,"created_on":"d"}`)
		c.want(c.bb("pr", "comment", "7", "--message", "hi"), map[string]any{"id": 5.0, "user.uuid": "{a-1}"})
		if len(c.bodies) != 1 || c.bodies[0] != `{"content":{"raw":"hi"}}` {
			t.Errorf("sent %v", c.bodies)
		}
		for args, path := range map[string]string{"pr approve 7": "POST " + prPath + "/7/approve", "pr decline 7": "POST " + prPath + "/7/decline",
			"pr task resolve 7 --task 3": "PUT " + prPath + "/7/tasks/3"} {
			_, errOut, code := c.run(append(strings.Fields("bitbucket "+args), "--workspace", "acme", "--repo", "shop")...)
			if code != 0 || len(c.seen) != 1 || c.seen[0] != path {
				t.Errorf("%s: exit %d, %v, %s", args, code, c.seen, errOut)
			}
		}
	})

	t.Run("exit codes", func(t *testing.T) {
		hangUp := func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		}
		cut := func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "900")
			_, _ = io.WriteString(w, `{"id":7`)
		}
		read, write := []string{"pr", "get", "7"}, []string{"pr", "merge", "7"}
		for _, x := range []struct {
			name   string
			args   []string
			answer http.HandlerFunc
			code   int
			says   string
		}{
			{"400", read, reply(400, `{"type":"error","error":{"message":"bad query"}}`), 2, "bad query"},
			{"404", read, reply(404, `{"type":"error","error":{"message":"no"}}`), 3, "not found"},
			{"401", read, reply(401, `{"type":"error","error":{"message":"Token is invalid"}}`), 4, "Token is invalid"},
			{"403", read, reply(403, `{"type":"error","error":{"message":"no scope","detail":{"required":["read:pullrequest:bitbucket"],"granted":["x"]}}}`), 5, "read:pullrequest:bitbucket"},
			{"403 without a body", write, reply(403, ``), 5, "unauthorized"},
			{"409", write, reply(409, `{"type":"error","error":{"message":"refs changed"}}`), 6, "refs changed"},
			{"no answer", read, hangUp, 7, "request failed"},
			{"an answer that is cut", read, cut, 7, "unexpected EOF"},
			{"an answer to a write that is cut", write, cut, 9, "result is not known"},
			{"500 on a read", read, reply(500, `oops`), 2, "500"},
			{"no answer to a write", write, hangUp, 9, "result is not known"},
			{"the merge took too long", write, reply(555, `{"type":"error","error":{"message":"timeout"}}`), 9, "result is not known"},
			{"a write with an answer that is not JSON", write, reply(200, `<html>`), 9, "result is not known"},
			{"a write that is refused", write, reply(400, `{"type":"error","error":{"message":"not approved"}}`), 2, "not approved"},
		} {
			c.answer = x.answer
			out, errOut, code := c.run(append(append([]string{"bitbucket"}, x.args...), "--workspace", "acme", "--repo", "shop", "-o", "json")...)
			if code != x.code || out != "" || !strings.Contains(errOut, x.says) {
				t.Errorf("%s: exit %d, want %d; stdout %q; stderr %q", x.name, code, x.code, out, errOut)
			}
			if x.code != 9 && strings.Contains(errOut, "result is not known") {
				t.Errorf("%s: it is known: %q", x.name, errOut)
			}
		}
		c.answer = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
		}
		if _, errOut, code := c.run("bitbucket", "pr", "merge", "7", "--workspace", "acme", "--repo", "shop"); code != 8 || !strings.Contains(errOut, "rate limited") {
			t.Errorf("429: exit %d, %q", code, errOut)
		}
	})
}

// Nothing listens there: the write did not leave the machine.
func TestAWriteThatWasNotSent(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	time.Sleep(10 * time.Millisecond)
	c := &cli{t: t, home: t.TempDir(), bin: buildCLI(t, "-X "+addressVar+"=http://"+addr), env: []string{"BITBUCKET_USERNAME=ana", "BITBUCKET_API_TOKEN=" + fakeToken}}
	if _, errOut, code := c.run("bitbucket", "pr", "merge", "7", "--workspace", "acme", "--repo", "shop"); code != 7 || strings.Contains(errOut, "not known") {
		t.Errorf("exit %d, %q", code, errOut)
	}
}

// A server that repeats the credential in its error does not make the CLI show
// it (run checks the token), and what else it says stays.
func TestBitbucketErrorsHideTheCredential(t *testing.T) {
	c := newCLI(t)
	basic := base64.StdEncoding.EncodeToString([]byte("ana:" + fakeToken))
	for _, status := range []int{400, 401, 403, 500, 503} {
		c.answer = reply(status, `{"error":{"message":"bad header Basic `+basic+` for ana:`+fakeToken+`, call us"}}`)
		_, errOut, code := c.run("bitbucket", "pr", "get", "7", "--workspace", "acme", "--repo", "shop")
		if code == 0 || strings.Contains(errOut, basic) || !strings.Contains(errOut, "***") || !strings.Contains(errOut, "call us") {
			t.Errorf("%d: exit %d, %s", status, code, errOut)
		}
	}
}

// A wait that does not fit in the time of the request names the limit.
func TestBitbucketRateLimitNamesTheWait(t *testing.T) {
	c := newCLI(t)
	c.answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}
	for _, args := range [][]string{{"pr", "get", "7"}, {"pr", "merge", "7", "--message", "m"}} {
		start := time.Now()
		_, errOut, code := c.run(append(append([]string{"bitbucket"}, args...), "--workspace", "acme", "--repo", "shop")...)
		if code != 8 || !strings.Contains(errOut, "rate limited") || !strings.Contains(errOut, "Retry-After: 1h0m0s") || time.Since(start) > 10*time.Second {
			t.Errorf("%v: exit %d after %s, %s", args, code, time.Since(start), errOut)
		}
	}
}

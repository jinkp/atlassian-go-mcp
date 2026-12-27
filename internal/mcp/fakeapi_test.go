package mcpserver_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/confluence"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
	"github.com/jinkp/atlassian-go-mcp/internal/audit"
	mcpserver "github.com/jinkp/atlassian-go-mcp/internal/mcp"
	"github.com/jinkp/atlassian-go-mcp/internal/mcp/features"
)

type args = map[string]any

// fakeAPI is the MCP server with the real services against a fake API. calls has
// the requests of the tool that is being called: "METHOD /path?query body".
type fakeAPI struct {
	t      *testing.T
	calls  []string
	answer map[string]string // of "METHOD /path": the JSON, or "status text"
	log    strings.Builder
	tools  func(name string) (handler func(args) (string, bool))
}

func newFakeAPI(t *testing.T, answer map[string]string) *fakeAPI {
	t.Helper()
	t.Setenv("ENABLE_WRITE", "true")
	t.Setenv("BITBUCKET_WORKSPACE", "acme")
	t.Setenv("BITBUCKET_REPO", "repo")
	f := &fakeAPI{t: t, answer: answer}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.calls = append(f.calls, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		text, ok := f.answer[r.Method+" "+r.URL.RequestURI()]
		if !ok {
			text, ok = f.answer[r.Method+" "+r.URL.Path]
		}
		if !ok {
			t.Errorf("a call that nobody expected: %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusTeapot)
			return
		}
		if len(text) >= 3 && text[0] >= '1' && text[0] <= '9' {
			code := int(text[0]-'0')*100 + int(text[1]-'0')*10 + int(text[2]-'0')
			w.WriteHeader(code)
			text = strings.TrimSpace(text[3:])
		}
		_, _ = io.WriteString(w, strings.ReplaceAll(text, "HOST", "http://"+r.Host))
	}))
	t.Cleanup(srv.Close)
	c, err := client.NewClient(client.Config{BaseURL: srv.URL, Email: "u", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	s := mcpserver.NewAtlassianServer(jira.NewService(c, srv.URL), nil, nil, nil, nil, nil, bitbucket.NewService(c, srv.URL), confluence.NewService(c, srv.URL),
		audit.NewJSONLogger(&f.log), features.Parse("all"))
	f.tools = func(name string) func(args) (string, bool) {
		tool := s.GetTool(name)
		if tool == nil {
			t.Fatalf("there is no tool %s", name)
		}
		return func(a args) (string, bool) {
			f.calls = nil
			f.log.Reset()
			res, err := tool.Handler(context.Background(), makeCallToolRequest(a))
			if err != nil {
				t.Fatal(err)
			}
			return getResultText(t, res), res.IsError
		}
	}
	return f
}

// call runs a tool that must work, and returns its text.
func (f *fakeAPI) call(tool string, a args) string {
	f.t.Helper()
	text, failed := f.tools(tool)(a)
	if failed {
		f.t.Errorf("%s %v: %s", tool, a, text)
	}
	return text
}

// fails runs a tool that must fail with each of the texts.
func (f *fakeAPI) fails(tool string, a args, want ...string) {
	f.t.Helper()
	text, failed := f.tools(tool)(a)
	if !failed {
		f.t.Errorf("%s %v did not fail: %s", tool, a, text)
	}
	f.has(text, want...)
}

func (f *fakeAPI) has(text string, want ...string) {
	f.t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			f.t.Errorf("%s\nlacks %s", text, w)
		}
	}
}

// sent checks the requests of the last call.
func (f *fakeAPI) sent(want ...string) {
	f.t.Helper()
	if got := strings.Join(f.calls, "\n"); got != strings.Join(want, "\n") {
		f.t.Errorf("sent\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// Every write tool is refused before it does anything.
func TestEveryWriteToolNeedsEnableWrite(t *testing.T) {
	f := newFakeAPI(t, nil)
	s := mcpserver.NewAtlassianServer(nil, nil, nil, nil, nil, nil, nil, nil, audit.NewNoopLogger(), features.Parse("all"))
	for _, m := range modules {
		for _, name := range registered(m + "-write") {
			t.Setenv("ENABLE_WRITE", "")
			res, err := s.GetTool(name).Handler(context.Background(), makeCallToolRequest(nil))
			if err != nil || !res.IsError || !strings.Contains(getResultText(t, res), "ENABLE_WRITE") {
				t.Errorf("%s: %+v %v", name, res, err)
			}
		}
	}
	f.sent()
}

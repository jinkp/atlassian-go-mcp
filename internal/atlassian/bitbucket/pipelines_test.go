package bitbucket_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/bitbucket"
	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

var noTime time.Time

const (
	pipelineID = "{11111111-2222-3333-4444-555555555555}"
	stepID     = "{aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee}"
	stepsPath  = "/repositories/acme/repo/pipelines/" + pipelineID + "/steps"
)

func TestListPipelineSteps(t *testing.T) {
	svc := newSvc(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != stepsPath || strings.Contains(r.URL.EscapedPath(), "{") {
			t.Errorf("path %s", r.URL.EscapedPath())
		}
		if r.URL.Query().Get("page") == "2" {
			fmt.Fprint(w, `{"values":[{"uuid":"{b}","state":{"name":"PENDING"}}]}`)
			return
		}
		fmt.Fprintf(w, `{"values":[{"uuid":%q,"name":"Build","started_on":"2026-12-01T10:00:00Z","duration_in_seconds":61,"state":{"name":"COMPLETED","result":{"name":"FAILED"}}}],"next":"http://%s%s?page=2"}`,
			stepID, r.Host, strings.NewReplacer("{", "%7B", "}", "%7D").Replace(stepsPath))
	})
	for _, id := range []string{pipelineID, strings.Trim(pipelineID, "{}")} {
		steps, err := svc.ListPipelineSteps(context.Background(), "acme", "repo", id)
		if err != nil || len(steps) != 2 {
			t.Fatalf("%+v %v", steps, err)
		}
		if s := steps[0]; s.Name != "Build" || s.State.Result == nil || s.State.Result.Name != "FAILED" || s.UUID != stepID {
			t.Errorf("%+v", s)
		}
	}
	for _, id := range []string{"", "42", "../../x", "{11111111-2222-3333-4444-555555555555}/x"} {
		if _, err := svc.ListPipelineSteps(context.Background(), "acme", "repo", id); err == nil || !strings.Contains(err.Error(), "UUID") {
			t.Errorf("%q: %v", id, err)
		}
	}
}

// logServer has the logs in another host, where Bitbucket sends once a step ends.
func logServer(t *testing.T, storage http.HandlerFunc) bitbucket.BitbucketService {
	t.Helper()
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the storage of the logs received the credentials")
		}
		storage(w, r)
	}))
	t.Cleanup(files.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != stepsPath+"/"+stepID+"/log" || r.Header.Get("Authorization") == "" {
			t.Errorf("%s, credentials %t", r.URL.Path, r.Header.Get("Authorization") != "")
		}
		http.Redirect(w, r, files.URL+"/log?sig=abc", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(api.Close)
	c, err := client.NewClient(client.Config{BaseURL: api.URL, Email: "u", APIToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	return bitbucket.NewService(c, api.URL)
}

func TestPipelineStepLog(t *testing.T) {
	const log = "one\ntwo\n\x1b[31mthree\x1b[0m\nfour ñ\n"
	serve := func(w http.ResponseWriter, r *http.Request) { // with ranges
		http.ServeContent(w, r, "log", noTime, strings.NewReader(log))
	}
	whole := func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, log) } // without them
	for _, c := range []struct {
		name  string
		serve http.HandlerFunc
		max   int
		start bool
		want  string
		cut   bool
	}{
		{"whole", serve, 1000, false, "one\ntwo\nthree\nfour ñ\n", false},
		{"end", serve, 12, false, "four ñ\n", true},
		{"end without ranges", whole, 12, false, "four ñ\n", true},
		{"start", serve, 10, true, "one\ntwo\n", true},
		{"start without ranges", whole, 10, true, "one\ntwo\n", true},
		{"one long line", serve, 3, true, "one", true},
		{"part of the last line", serve, 4, false, " ñ\n", true},
		{"exact", serve, len(log), false, "one\ntwo\nthree\nfour ñ\n", false},
	} {
		got, err := logServer(t, c.serve).GetPipelineStepLog(context.Background(), "acme", "repo", pipelineID, stepID, c.max, c.start)
		if err != nil || got.Text != c.want || got.Cut != c.cut || got.TotalBytes != int64(len(log)) {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
}

func TestPipelineStepLogEmptyAndErrors(t *testing.T) {
	empty := logServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}
	})
	if got, err := empty.GetPipelineStepLog(context.Background(), "acme", "repo", pipelineID, stepID, 10, false); err != nil || got.Text != "" || got.Cut {
		t.Errorf("%+v %v", got, err)
	}
	none := logServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	if _, err := none.GetPipelineStepLog(context.Background(), "acme", "repo", pipelineID, stepID, 10, false); !errors.Is(err, bitbucket.ErrNotFound) {
		t.Errorf("%v", err)
	}
	if _, err := none.GetPipelineStepLog(context.Background(), "acme", "repo", pipelineID, "x", 10, false); err == nil || !strings.Contains(err.Error(), "UUID") {
		t.Errorf("%v", err)
	}
}

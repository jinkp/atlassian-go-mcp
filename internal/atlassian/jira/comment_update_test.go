package jira_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
)

const richBody = `{"type":"doc","version":1,"content":[
 {"type":"paragraph","content":[{"type":"text","text":"Hello "},{"type":"mention","attrs":{"id":"1","text":"@Ana"}},{"type":"hardBreak"},{"type":"text","text":"second"}]},
 {"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"one"}]}]},{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"inlineCard","attrs":{"url":"https://x.test/1"}}]}]}]},
 {"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"9"}}]}]}`

func TestUpdateComment(t *testing.T) {
	const restricted = `{"type":"role","value":"Administrators","identifier":"Administrators"}`
	for name, c := range map[string]struct{ extra, wantVisibility string }{
		"plain":      {"", ""},
		"restricted": {`,"visibility":` + restricted, restricted},
		// Jira refuses the visibility in an answer to another comment
		"child": {`,"parentId":77,"visibility":` + restricted, ""},
	} {
		var sent map[string]json.RawMessage
		svc := newJira(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/rest/api/3/issue/A-1/comment/10" {
				t.Errorf("path %s", r.URL.Path)
			}
			body := richBody
			if r.Method == http.MethodPut {
				b, _ := io.ReadAll(r.Body)
				if err := json.Unmarshal(b, &sent); err != nil {
					t.Error(err)
				}
				body = string(sent["body"])
			}
			_, _ = io.WriteString(w, `{"id":"10","author":{"displayName":"Ana"},"created":"2026-12-01T10:00:00.000+0000","body":`+body+c.extra+`}`)
		})
		before, now, err := svc.UpdateComment(context.Background(), "A-1", "10", "new text", true)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := "Hello @Ana\nsecond\n- one\n- https://x.test/1\n[media]"; before.Body != want {
			t.Errorf("%s: before %q", name, before.Body)
		}
		if now.Body != "new text" || now.ID != "10" || string(sent["visibility"]) != c.wantVisibility {
			t.Errorf("%s: %+v, visibility %s", name, now, sent["visibility"])
		}
	}
}

func TestUpdateCommentErrors(t *testing.T) {
	var methods []string
	status := http.StatusNotFound
	svc := newJira(t, func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		if r.Method == http.MethodGet && status != http.StatusNotFound {
			_, _ = io.WriteString(w, `{"id":"10","body":`+richBody+`}`)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"errorMessages":["You cannot edit it."]}`)
	})
	if _, _, err := svc.UpdateComment(context.Background(), "A-1", "10", "x", true); !errors.Is(err, jira.ErrNotFound) || len(methods) != 1 {
		t.Errorf("%v %v", methods, err)
	}
	status = http.StatusBadRequest
	if _, _, err := svc.UpdateComment(context.Background(), "A-1", "10", "x", true); err == nil || !strings.Contains(err.Error(), "You cannot edit it.") {
		t.Errorf("%v", err)
	}
	methods = nil
	for _, c := range [][2]string{{"", "x"}, {"../1", "x"}, {"10", "  "}} {
		if _, _, err := svc.UpdateComment(context.Background(), "A-1", c[0], c[1], true); err == nil {
			t.Errorf("%q: no error", c)
		}
	}
	if len(methods) != 0 {
		t.Errorf("%v", methods)
	}
}

// What plain text cannot keep is not lost in silence.
func TestUpdateCommentRefusesToLoseFormat(t *testing.T) {
	text := `{"type":"text","text":"x"}`
	paragraph := func(content string) string { return `{"type":"paragraph","content":[` + content + `]}` }
	for body, want := range map[string]string{
		paragraph(text+`,{"type":"hardBreak"},`+text) + "," + paragraph(text):                                                    "",
		paragraph(`{"type":"mention","attrs":{"text":"@Ana"}}`):                                                                  "mention",
		`{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"9"}}]}`:                                                 "media",
		`{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableCell","content":[` + paragraph(text) + `]}]}]}`:  "table",
		paragraph(`{"type":"text","text":"here","marks":[{"type":"link","attrs":{"href":"https://x.test"}},{"type":"strong"}]}`): "link, strong",
		`{"type":"bulletList","content":[{"type":"listItem","content":[` + paragraph(text) + `]}]}`:                              "bulletList",
	} {
		puts := 0
		svc := newJira(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				puts++
			}
			_, _ = io.WriteString(w, `{"id":"10","body":{"type":"doc","version":1,"content":[`+body+`]}}`)
		})
		_, _, err := svc.UpdateComment(context.Background(), "A-1", "10", "new", false)
		if want == "" {
			if err != nil || puts != 1 {
				t.Errorf("plain text: %d writes, %v", puts, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "lose_format") || puts != 0 {
			t.Errorf("%s: %d writes, %v", want, puts, err)
		}
		before, _, err := svc.UpdateComment(context.Background(), "A-1", "10", "new", true)
		if err != nil || puts != 1 {
			t.Errorf("%s: %d writes, %v", want, puts, err)
		}
		if want == "link, strong" && before.Body != "here (https://x.test)" {
			t.Errorf("before %q", before.Body)
		}
	}
}

// When Jira may have saved the edit, the old text comes with the error.
func TestUpdateCommentWithAnUnknownResult(t *testing.T) {
	for name, c := range map[string]struct {
		put     http.HandlerFunc
		unknown bool
	}{
		"500":         {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, true},
		"no answer":   {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, true},
		"half answer": {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"id":`) }, true},
		"400":         {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) }, false},
		"403":         {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, false},
	} {
		svc := newJira(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				c.put(w, r)
				return
			}
			_, _ = io.WriteString(w, `{"id":"10","body":`+richBody+`}`)
		})
		before, now, err := svc.UpdateComment(context.Background(), "A-1", "10", "x", true)
		if err == nil || now != nil || strings.Contains(err.Error(), "not known") != c.unknown {
			t.Errorf("%s: %v", name, err)
		}
		if (before != nil) != c.unknown || before != nil && !strings.Contains(before.Body, "second") {
			t.Errorf("%s: before %+v", name, before)
		}
	}
}

func TestPreviousBodyHasWhatTheNodesHold(t *testing.T) {
	svc := newJira(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"id":"10","body":{"type":"doc","version":1,"content":[
 {"type":"expand","attrs":{"title":"Details"},"content":[{"type":"paragraph","content":[{"type":"text","text":"on "},{"type":"date","attrs":{"timestamp":"1766793600000"}}]}]},
 {"type":"rule"},
 {"type":"taskList","content":[{"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"done"}]},{"type":"taskItem","attrs":{"state":"TODO"},"content":[{"type":"text","text":"to do"}]}]},
 {"type":"mediaSingle","content":[{"type":"media","attrs":{"alt":"screen.png"}}]},
 {"type":"paragraph","content":[{"type":"mention","attrs":{"id":"42"}},{"type":"text","text":" "},{"type":"emoji","attrs":{"shortName":":ok:"}},{"type":"status","attrs":{"text":"READY"}},{"type":"inlineCard","attrs":{"data":{}}}]},
 {"type":"newThing","content":[{"type":"paragraph","content":[{"type":"text","text":"inside"}]}]}]}}`)
	})
	before, _, err := svc.UpdateComment(context.Background(), "A-1", "10", "x", true)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Details\non 2025-12-27\n---\n- [x] done\n- [ ] to do\n[media: screen.png]\n@42 :ok:READY[inlineCard]\n[newThing]\ninside"; before.Body != want {
		t.Errorf("got  %q\nwant %q", before.Body, want)
	}
}

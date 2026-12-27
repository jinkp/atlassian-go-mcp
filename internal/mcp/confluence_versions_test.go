package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConfluencePageVersions(t *testing.T) {
	f := newFakeAPI(t, map[string]string{
		"GET /wiki/api/v2/pages/7/versions": `{"results":[{"number":3,"createdAt":"2026-12-01T10:00:00.000Z","message":"fix","minorEdit":true,"authorId":"a1"}],"_links":{"next":"/x?cursor=n2"}}`,
	})
	if got := f.call("get_page_versions", args{"page_id": "7"}); got != `{"results":[{"number":3,"created":"2026-12-01T10:00:00.000Z","author_id":"a1","message":"fix","minor_edit":true}],"next_cursor":"n2"}` {
		t.Error(got)
	}
	f.sent("GET /wiki/api/v2/pages/7/versions?limit=25&sort=-modified-date")
	f.fails("get_page_versions", args{"page_id": "a"}, "page_id")
}

func pageVersion(number, title, body string) string {
	b, _ := json.Marshal(body)
	return `{"id":"7","title":"` + title + `","version":{"number":` + number + `,"createdAt":"2026-12-01T10:00:00.000Z"},"body":{"storage":{"value":` + string(b) + `}}}`
}

func TestConfluenceComparePageVersions(t *testing.T) {
	const path = "GET /wiki/api/v2/pages/7?body-format=storage"
	f := newFakeAPI(t, map[string]string{
		path + "&version=1": pageVersion("1", "Old", "<p>a</p><p>b</p><p>c</p><p>d</p><p>e</p><p>f</p><p>g</p>"),
		path + "&version=2": pageVersion("2", "New", "<p>a</p><p>B</p><p>c</p><p>d</p><p>e</p><p>f</p><p>g</p><p>h</p>"),
		path:                pageVersion("3", "New", "<p>a</p>"),
	})
	var out struct {
		From, To struct {
			Number int
			Title  string
		}
		Changes   string
		Truncated bool
	}
	read := func(a args) {
		t.Helper()
		if err := json.Unmarshal([]byte(f.call("compare_page_versions", a)), &out); err != nil {
			t.Fatal(err)
		}
	}
	read(args{"page_id": "7", "from": 1, "to": 2})
	want := "  <p>a</p>\n- <p>b</p>\n+ <p>B</p>\n  <p>c</p>\n...\n  <p>g</p>\n+ <p>h</p>\n"
	if out.Changes != want || out.From.Title != "Old" || out.To.Title != "New" || out.Truncated {
		t.Errorf("%+v", out)
	}
	read(args{"page_id": "7", "from": 2})
	if out.To.Number != 3 || !strings.HasPrefix(out.Changes, "  <p>a</p>\n- <p>B</p>\n") {
		t.Errorf("%+v", out)
	}
	read(args{"page_id": "7", "from": 1, "to": 1})
	if out.Changes != "" {
		t.Errorf("%+v", out)
	}
	f.answer[path+"&version=2"] = pageVersion("2", "New", strings.Repeat("<p>ñandú</p>", 20000))
	read(args{"page_id": "7", "from": 1, "to": 2})
	if !out.Truncated || len(out.Changes) > 60000 || !strings.HasSuffix(out.Changes, "\n") {
		t.Errorf("%d %v", len(out.Changes), out.Truncated)
	}
	f.fails("compare_page_versions", args{"page_id": "7"}, "from")
}

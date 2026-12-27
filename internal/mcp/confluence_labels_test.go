package mcpserver_test

import "testing"

func TestConfluenceLabels(t *testing.T) {
	const v1 = "/wiki/rest/api/content/7/label"
	f := newFakeAPI(t, map[string]string{
		"GET /wiki/api/v2/pages/7/labels": `{"results":[{"id":"1","name":"api","prefix":"global"}],"_links":{"next":"/x?cursor=n2"}}`,
		"POST " + v1:                      `{"results":[{"name":"api"},{"name":"go"}],"size":2}`,
	})
	if got := f.call("get_page_labels", args{"page_id": "7"}); got != `{"results":[{"name":"api","prefix":"global"}],"next_cursor":"n2"}` {
		t.Error(got)
	}
	f.sent("GET /wiki/api/v2/pages/7/labels?limit=50")
	if got := f.call("add_page_labels", args{"page_id": "7", "labels": "api, go,"}); got != `{"page_id":"7","labels":["api","go"]}` {
		t.Error(got)
	}
	f.sent("POST " + v1 + ` [{"name":"api","prefix":"global"},{"name":"go","prefix":"global"}]`)
	f.has(f.log.String(), "add_page_labels", "api, go")
	for want, a := range map[string]args{
		"page_id":            {"page_id": "x", "labels": "a"},
		"labels is required": {"page_id": "7", "labels": " , "},
		"space":              {"page_id": "7", "labels": "a b"},
	} {
		f.fails("add_page_labels", a, want)
		f.sent()
	}
	f.fails("get_page_labels", nil, "page_id")
}

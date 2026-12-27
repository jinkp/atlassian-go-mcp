package mcpserver_test

import (
	"strings"
	"testing"
)

func moveAPI(t *testing.T) *fakeAPI {
	t.Helper()
	return newFakeAPI(t, map[string]string{
		"GET /wiki/api/v2/pages/7":                    `{"id":"7","title":"P","spaceId":"1","parentId":"3","parentType":"page"}`,
		"GET /wiki/api/v2/pages/9":                    `{"id":"9","title":"T","spaceId":"2","parentId":"8","parentType":"page"}`,
		"GET /wiki/api/v2/pages/10":                   `{"id":"10","title":"Top","spaceId":"2","parentId":null}`,
		"GET /wiki/api/v2/pages/3/direct-children":    `{"results":[{"id":"8","type":"page","childPosition":30},{"id":"6","type":"page","childPosition":-5},{"id":"7","type":"page","childPosition":10}]}`,
		"PUT /wiki/rest/api/content/7/move/append/9":  `{"pageId":"7"}`,
		"PUT /wiki/rest/api/content/7/move/before/9":  `{"pageId":"7"}`,
		"PUT /wiki/rest/api/content/10/move/append/9": `{"pageId":"10"}`,
	})
}

func TestConfluenceMovePage(t *testing.T) {
	f := moveAPI(t)
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9"}),
		`"before":{"space_id":"1","parent_id":"3","parent_type":"page"}`,
		`"put_back":{"page_id":"7","target_id":"6","position":"after","same_order":true}`, `"title":"P"`)
	f.sent("GET /wiki/api/v2/pages/7", "GET /wiki/api/v2/pages/3/direct-children?limit=250", "PUT /wiki/rest/api/content/7/move/append/9")
	f.has(f.log.String(), "move_confluence_page", `"target_id":"9"`)

	const children = "GET /wiki/api/v2/pages/3/direct-children"
	f.answer[children] = `{"results":[{"id":"7","type":"page","childPosition":1},{"id":"8","type":"page","childPosition":2}]}`
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9", "position": "before"}), `"target_id":"8","position":"before","same_order":true`)
	f.answer[children] = `{"results":[{"id":"7","type":"page"}]}`
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9"}), `"target_id":"3","position":"append","same_order":true`)
	f.answer[children] = `{"results":[{"id":"7","type":"page","childPosition":1},{"id":"8","type":"folder","childPosition":2}]}`
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9"}), `"target_id":"3","position":"append","same_order":false`)
	f.answer[children] = `{"results":[{"id":"6","type":"page"},{"id":"7","type":"page"}]}` // it does not say the order
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9"}), `"target_id":"3","position":"append","same_order":false`)

	f.answer["GET /wiki/api/v2/pages/3/direct-children?limit=250"] = `{"results":[{"id":"6","type":"page","childPosition":1}],"_links":{"next":"/x?cursor=n2"}}`
	f.answer["GET /wiki/api/v2/pages/3/direct-children?cursor=n2&limit=250"] = `{"results":[{"id":"7","type":"page","childPosition":2}]}`
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9"}), `"target_id":"6","position":"after","same_order":true`)
}

func TestConfluenceMovePageRefuses(t *testing.T) {
	f := moveAPI(t)
	noPut := func() {
		t.Helper()
		if strings.Contains(strings.Join(f.calls, "\n"), "PUT") {
			t.Errorf("%q", f.calls)
		}
	}
	f.fails("move_confluence_page", args{"page_id": "7", "target_id": "10", "position": "after"}, "top level")
	noPut()
	f.fails("move_confluence_page", args{"page_id": "10", "target_id": "9"}, "lose_place")
	noPut()
	f.has(f.call("move_confluence_page", args{"page_id": "10", "target_id": "9", "lose_place": true}), `"before":{"space_id":"2"}`)
	if text := f.call("move_confluence_page", args{"page_id": "10", "target_id": "9", "lose_place": true}); strings.Contains(text, "put_back") {
		t.Error(text)
	}
	for want, a := range map[string]args{
		"page_id":   {"target_id": "9"},
		"target_id": {"page_id": "7"},
		"position":  {"page_id": "7", "target_id": "9", "position": "up"},
		"itself":    {"page_id": "7", "target_id": "7"},
	} {
		f.fails("move_confluence_page", a, want)
		f.sent()
	}
	f.answer["PUT /wiki/rest/api/content/7/move/append/9"] = "500"
	f.fails("move_confluence_page", args{"page_id": "7", "target_id": "9"}, "not known", `under 3`)
	f.answer["PUT /wiki/rest/api/content/7/move/append/9"] = `400 {"message":"same name"}`
	f.fails("move_confluence_page", args{"page_id": "7", "target_id": "9"}, "same name")
}

func TestConfluenceCopyPage(t *testing.T) {
	const path = "POST /wiki/rest/api/content/7/copy"
	f := newFakeAPI(t, map[string]string{path: `{"id":"20","title":"Copy","space":{"key":"DEV"}}`})
	a := args{"page_id": "7", "parent_id": "9", "title": "Copy"}
	if got := f.call("copy_confluence_page", a); got != `{"page_id":"20","title":"Copy","space_key":"DEV","parent_id":"9","copied_from":"7"}` {
		t.Error(got)
	}
	f.sent(path + ` {"copyAttachments":true,"copyCustomContents":true,"copyLabels":true,"copyPermissions":true,"copyProperties":true,"destination":{"type":"parent_page","value":"9"},"pageTitle":"Copy"}`)
	f.has(f.log.String(), "copy_confluence_page")
	f.answer[path] = "500"
	f.fails("copy_confluence_page", a, "not known")
	for _, name := range []string{"page_id", "parent_id", "title"} {
		b := args{"page_id": "7", "parent_id": "9", "title": "Copy"}
		delete(b, name)
		f.fails("copy_confluence_page", b, name)
		f.sent()
	}
}

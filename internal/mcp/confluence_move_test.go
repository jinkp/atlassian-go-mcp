package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func moveAPI(t *testing.T) *fakeAPI {
	t.Helper()
	return newFakeAPI(t, map[string]string{
		"GET /wiki/api/v2/pages/7":                    `{"id":"7","title":"P","spaceId":"1","parentId":"3","parentType":"page"}`,
		"GET /wiki/api/v2/pages/9":                    `{"id":"9","title":"T","spaceId":"2","parentId":"8","parentType":"page"}`,
		"GET /wiki/api/v2/pages/10":                   `{"id":"10","title":"Top","spaceId":"2","parentId":null}`,
		"GET /wiki/api/v2/pages/7/ancestors":          `{"results":[{"id":"3","type":"page"}]}`,
		"GET /wiki/api/v2/pages/9/ancestors":          `{"results":[{"id":"8","type":"page"}]}`,
		"GET /wiki/api/v2/pages/10/ancestors":         `{"results":[]}`,
		"GET /wiki/api/v2/pages/3/restriction-state":  `{"state":"OPEN"}`,
		"GET /wiki/api/v2/pages/8/restriction-state":  `{"state":"OPEN"}`,
		"GET /wiki/api/v2/pages/9/restriction-state":  `{"state":"OPEN"}`,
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
	f.sent("GET /wiki/api/v2/pages/7", "GET /wiki/api/v2/pages/7/ancestors?limit=250", "GET /wiki/api/v2/pages/9/ancestors?limit=250",
		"GET /wiki/api/v2/pages/3/restriction-state", "GET /wiki/api/v2/pages/3/direct-children?limit=250",
		"GET /wiki/api/v2/pages/8/restriction-state", "GET /wiki/api/v2/pages/9/restriction-state", "PUT /wiki/rest/api/content/7/move/append/9")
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
	f.fails("move_confluence_page", args{"page_id": "7", "target_id": "9"}, "not known", `under 3`, `"put_back":{"page_id":"7","target_id":"6","position":"after","same_order":true}`)
	f.answer["PUT /wiki/rest/api/content/7/move/append/9"] = `400 {"message":"same name"}`
	f.fails("move_confluence_page", args{"page_id": "7", "target_id": "9"}, "same name")
}

// A page that leaves what is above it leaves its restrictions too.
func TestConfluenceMovePageWithWiderAccess(t *testing.T) {
	f := moveAPI(t)
	a := args{"page_id": "7", "target_id": "9"}
	refused := func(want ...string) {
		t.Helper()
		f.fails("move_confluence_page", a, append(want, "wider_access")...)
		if strings.Contains(strings.Join(f.calls, " "), "PUT") {
			t.Errorf("%q", f.calls)
		}
	}
	const state = "GET /wiki/api/v2/pages/3/restriction-state"
	f.answer[state] = "403"
	refused("not known", "page 3")
	f.answer[state] = "500"
	if text, _ := f.tools("move_confluence_page")(a); !strings.Contains(text, "try again") || strings.Contains(text, "wider_access") || strings.Contains(strings.Join(f.calls, " "), "PUT") {
		t.Errorf("%s %q", text, f.calls)
	}
	f.answer[state] = `{"state":"EDIT_RESTRICTED"}`
	refused("edited", "page 3")
	f.answer[state] = `{"state":"VIEW_RESTRICTED"}`
	refused("seen", "page 3")

	// next to the page 3, it is not under it
	f.answer["GET /wiki/api/v2/pages/3"] = `{"id":"3","title":"R","spaceId":"1","parentId":"1","parentType":"page"}`
	f.answer["GET /wiki/api/v2/pages/3/ancestors"] = `{"results":[{"id":"1","type":"page"}]}`
	a = args{"page_id": "7", "target_id": "3", "position": "after"}
	refused("seen", "page 3")

	// in another place of the same parent, the restriction is the same
	f.answer["GET /wiki/api/v2/pages/6"] = `{"id":"6","title":"S","spaceId":"1","parentId":"3","parentType":"page"}`
	f.answer["GET /wiki/api/v2/pages/6/ancestors"] = `{"results":[{"id":"3","type":"page"}]}`
	f.answer["PUT /wiki/rest/api/content/7/move/before/6"] = `{"pageId":"7"}`
	f.answer[state] = `{"state":"VIEW_RESTRICTED"}`
	f.call("move_confluence_page", args{"page_id": "7", "target_id": "6", "position": "before"})

	f.call("move_confluence_page", args{"page_id": "7", "target_id": "9", "wider_access": true})
	f.has(f.log.String(), `"wider_access":true`)
	f.fails("move_confluence_page", args{"page_id": "7", "target_id": "9", "wider_access": "yes"}, "true or false")
	f.sent()
}

// The answer says when going back would open the page to more people.
func TestConfluenceMovePagePutBackNeedsWiderAccess(t *testing.T) {
	f := moveAPI(t)
	a := args{"page_id": "7", "target_id": "9"}
	const state = "GET /wiki/api/v2/pages/9/restriction-state"
	if text := f.call("move_confluence_page", a); strings.Contains(text, "put_back_note") {
		t.Error(text)
	}
	f.answer[state] = "403"
	f.has(f.call("move_confluence_page", a), `"put_back_note":"It is not known whether going back needs wider_access`)
	f.answer[state] = `{"state":"VIEW_RESTRICTED"}`
	text := f.call("move_confluence_page", a)
	f.has(text, `"put_back_note":"Going back needs wider_access`, "page 9")
	f.answer["PUT /wiki/rest/api/content/7/move/append/9"] = "500"
	f.fails("move_confluence_page", a, "Going back needs wider_access")

	// the page is under 9 now
	var out struct {
		PutBack args `json:"put_back"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	f.answer["GET /wiki/api/v2/pages/7"] = `{"id":"7","title":"P","spaceId":"2","parentId":"9","parentType":"page"}`
	f.answer["GET /wiki/api/v2/pages/7/ancestors"] = `{"results":[{"id":"8","type":"page"},{"id":"9","type":"page"}]}`
	f.answer["GET /wiki/api/v2/pages/9/direct-children"] = `{"results":[{"id":"7","type":"page"}]}`
	f.answer["GET /wiki/api/v2/pages/6"] = `{"id":"6","title":"S","spaceId":"1","parentId":"3","parentType":"page"}`
	f.answer["GET /wiki/api/v2/pages/6/ancestors"] = `{"results":[{"id":"3","type":"page"}]}`
	f.answer["PUT /wiki/rest/api/content/7/move/after/6"] = `{"pageId":"7"}`
	f.fails("move_confluence_page", out.PutBack, "page 9", "wider_access")
	out.PutBack["wider_access"] = true
	f.call("move_confluence_page", out.PutBack)
	f.has(strings.Join(f.calls, "\n"), "PUT /wiki/rest/api/content/7/move/after/6")
}

// The parent of a page can be a folder, which has its own address.
func TestConfluenceMovePageOfAFolder(t *testing.T) {
	f := moveAPI(t)
	f.answer["GET /wiki/api/v2/pages/7"] = `{"id":"7","title":"P","spaceId":"1","parentId":"5","parentType":"folder"}`
	f.answer["GET /wiki/api/v2/pages/7/ancestors"] = `{"results":[{"id":"5","type":"folder"}]}`
	f.answer["GET /wiki/api/v2/folders/5/restriction-state"] = `{"state":"OPEN"}`
	f.answer["GET /wiki/api/v2/folders/5/direct-children"] = `{"results":[{"id":"7","type":"page"}]}`
	f.has(f.call("move_confluence_page", args{"page_id": "7", "target_id": "9"}), `"put_back":{"page_id":"7","target_id":"5","position":"append","same_order":true}`)

	f.answer["GET /wiki/api/v2/pages/7"] = `{"id":"7","title":"P","spaceId":"2","parentId":"9","parentType":"page"}`
	f.answer["GET /wiki/api/v2/pages/7/ancestors"] = `{"results":[{"id":"8","type":"page"},{"id":"9","type":"page"}]}`
	f.answer["GET /wiki/api/v2/pages/9/direct-children"] = `{"results":[{"id":"7","type":"page"}]}`
	f.answer["GET /wiki/api/v2/pages/5/ancestors"] = "404"
	f.answer["GET /wiki/api/v2/folders/5/ancestors"] = `{"results":[]}`
	f.answer["PUT /wiki/rest/api/content/7/move/append/5"] = `{"pageId":"7"}`
	f.call("move_confluence_page", args{"page_id": "7", "target_id": "5", "position": "append"})
}

func copyAPI(t *testing.T) *fakeAPI {
	t.Helper()
	return newFakeAPI(t, map[string]string{
		"POST /wiki/rest/api/content/7/copy":           `{"id":"20","title":"Copy","space":{"key":"DEV"}}`,
		"GET /wiki/api/v2/pages/7/ancestors":           `{"results":[{"id":"1","type":"page"},{"id":"2","type":"folder"},{"id":"3","type":"page"}]}`,
		"GET /wiki/api/v2/pages/9/ancestors":           `{"results":[{"id":"1","type":"page"}]}`,
		"GET /wiki/api/v2/folders/2/restriction-state": `{"state":"OPEN"}`,
		"GET /wiki/api/v2/pages/3/restriction-state":   `{"state":"OPEN"}`,
	})
}

const copyCall = "POST /wiki/rest/api/content/7/copy"

func TestConfluenceCopyPage(t *testing.T) {
	f := copyAPI(t)
	a := args{"page_id": "7", "parent_id": "9", "title": "Copy"}
	if got := f.call("copy_confluence_page", a); got != `{"page_id":"20","title":"Copy","space_key":"DEV","parent_id":"9","copied_from":"7"}` {
		t.Error(got)
	}
	// the page 1 is above both: what it restricts is the same
	f.sent("GET /wiki/api/v2/pages/7/ancestors?limit=250", "GET /wiki/api/v2/pages/9/ancestors?limit=250",
		"GET /wiki/api/v2/folders/2/restriction-state", "GET /wiki/api/v2/pages/3/restriction-state",
		copyCall+` {"copyAttachments":true,"copyCustomContents":true,"copyLabels":true,"copyPermissions":true,"copyProperties":true,"destination":{"type":"parent_page","value":"9"},"pageTitle":"Copy"}`)
	f.has(f.log.String(), "copy_confluence_page", `"wider_access":false`)
	f.answer[copyCall] = "500"
	f.fails("copy_confluence_page", a, "not known")
	for _, name := range []string{"page_id", "parent_id", "title"} {
		b := args{"page_id": "7", "parent_id": "9", "title": "Copy"}
		delete(b, name)
		f.fails("copy_confluence_page", b, name)
		f.sent()
	}
}

// The copy does not take the restrictions of the pages above the original.
func TestConfluenceCopyPageWithWiderAccess(t *testing.T) {
	f := copyAPI(t)
	a := args{"page_id": "7", "parent_id": "9", "title": "Copy"}
	refused := func(want ...string) {
		t.Helper()
		f.fails("copy_confluence_page", a, append(want, "wider_access")...)
		if strings.Contains(strings.Join(f.calls, " "), "POST") {
			t.Errorf("%q", f.calls)
		}
	}
	const state = "GET /wiki/api/v2/pages/3/restriction-state"
	f.answer[state] = `{"state":"VIEW_RESTRICTED"}`
	refused("seen", "page 3")
	f.answer[state] = `{"state":"EDIT_RESTRICTED"}`
	refused("edited", "page 3")
	f.answer[state] = "403"
	refused("not known", "page 3")
	f.answer[state] = `{}`
	refused("not known", "page 3")

	// under the page that has the restriction, the copy has it too
	f.answer["GET /wiki/api/v2/pages/3/ancestors"] = `{"results":[{"id":"1","type":"page"},{"id":"2","type":"folder"}]}`
	f.call("copy_confluence_page", args{"page_id": "7", "parent_id": "3", "title": "Copy"})

	f.answer["GET /wiki/api/v2/pages/7/ancestors"] = `{"results":[{"id":"4","type":"embed"}]}` // the API has no state for it
	refused("not known", "embed 4")
	f.answer["GET /wiki/api/v2/pages/7/ancestors"] = "403"
	refused("not known")

	a["wider_access"] = true
	f.call("copy_confluence_page", a)
	if len(f.calls) != 1 {
		t.Errorf("%q", f.calls)
	}
	f.has(f.log.String(), `"wider_access":true`)
	a["wider_access"] = "yes"
	f.fails("copy_confluence_page", a, "true or false")
	f.sent()
}

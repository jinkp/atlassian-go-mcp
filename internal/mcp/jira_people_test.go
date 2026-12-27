package mcpserver_test

import "testing"

func TestJiraCurrentUser(t *testing.T) {
	f := newFakeAPI(t, map[string]string{"GET /rest/api/3/myself": `{"accountId":"a1","displayName":"Ana","emailAddress":"ana@x.test","timeZone":"America/Lima","active":true}`})
	f.has(f.call("get_current_user", nil), `"account_id":"a1"`, `"display_name":"Ana"`, `"email":"ana@x.test"`, `"time_zone":"America/Lima"`, `"active":true`)
}

func TestJiraAssignableUsers(t *testing.T) {
	const path = "GET /rest/api/3/user/assignable/search"
	f := newFakeAPI(t, map[string]string{path: `[{"accountId":"a1","displayName":"Ana","active":true}]`})
	f.has(f.call("search_assignable_users", args{"issue_key": "A-1", "query": "an"}), `"account_id":"a1"`)
	f.sent(path + "?issueKey=A-1&maxResults=50&query=an")
	f.call("search_assignable_users", args{"project_key": "A", "max_results": 5000})
	f.sent(path + "?maxResults=1000&project=A&query=")
	f.fails("search_assignable_users", nil, "issue_key or project_key")
	f.fails("search_assignable_users", args{"issue_key": "A-1", "project_key": "A"}, "issue_key or project_key")
	f.answer[path] = "[]"
	if got := f.call("search_assignable_users", args{"issue_key": "A-1"}); got != "[]" {
		t.Error(got)
	}
}

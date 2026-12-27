package mcpserver_test

import (
	"testing"
)

func TestJiraWatchIssue(t *testing.T) {
	const path = "/rest/api/3/issue/A-1/watchers"
	f := newFakeAPI(t, map[string]string{
		"POST " + path:           "204",
		"DELETE " + path:         "204",
		"GET /rest/api/3/myself": `{"accountId":"a:1"}`,
	})
	f.has(f.call("watch_issue", args{"issue_key": "A-1"}), `"watching":true`)
	f.sent("POST " + path)
	f.has(f.log.String(), "watch_issue", "A-1")
	f.has(f.call("watch_issue", args{"issue_key": "A-1", "stop": true}), `"watching":false`)
	f.sent("GET /rest/api/3/myself", "DELETE "+path+"?accountId=a%3A1")
	f.fails("watch_issue", nil, "issue_key")
	f.sent()
}

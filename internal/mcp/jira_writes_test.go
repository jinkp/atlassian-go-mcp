package mcpserver_test

import (
	"testing"
	"time"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/jira"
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

const convertTypes = `[{"id":"10","name":"Task","subtask":false,"statuses":[{"id":"1","name":"To Do"},{"id":"2","name":"Review"}]},
 {"id":"11","name":"Sub-task","subtask":true,"statuses":[{"id":"1","name":"To Do"}]}]`

func convertAPI(t *testing.T, issue string) *fakeAPI {
	t.Helper()
	old := jira.ConvertPoll
	jira.ConvertPoll = time.Millisecond
	t.Cleanup(func() { jira.ConvertPoll = old })
	return newFakeAPI(t, map[string]string{
		"GET /rest/api/3/issue/A-1":          issue,
		"GET /rest/api/3/project/A/statuses": convertTypes,
		"POST /rest/api/3/bulk/issues/move":  `201 {"taskId":"77"}`,
		"GET /rest/api/3/bulk/queue/77":      `{"taskId":"77","status":"COMPLETE","processedAccessibleIssues":[1]}`,
	})
}

const (
	aTask = `{"key":"A-1","fields":{"project":{"key":"A"},"issuetype":{"id":"10","name":"Task","subtask":false},"status":{"id":"1","name":"To Do"},"parent":{"key":"A-9"},"subtasks":[]}}`
	aSub  = `{"key":"A-1","fields":{"project":{"key":"A"},"issuetype":{"id":"11","name":"Sub-task","subtask":true},"status":{"id":"1","name":"To Do"},"parent":{"key":"A-5"},"subtasks":[]}}`
	aPlan = `"inferClassificationDefaults":true,"inferFieldDefaults":true,"inferStatusDefaults":true,"inferSubtaskTypeDefault":true,"issueIdsOrKeys":["A-1"]}}}`
)

func TestJiraConvertIssue(t *testing.T) {
	f := convertAPI(t, aTask)
	f.has(f.call("convert_issue", args{"issue_key": "A-1", "issue_type": "sub-task", "parent_key": "A-2"}),
		`"before":{"issue_type":"Task","status":"To Do","parent":"A-9"}`, `"issue_type":"Sub-task"`, `"parent":"A-2"`)
	if n := len(f.calls); n != 4 || f.calls[2] != `POST /rest/api/3/bulk/issues/move {"sendBulkNotification":true,"targetToSourcesMapping":{"A,11,A-2":{`+aPlan {
		t.Errorf("%d: %q", n, f.calls)
	}
	f.has(f.log.String(), "convert_issue")

	f = convertAPI(t, aSub)
	f.has(f.call("convert_issue", args{"issue_key": "A-1", "issue_type": "Task"}), `"before":{"issue_type":"Sub-task","status":"To Do","parent":"A-5"}`)
	f.has(f.calls[2], `{"A,10":{`)
}

func TestJiraConvertIssueRefuses(t *testing.T) {
	f := convertAPI(t, aTask)
	for want, a := range map[string]args{
		"parent_key":       {"issue_key": "A-1", "issue_type": "Sub-task"},
		"Task, Sub-task":   {"issue_key": "A-1", "issue_type": "Story"},
		"is not a subtask": {"issue_key": "A-1", "issue_type": "Task"},
	} {
		f.fails("convert_issue", a, want)
		if len(f.calls) > 2 {
			t.Errorf("%s: %q", want, f.calls)
		}
	}
	f = convertAPI(t, aSub)
	f.fails("convert_issue", args{"issue_key": "A-1", "issue_type": "Task", "parent_key": "A-2"}, "only a subtask")
	f.fails("convert_issue", args{"issue_key": "A-1", "issue_type": "Sub-task", "parent_key": "A-2"}, "already a subtask")
	if len(f.calls) != 2 {
		t.Errorf("%q", f.calls)
	}
	f = convertAPI(t, `{"key":"A-1","fields":{"project":{"key":"A"},"issuetype":{"id":"10"},"status":{"id":"1"},"subtasks":[{"key":"A-3"}]}}`)
	f.fails("convert_issue", args{"issue_key": "A-1", "issue_type": "Sub-task", "parent_key": "A-2"}, "A-3")
}

// A status that the new type does not have would be lost in silence.
func TestJiraConvertIssueKeepsTheStatus(t *testing.T) {
	f := convertAPI(t, `{"key":"A-1","fields":{"project":{"key":"A"},"issuetype":{"id":"10","name":"Task"},"status":{"id":"2","name":"Review"},"subtasks":[]}}`)
	a := args{"issue_key": "A-1", "issue_type": "Sub-task", "parent_key": "A-2"}
	f.fails("convert_issue", a, "Review", "lose_status")
	if len(f.calls) != 2 {
		t.Errorf("%q", f.calls)
	}
	a["lose_status"] = true
	f.has(f.call("convert_issue", a), `"status":"Review"`, `"status_changed":true`)
}

func TestJiraConvertIssueResults(t *testing.T) {
	a := args{"issue_key": "A-1", "issue_type": "Sub-task", "parent_key": "A-2"}
	f := convertAPI(t, aTask)
	f.answer["GET /rest/api/3/bulk/queue/77"] = `{"status":"COMPLETE","failedAccessibleIssues":{"1":["Parent is not valid"]}}`
	f.fails("convert_issue", a, "Parent is not valid")
	f.answer["GET /rest/api/3/bulk/queue/77"] = `{"status":"DEAD"}`
	f.fails("convert_issue", a, "DEAD", "not known", "A-9", "task 77")
	f.answer["GET /rest/api/3/bulk/queue/77"] = `{"status":"COMPLETE","invalidOrInaccessibleIssueCount":1}`
	f.fails("convert_issue", a, "was not converted", "not valid")
	f.answer["GET /rest/api/3/bulk/queue/77"] = `{"status":"RUNNING"}`
	f.fails("convert_issue", a, "not known", "A-9", "task 77")
	looks := len(f.calls)
	f.answer["GET /rest/api/3/bulk/queue/77"] = "500" // the ones that fail are looks too
	f.fails("convert_issue", a, "not known", "A-9", "task 77", "500")
	if len(f.calls) != looks {
		t.Errorf("%d calls, and %d when it is running", len(f.calls), looks)
	}
	f.answer["POST /rest/api/3/bulk/issues/move"] = "500"
	f.fails("convert_issue", a, "not known", "A-9")
	f.answer["POST /rest/api/3/bulk/issues/move"] = `400 {"errorMessages":["no permission"]}`
	f.fails("convert_issue", a, "no permission")
}

// An answer that will not change ends the wait at once.
func TestJiraConvertIssueStopsLooking(t *testing.T) {
	for _, status := range []string{"401", "403", "404"} {
		f := convertAPI(t, aTask)
		f.answer["GET /rest/api/3/bulk/queue/77"] = status
		f.fails("convert_issue", args{"issue_key": "A-1", "issue_type": "Sub-task", "parent_key": "A-2"}, "not known", "task 77")
		if len(f.calls) != 4 {
			t.Errorf("%s: %d calls", status, len(f.calls))
		}
	}
}

// One look that fails does not end the wait.
func TestJiraConvertIssueKeepsLooking(t *testing.T) {
	f := convertAPI(t, aTask)
	f.answer["GET /rest/api/3/bulk/queue/77"] = "500"
	f.after = func(call int) {
		if call == 5 {
			f.answer["GET /rest/api/3/bulk/queue/77"] = `{"status":"COMPLETE","processedAccessibleIssues":[1]}`
		}
	}
	f.has(f.call("convert_issue", args{"issue_key": "A-1", "issue_type": "Sub-task", "parent_key": "A-2"}), `"parent":"A-2"`)
}

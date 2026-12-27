package mcpserver_test

import "testing"

func TestJiraIssueWorklogs(t *testing.T) {
	const path = "GET /rest/api/3/issue/A-1/worklog"
	one := `{"id":"1","author":{"displayName":"Ana"},"timeSpentSeconds":3600,"timeSpent":"1h","started":"2026-12-01T10:00:00.000-0300","comment":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"did it"}]}]}}`
	f := newFakeAPI(t, map[string]string{
		path + "?maxResults=50&startAt=0": `{"startAt":0,"total":1,"worklogs":[` + one + `]}`,
		path + "?maxResults=2&startAt=0":  `{"startAt":0,"total":5,"worklogs":[{"id":"old"},{"id":"old"}]}`,
		path + "?maxResults=2&startAt=3":  `{"startAt":3,"total":5,"worklogs":[` + one + `,` + one + `]}`,
	})
	f.has(f.call("get_issue_worklogs", args{"issue_key": "A-1"}), `"author":"Ana"`, `"time_spent":"1h"`, `"started":"2026-12-01T13:00:00Z"`, `"comment":"did it"`, `"total":1`, `"more_results":false`, `"seconds":3600`)
	text := f.call("get_issue_worklogs", args{"issue_key": "A-1", "max_results": 2}) // the last ones
	f.has(text, `"total":5`, `"more_results":true`, `"seconds":7200`)
	f.fails("get_issue_worklogs", nil, "issue_key")
}

func TestJiraProjectComponents(t *testing.T) {
	const path = "GET /rest/api/3/project/A/components"
	f := newFakeAPI(t, map[string]string{path: `[{"id":"1","name":"API","description":"the API","lead":{"displayName":"Ana"}}]`})
	if got := f.call("get_project_components", args{"project_key": "A"}); got != `[{"id":"1","name":"API","description":"the API","lead":"Ana"}]` {
		t.Error(got)
	}
	f.answer[path] = "[]"
	if got := f.call("get_project_components", args{"project_key": "A"}); got != "[]" {
		t.Error(got)
	}
	f.fails("get_project_components", nil, "project_key")
}

func TestJiraStatuses(t *testing.T) {
	const status = `{"id":"3","name":"Done","statusCategory":{"key":"done","name":"Done"}}`
	f := newFakeAPI(t, map[string]string{
		"GET /rest/api/3/status":             "[" + status + "]",
		"GET /rest/api/3/project/A/statuses": `[{"id":"10","name":"Bug","subtask":false,"statuses":[` + status + `]}]`,
	})
	if got := f.call("get_jira_statuses", nil); got != `[{"id":"3","name":"Done","category":"Done"}]` {
		t.Error(got)
	}
	if got := f.call("get_jira_statuses", args{"project_key": "A"}); got != `[{"issue_type":"Bug","issue_type_id":"10","subtask":false,"statuses":[{"id":"3","name":"Done","category":"Done"}]}]` {
		t.Error(got)
	}
}

func TestJiraFilters(t *testing.T) {
	const path = "GET /rest/api/3/filter/search"
	const one = `{"id":"7","name":"My bugs","jql":"type = Bug","owner":{"displayName":"Ana"},"favourite":true}`
	f := newFakeAPI(t, map[string]string{
		path:                        `{"isLast":false,"total":9,"values":[` + one + `]}`,
		"GET /rest/api/3/filter/my": `[` + one + `,{"id":"8","name":"Others"}]`,
	})
	f.has(f.call("search_filters", args{"name": "bug"}), `{"id":"7","name":"My bugs","jql":"type = Bug","owner":"Ana","favourite":true}`, `"more_results":true`)
	f.sent(path + "?expand=description%2Cfavourite%2Cjql%2Cowner&filterName=bug&isSubstringMatch=true&maxResults=50")
	f.has(f.call("search_filters", args{"mine": true, "name": "BUG"}), `"filters":[{"id":"7"`, `"more_results":false`)
	f.sent("GET /rest/api/3/filter/my?expand=description%2Cfavourite%2Cjql%2Cowner&includeFavourites=true")
	f.has(f.call("search_filters", args{"mine": true, "max_results": 1}), `"more_results":true`)
}

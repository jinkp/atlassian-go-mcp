package agile_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// sprintPages serves the pages of a sprint in order: each one is the body of a
// 200, or a number that is the status of a failure.
func sprintPages(t *testing.T, pages ...string) (http.HandlerFunc, *[]string) {
	t.Helper()
	var asked []string
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/rest/software/1.0/sprint/100/issue" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Has("startAt") {
			t.Error("startAt does not exist in this endpoint")
		}
		asked = append(asked, q.Get("nextPageToken")+"/"+q.Get("maxResults"))
		if len(asked) > len(pages) {
			t.Errorf("too many requests: %v", asked)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		body := pages[len(asked)-1]
		var status int
		if n, _ := fmt.Sscanf(body, "%d", &status); n == 1 {
			w.WriteHeader(status)
			return
		}
		fmt.Fprint(w, body)
	}, &asked
}

// sprintPage is a page with n issues from number first.
func sprintPage(first, n int, rest string) string {
	var issues []string
	for i := range n {
		issues = append(issues, fmt.Sprintf(`{"key":"P-%d","fields":{"summary":"s","status":{"name":"To Do"}}}`, first+i))
	}
	return `{"issues":[` + strings.Join(issues, ",") + `]` + rest + `}`
}

func TestGetSprintIssues_Pages(t *testing.T) {
	for _, c := range []struct {
		name   string
		limit  int
		pages  []string
		issues int
		asked  string
		want   string // of the JSON of the result
		err    string
	}{
		{"one page", 50, []string{sprintPage(1, 2, `,"isLast":true`)}, 2, "/50", `"total":2,"start_at":0,"max_results":50,"more_results":false`, ""},
		{"empty", 50, []string{sprintPage(1, 0, `,"isLast":true,"nextPageToken":null`)}, 0, "/50", `"issues":[],"total":0,"start_at":0,"max_results":50,"more_results":false`, ""},
		{"two pages", 50, []string{sprintPage(1, 30, `,"isLast":false,"nextPageToken":"a"`), sprintPage(31, 5, `,"isLast":true`)}, 35, "/50 a/20", `"total":35,"start_at":0,"max_results":50,"more_results":false`, ""},
		{"the limit is reached", 3, []string{sprintPage(1, 3, `,"isLast":false,"nextPageToken":"a"`)}, 3, "/3", `"total":null,"start_at":0,"max_results":3,"more_results":true`, ""},
		{"a page larger than asked", 3, []string{sprintPage(1, 4, `,"isLast":true`)}, 3, "/3", `"total":null,"start_at":0,"max_results":3,"more_results":true`, ""},
		{"an empty page in the middle", 50, []string{sprintPage(1, 1, `,"nextPageToken":"a"`), sprintPage(2, 0, `,"nextPageToken":"b"`), sprintPage(2, 1, ``)}, 2, "/50 a/49 b/49", `"total":2,`, ""},
		{"more than a page can have", 150, []string{sprintPage(1, 100, `,"nextPageToken":"a"`), sprintPage(101, 50, ``)}, 150, "/100 a/50", `"total":150,`, ""},
		{"a token that repeats", 50, []string{sprintPage(1, 1, `,"nextPageToken":"a"`), sprintPage(2, 1, `,"nextPageToken":"a"`)}, 0, "/50 a/49", "", "repeated"},
		{"a failure in the middle", 50, []string{sprintPage(1, 1, `,"nextPageToken":"a"`), "500"}, 0, "/50 a/49", "", "page 2"},
		{"not the last and no token", 50, []string{sprintPage(1, 1, `,"isLast":false`)}, 0, "/50", "", "no token"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, asked := sprintPages(t, c.pages...)
			srv, svc := newTestServer(h)
			defer srv.Close()
			result, err := svc.GetSprintIssues(context.Background(), 100, c.limit)
			if got := strings.Join(*asked, " "); got != c.asked {
				t.Errorf("requests (token/maxResults) = %q, want %q", got, c.asked)
			}
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) || result != nil {
					t.Errorf("result %v, error %v, want an error with %q", result, err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(result)
			if len(result.Issues) != c.issues || !strings.Contains(string(b), c.want) {
				t.Errorf("%d issues, want %d, in %.400s; want %s", len(result.Issues), c.issues, b, c.want)
			}
		})
	}
}

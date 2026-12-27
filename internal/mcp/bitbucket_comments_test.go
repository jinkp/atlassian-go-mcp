package mcpserver_test

import (
	"strings"
	"testing"
)

const prComments = "/repositories/acme/repo/pullrequests/7/comments"

func TestBitbucketResolvePRComment(t *testing.T) {
	f := newFakeAPI(t, map[string]string{
		"POST " + prComments + "/9/resolve":    `{"type":"comment_resolution"}`,
		"DELETE " + prComments + "/9/resolve":  "204",
		"POST " + prComments + "/10/resolve":   `409 {"error":{"message":"already"}}`,
		"POST " + prComments + "/11/resolve":   `403 {"error":{"message":"not a top-level comment"}}`,
		"DELETE " + prComments + "/12/resolve": "404",
	})
	f.has(f.call("bb_resolve_pr_comment", args{"pr_id": 7, "comment_id": 9}), `"resolved":true`)
	f.sent("POST " + prComments + "/9/resolve")
	f.has(f.log.String(), "bb_resolve_pr_comment")
	f.has(f.call("bb_resolve_pr_comment", args{"pr_id": 7, "comment_id": 9, "reopen": true}), `"resolved":false`)
	f.sent("DELETE " + prComments + "/9/resolve")
	f.has(f.call("bb_resolve_pr_comment", args{"pr_id": 7, "comment_id": 10}), `"resolved":true`) // it was already
	f.fails("bb_resolve_pr_comment", args{"pr_id": 7, "comment_id": 11}, "top-level")
	f.fails("bb_resolve_pr_comment", args{"pr_id": 7, "comment_id": 12, "reopen": true}, "not resolved")
	for _, a := range []args{{"pr_id": 7}, {"comment_id": 9}, {"pr_id": 7, "comment_id": -1}} {
		f.fails("bb_resolve_pr_comment", a, "must be")
		f.sent()
	}
}

// The list says which comments are resolved, and where each one is.
func TestBitbucketPRCommentsSayWhatIsResolved(t *testing.T) {
	f := newFakeAPI(t, map[string]string{"GET " + prComments: `{"values":[
 {"id":9,"resolution":{"user":{"display_name":"Ana"},"created_on":"2026-12-01"},"inline":{"path":"a.go","to":4}},{"id":10,"parent":{"id":9}}]}`})
	f.has(f.call("bb_pr_comments", args{"pr_id": 7}), `"resolution":{"user":{"display_name":"Ana"}`, `"inline":{"path":"a.go","to":4}`, `"parent":{"id":9}`)
}

func TestBitbucketUpdatePRComment(t *testing.T) {
	path := prComments + "/9"
	f := newFakeAPI(t, map[string]string{
		"GET " + path: `{"id":9,"content":{"raw":"old **text**"}}`,
		"PUT " + path: `{"id":9,"content":{"raw":"new"}}`,
	})
	f.has(f.call("bb_update_pr_comment", args{"pr_id": 7, "comment_id": 9, "message": "new"}), `"previous_message":"old **text**"`, `"message":"new"`)
	f.sent("GET "+path, "PUT "+path+` {"content":{"raw":"new"}}`)
	if strings.Contains(f.log.String(), "old") {
		t.Errorf("log %s", f.log.String())
	}
	f.answer["PUT "+path] = "500"
	f.fails("bb_update_pr_comment", args{"pr_id": 7, "comment_id": 9, "message": "new"}, "not known", "old **text**")
	f.answer["PUT "+path] = `403 {"error":{"message":"not yours"}}`
	f.fails("bb_update_pr_comment", args{"pr_id": 7, "comment_id": 9, "message": "new"}, "not yours")
	f.answer["GET "+path] = `{"id":9,"deleted":true}`
	f.fails("bb_update_pr_comment", args{"pr_id": 7, "comment_id": 9, "message": "new"}, "deleted")
	f.sent("GET " + path)
	f.fails("bb_update_pr_comment", args{"pr_id": 7, "comment_id": 9, "message": " "}, "empty")
	f.sent()
}

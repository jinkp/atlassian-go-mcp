package mcpserver_test

import "testing"

func TestBitbucketListCommits(t *testing.T) {
	const path = "GET /repositories/acme/repo/commits"
	f := newFakeAPI(t, map[string]string{
		path: `{"values":[{"hash":"abcdef1","message":"one"},{"hash":"abcdef2"}],"next":"HOST/repositories/acme/repo/commits?page=2"}`,
	})
	f.has(f.call("bb_list_commits", nil), `"message":"one"`, `"hash":"abcdef2"`, `"more_results":true`)
	if len(f.calls) != 15 { // 30 commits by default
		t.Errorf("%d calls", len(f.calls))
	}
	f.has(f.call("bb_list_commits", args{"revision": "feature/x y", "exclude": "main", "path": "src/", "max_results": 1}), `"more_results":true`)
	f.sent(path + "?exclude=main&include=feature%2Fx+y&path=src%2F")
}

func TestBitbucketGetCommit(t *testing.T) {
	f := newFakeAPI(t, map[string]string{
		"GET /repositories/acme/repo/commit/abcdef1":   `{"hash":"abcdef1","message":"one","parents":[{"hash":"0000001"}],"author":{"raw":"Ana"}}`,
		"GET /repositories/acme/repo/diffstat/abcdef1": `{"values":[{"status":"modified","lines_added":3,"new":{"path":"a.go"}}]}`,
	})
	f.has(f.call("bb_get_commit", args{"commit": "abcdef1"}), `"parents":[{"hash":"0000001"}]`, `"lines_added":3`, `"path":"a.go"`, `"more_files":false`)
	for _, c := range []string{"", "main", "../x", "abc"} {
		f.fails("bb_get_commit", args{"commit": c}, "hash")
		f.sent()
	}
}

func TestBitbucketCreateBranch(t *testing.T) {
	const path = "POST /repositories/acme/repo/refs/branches"
	f := newFakeAPI(t, map[string]string{path: `201 {"name":"feature/x","target":{"hash":"abcdef1"}}`})
	f.has(f.call("bb_create_branch", args{"name": "feature/x", "from": "main"}), `"name":"feature/x"`, `"hash":"abcdef1"`)
	f.sent(path + ` {"name":"feature/x","target":{"hash":"main"}}`)
	f.has(f.log.String(), "bb_create_branch", "feature/x")
	f.answer[path] = `400 {"error":{"message":"Branch already exists"}}`
	f.fails("bb_create_branch", args{"name": "feature/x", "from": "main"}, "already exists")
	for _, a := range []args{{"name": "x"}, {"from": "main"}, {"name": "refs/heads/x", "from": "main"}, {"name": " ", "from": "main"}} {
		f.fails("bb_create_branch", a)
		f.sent()
	}
}

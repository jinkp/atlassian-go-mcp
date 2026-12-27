package mcpserver_test

import "testing"

// A value that is not understood is refused: read as false, it would do the
// opposite of what was asked, such as resolving in place of opening again.
func TestToolsRefuseAWrongFlag(t *testing.T) {
	dir, _ := project(t)
	t.Chdir(dir)
	f := newFakeAPI(t, nil)
	for tool, a := range map[string]args{
		"bb_resolve_pr_comment":      {"pr_id": 1, "comment_id": 2, "reopen": "yes"},
		"resolve_confluence_comment": {"comment_id": "5", "reopen": "yes"},
		"update_confluence_comment":  {"comment_id": "5", "body": "x", "lose_format": "yes"},
		"move_confluence_page":       {"page_id": "7", "target_id": "9", "lose_place": "yes"},
		"add_page_attachment":        {"page_id": "7", "path": dir + "/f/a.txt", "new_version": "yes"},
		"watch_issue":                {"issue_key": "A-1", "stop": "yes"},
		"convert_issue":              {"issue_key": "A-1", "issue_type": "Task", "lose_status": "yes"},
		"search_filters":             {"mine": "yes"},
	} {
		f.fails(tool, a, "must be true or false")
		f.sent()
	}
	for _, to := range []any{-1, 0, "last", 9.7, "9.7"} {
		f.fails("compare_page_versions", args{"page_id": "7", "from": 1, "to": to}, "to must be a positive integer")
		f.sent()
	}
}

// An ID that is cut to a whole number would be the one of something else.
func TestToolsRefuseAnIDThatIsNotWhole(t *testing.T) {
	f := newFakeAPI(t, nil)
	f.fails("bb_update_pr_comment", args{"pr_id": 9.7, "comment_id": 1, "message": "x"}, "pr_id must be a positive integer")
	f.sent()
	f.fails("bb_resolve_pr_comment", args{"pr_id": 9.0, "comment_id": 1.5}, "comment_id must be a positive integer")
	f.sent()
}

// After a write whose answer was lost, the tool says that it may have been done.
func TestToolsSayWhenAResultIsNotKnown(t *testing.T) {
	dir, _ := project(t)
	t.Chdir(dir)
	f := newFakeAPI(t, map[string]string{
		"POST /repositories/acme/repo/refs/branches":     "500",
		"POST /wiki/rest/api/content/7/child/attachment": "500",
		"GET " + inline: comment("open", "x"),
		"PUT " + inline: "500",
	})
	for tool, a := range map[string]args{
		"bb_create_branch":           {"name": "b", "from": "main"},
		"add_page_attachment":        {"page_id": "7", "path": dir + "/f/a.txt"},
		"resolve_confluence_comment": {"comment_id": "5"},
	} {
		f.fails(tool, a, "not known")
	}
}

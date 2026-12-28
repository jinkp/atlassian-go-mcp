package mcpserver_test

import "testing"

const footer, inline = "/wiki/api/v2/footer-comments/5", "/wiki/api/v2/inline-comments/5"

func comment(status, body string) string {
	return `{"id":"5","version":{"number":2},"resolutionStatus":"` + status + `","body":{"storage":{"value":"` + body + `"}}}`
}

func TestConfluenceResolveComment(t *testing.T) {
	f := newFakeAPI(t, map[string]string{
		"GET " + inline: comment("open", "<p>x</p>"),
		"PUT " + inline: comment("resolved", "<p>x</p>"),
		"GET " + footer: "404",
	})
	f.has(f.call("resolve_confluence_comment", args{"comment_id": "5"}), `"status":"resolved"`, `"changed":true`)
	f.sent("GET "+inline+"?body-format=storage",
		"PUT "+inline+` {"body":{"representation":"storage","value":"\u003cp\u003ex\u003c/p\u003e"},"resolved":true,"version":{"number":3}}`)
	f.has(f.log.String(), "resolve_confluence_comment")
	f.has(f.call("resolve_confluence_comment", args{"comment_id": "5", "reopen": true}), `"status":"open"`, `"changed":false`)
	if len(f.calls) != 1 {
		t.Errorf("%q", f.calls)
	}
	f.answer["GET "+inline] = comment("resolved", "x")
	f.answer["PUT "+inline] = comment("reopened", "x")
	f.has(f.call("resolve_confluence_comment", args{"comment_id": "5", "reopen": true}), `"status":"reopened"`, `"changed":true`)
	f.sent("GET "+inline+"?body-format=storage", "PUT "+inline+` {"body":{"representation":"storage","value":"x"},"resolved":false,"version":{"number":3}}`)
	f.answer["GET "+inline] = comment("dangling", "<p>x</p>")
	f.fails("resolve_confluence_comment", args{"comment_id": "5"}, "text that it was on")
	f.answer["GET "+inline] = "404"
	f.fails("resolve_confluence_comment", args{"comment_id": "5"}, "not found")
	f.answer["GET "+footer] = comment("", "x")
	f.fails("resolve_confluence_comment", args{"comment_id": "5"}, "only inline comments")
	f.fails("resolve_confluence_comment", args{"comment_id": "../5"}, "comment_id")
	f.sent()
}

func TestConfluenceUpdateComment(t *testing.T) {
	f := newFakeAPI(t, map[string]string{
		"GET " + footer: comment("", "<p>old</p>"),
		"PUT " + footer: comment("", "<p>new</p>"),
		"GET " + inline: comment("resolved", "<p>old</p>"),
		"PUT " + inline: comment("resolved", "<p>new</p>"),
	})
	a := args{"comment_id": "5", "body": "<p>new</p>"}
	f.has(f.call("update_confluence_comment", a), `"kind":"footer"`, `"previous_body":"\u003cp\u003eold`, `"body":"\u003cp\u003enew`)
	f.sent("GET "+footer+"?body-format=storage", "PUT "+footer+` {"body":{"representation":"storage","value":"\u003cp\u003enew\u003c/p\u003e"},"version":{"number":3}}`)
	f.has(f.log.String(), "update_confluence_comment")

	f.answer["PUT "+footer] = "500"
	f.fails("update_confluence_comment", a, "may have been changed", "<p>old</p>")
	f.answer["PUT "+footer] = "409"
	f.fails("update_confluence_comment", a, "conflict")

	f.answer["GET "+footer] = "404"
	f.has(f.call("update_confluence_comment", a), `"kind":"inline"`)
	f.has(f.calls[2], `"resolved":true`) // it stays as it was
	f.fails("update_confluence_comment", args{"comment_id": "5"}, "body is required")
	f.sent()
}

func TestConfluenceUpdateCommentKeepsTheFormat(t *testing.T) {
	const user = `<ri:user ri:account-id='a1'/>`
	f := newFakeAPI(t, map[string]string{
		"GET " + footer: comment("", "<p><strong>b</strong> <ac:link>"+user+"</ac:link> <a href='h'>l</a></p>"),
		"PUT " + footer: comment("", "x"),
	})
	f.fails("update_confluence_comment", args{"comment_id": "5", "body": "<p>b</p>"}, "a, ac:link, ri:user, strong", "lose_format")
	if len(f.calls) != 1 {
		t.Errorf("%q", f.calls)
	}
	f.fails("update_confluence_comment", args{"comment_id": "5", "body": "<strong>b</strong><ac:link><ri:user ri:account-id='a2'/></ac:link><a href='h'>l</a>"}, "ri:user")
	f.call("update_confluence_comment", args{"comment_id": "5", "body": "<strong>c</strong><ac:link>" + user + "</ac:link><a href='h'>m</a>"})
	f.call("update_confluence_comment", args{"comment_id": "5", "body": "b", "lose_format": true})

	// one that only gets another attribute is not lost
	f.answer["GET "+footer] = comment("", "<p><strong>b</strong> <a href='h'>l</a> <a href='h' title='t'>m</a></p>")
	f.call("update_confluence_comment", args{"comment_id": "5", "body": "<strong class='x'>b</strong><a href='h' title='t'>m</a><a title='u' href='h'>l</a>"})
	f.fails("update_confluence_comment", args{"comment_id": "5", "body": "<strong>b</strong><a href='h'>m</a><a href='h'>l</a>"}, ": a. ")

	// what an attribute gives is format too, but not the IDs of the editor
	f.answer["GET "+footer] = comment("", "<p local-id='1'><span style='color: red;'>r</span></p><p style='text-align: center;'>c</p>")
	f.fails("update_confluence_comment", args{"comment_id": "5", "body": "<p>r</p><p>c</p>"}, "p, span")
	f.call("update_confluence_comment", args{"comment_id": "5", "body": "<p><span style='color: red;'>R</span></p><p style='text-align: center;'>c</p>"})
}

// The parameters of a macro say what it does, such as the language of a code.
func TestConfluenceUpdateCommentKeepsTheParameters(t *testing.T) {
	macro := func(language string) string {
		return "<ac:structured-macro ac:name='code'><ac:parameter ac:name='language'>" + language + "</ac:parameter></ac:structured-macro>"
	}
	f := newFakeAPI(t, map[string]string{"GET " + footer: comment("", macro("go")), "PUT " + footer: comment("", "x")})
	f.fails("update_confluence_comment", args{"comment_id": "5", "body": macro("java")}, "ac:parameter", "lose_format")
	f.call("update_confluence_comment", args{"comment_id": "5", "body": "<p>new</p>" + macro("go")})
}

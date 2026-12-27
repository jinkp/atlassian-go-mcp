package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var numericID = regexp.MustCompile(`^[0-9]+$`)

type editableComment struct {
	commentItemJSON
	Visibility json.RawMessage `json:"visibility"`
	ParentID   json.RawMessage `json:"parentId"`
}

func (c editableComment) toComment() *Comment {
	out := c.ToComment()
	out.Body = adfLines(c.Body)
	return &out
}

// UpdateComment replaces the whole text of a comment, and returns the comment as
// it was before and as it is now. It keeps who can see it. When the comment has
// something that plain text cannot keep, it changes nothing unless loseFormat.
func (s *JiraService) UpdateComment(ctx context.Context, key, id, body string, loseFormat bool) (before, now *Comment, err error) {
	if !numericID.MatchString(id) {
		return nil, nil, errors.New("jira: the ID of a comment is a number")
	}
	if strings.TrimSpace(body) == "" {
		return nil, nil, errors.New("jira: the text of a comment cannot be empty")
	}
	path := "/rest/api/3/issue/" + url.PathEscape(key) + "/comment/" + id
	var old, updated editableComment
	if err := s.call(ctx, http.MethodGet, path, nil, &old); err != nil {
		return nil, nil, err
	}
	if lost := lostFormat(old.Body); len(lost) > 0 && !loseFormat {
		return nil, nil, fmt.Errorf("jira: the comment was not changed: plain text would lose what it has (%s). To lose it, the user must agree, and then use lose_format: true", strings.Join(lost, ", "))
	}
	in := map[string]any{"body": plainTextToADF(body)}
	if isSet(old.Visibility) && !isSet(old.ParentID) { // Jira refuses it in a child comment
		in["visibility"] = old.Visibility
	}
	if err := s.call(ctx, http.MethodPut, path, in, &updated); err != nil {
		return nil, nil, err
	}
	return old.toComment(), updated.toComment(), nil
}

func isSet(v json.RawMessage) bool { return len(v) > 0 && string(v) != "null" }

// lostFormat are the kinds of what an ADF document has besides plain text.
func lostFormat(doc map[string]any) []string {
	kinds := map[string]bool{}
	var walk func(node map[string]any)
	walk = func(node map[string]any) {
		switch kind, _ := node["type"].(string); kind {
		case "doc", "paragraph", "text", "hardBreak":
		default:
			kinds[kind] = true
		}
		for _, list := range []string{"marks", "content"} {
			children, _ := node[list].([]any)
			for _, child := range children {
				if m, ok := child.(map[string]any); ok {
					walk(m)
				}
			}
		}
	}
	if doc != nil {
		walk(doc)
	}
	return slices.Sorted(maps.Keys(kinds))
}

// adfLines is the text of an ADF document with its lines, mentions and links.
func adfLines(doc map[string]any) string {
	var b strings.Builder
	writeADFLines(&b, doc)
	return strings.TrimRight(b.String(), "\n")
}

func writeADFLines(b *strings.Builder, node map[string]any) {
	attrs, _ := node["attrs"].(map[string]any)
	attr := func(name string) { s, _ := attrs[name].(string); b.WriteString(s) }
	kind, _ := node["type"].(string)
	switch kind {
	case "text":
		s, _ := node["text"].(string)
		b.WriteString(s)
		marks, _ := node["marks"].([]any)
		for _, mark := range marks {
			m, _ := mark.(map[string]any)
			attrs, _ := m["attrs"].(map[string]any)
			if href, _ := attrs["href"].(string); m["type"] == "link" && href != "" && href != s {
				b.WriteString(" (" + href + ")")
			}
		}
	case "hardBreak":
		b.WriteString("\n")
	case "mention", "emoji", "status":
		if s, _ := attrs["text"].(string); s == "" {
			attr("shortName")
		}
		attr("text")
	case "inlineCard":
		attr("url")
	case "blockCard", "embedCard":
		attr("url")
		b.WriteString("\n")
	case "media":
		b.WriteString("[media]\n")
	case "listItem", "taskItem":
		b.WriteString("- ")
	}
	children, _ := node["content"].([]any)
	for _, child := range children {
		if m, ok := child.(map[string]any); ok {
			writeADFLines(b, m)
		}
	}
	switch kind {
	case "paragraph", "heading", "codeBlock", "taskItem":
		b.WriteString("\n")
	}
}

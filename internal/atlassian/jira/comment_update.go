package jira

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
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
// it was before and as it is now. It keeps who can see it.
func (s *JiraService) UpdateComment(ctx context.Context, key, id, body string) (before, now *Comment, err error) {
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

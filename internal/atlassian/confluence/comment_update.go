package confluence

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// Resolution is the state of an inline comment. Changed is false when it had it.
type Resolution struct {
	CommentID string `json:"comment_id"`
	Status    string `json:"status"`
	Changed   bool   `json:"changed"`
}

// CommentUpdate is a comment that was edited. Kind is footer or inline.
type CommentUpdate struct {
	CommentID    string `json:"comment_id"`
	Kind         string `json:"kind"`
	Body         string `json:"body"`
	PreviousBody string `json:"previous_body"`
}

type fullComment struct {
	commentAPIResponse
	Status string `json:"resolutionStatus"` // of the inline ones
	path   string
}

func (c fullComment) resolved() bool { return c.Status == "resolved" }

// getComment reads a comment of either kind: their IDs do not tell which it is.
func (s *ConfluenceService) getComment(ctx context.Context, id string, kinds ...string) (*fullComment, string, error) {
	if err := checkID("comment_id", id); err != nil {
		return nil, "", err
	}
	for _, kind := range kinds {
		c := &fullComment{path: apiV2 + "/" + kind + "-comments/" + id}
		err := s.call(ctx, http.MethodGet, c.path+"?body-format=storage", nil, c)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		return c, kind, err
	}
	return nil, "", ErrNotFound
}

// putComment writes the next version of a comment. The version makes Confluence
// refuse it if somebody changed the comment in between.
func (s *ConfluenceService) putComment(ctx context.Context, c *fullComment, body string, resolved *bool) (*fullComment, error) {
	in := map[string]any{
		"version": map[string]any{"number": c.Version.Number + 1},
		"body":    map[string]any{"representation": "storage", "value": body},
	}
	if resolved != nil {
		in["resolved"] = *resolved
	}
	var out fullComment
	return &out, s.call(ctx, http.MethodPut, c.path, in, &out)
}

// ResolveComment resolves an inline comment, or opens it again.
func (s *ConfluenceService) ResolveComment(ctx context.Context, commentID string, resolved bool) (*Resolution, error) {
	c, kind, err := s.getComment(ctx, commentID, "inline", "footer")
	switch {
	case err != nil:
		return nil, err
	case kind == "footer":
		return nil, fmt.Errorf("confluence: %s is a comment at the foot of the page, and only inline comments can be resolved", commentID)
	case c.Status == "dangling":
		return nil, fmt.Errorf("confluence: the page does not have the text that it was on any more: Confluence does not let change comment %s", commentID)
	case c.resolved() == resolved:
		return &Resolution{commentID, c.Status, false}, nil
	}
	now, err := s.putComment(ctx, c, c.Body.Storage.Value, &resolved)
	if mayBeDone(err) {
		return nil, fmt.Errorf("%w. It is not known whether the comment changed: look at it, or try again", err)
	}
	if err != nil {
		return nil, err
	}
	return &Resolution{commentID, now.Status, true}, nil
}

// UpdateComment replaces the text of a comment. If the new one does not have
// something that the old one has, such as a mention or a macro, it is refused
// unless loseFormat. With an error after the text may have changed, the update has
// the old text.
func (s *ConfluenceService) UpdateComment(ctx context.Context, commentID, body string, loseFormat bool) (*CommentUpdate, error) {
	if strings.TrimSpace(body) == "" {
		return nil, errors.New("confluence: body is required")
	}
	c, kind, err := s.getComment(ctx, commentID, "footer", "inline")
	if err != nil {
		return nil, err
	}
	old := c.Body.Storage.Value
	if lost := lostMarkup(old, body); len(lost) > 0 && !loseFormat {
		return nil, fmt.Errorf("confluence: the new text loses parts of the comment: %s. Keep them, or accept it with lose_format", strings.Join(lost, ", "))
	}
	var resolved *bool
	if kind == "inline" {
		is := c.resolved()
		resolved = &is // it stays as it is
	}
	out := &CommentUpdate{CommentID: commentID, Kind: kind, PreviousBody: old}
	now, err := s.putComment(ctx, c, body, resolved)
	if mayBeDone(err) {
		return out, fmt.Errorf("%w. The comment may have been changed: look at it before you try again", err)
	}
	if err != nil {
		return nil, err
	}
	out.Body = now.Body.Storage.Value
	return out, nil
}

// mayBeDone says whether a write that failed with err may have been done.
func mayBeDone(err error) bool {
	return client.MayBeDone(err, ErrNotFound, ErrUnauthorized, ErrRateLimit, ErrConflict)
}

var (
	openTag = regexp.MustCompile(`<([a-zA-Z][\w:-]*)([^>]*?)\s*/?>`)
	// parameter is one of a macro, with its value
	parameter = regexp.MustCompile(`(?s)<ac:parameter([^>]*)>(.*?)</ac:parameter>`)
	ownID     = regexp.MustCompile(`\s(?:ac:local-id|ac:macro-id|ac:schema-version|local-id)=(?:"[^"]*"|'[^']*')`)
)

// lostMarkup names the tags that old has and body does not. One with other
// attributes is another one: they give the colours, and say who is mentioned. The
// parameters of the macros count with their value.
func lostMarkup(old, body string) []string {
	count := func(text string, each func(tag, name string)) {
		for _, m := range openTag.FindAllStringSubmatch(text, -1) {
			name, attrs := strings.ToLower(m[1]), ownID.ReplaceAllString(m[2], "")
			if attrs == "" && slices.Contains([]string{"p", "br", "span", "div", "tbody", "colgroup", "col"}, name) {
				continue
			}
			each(name+strings.ReplaceAll(attrs, "'", `"`), name)
		}
	}
	all := func(text string, each func(tag, name string)) {
		count(text, each)
		for _, m := range parameter.FindAllStringSubmatch(text, -1) {
			each("="+strings.ReplaceAll(ownID.ReplaceAllString(m[1], ""), "'", `"`)+">"+m[2], "ac:parameter")
		}
	}
	has := map[string]int{}
	all(body, func(tag, _ string) { has[tag]++ })
	var lost []string
	all(old, func(tag, name string) {
		if has[tag]--; has[tag] < 0 {
			lost = append(lost, name)
		}
	})
	slices.Sort(lost)
	return slices.Compact(lost)
}

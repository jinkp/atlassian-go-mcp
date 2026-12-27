package bitbucket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

func repoPath(workspace, repo string) string {
	return "/repositories/" + url.PathEscape(workspace) + "/" + url.PathEscape(repo)
}

func commentPath(workspace, repo string, prID, commentID int) string {
	return fmt.Sprintf("%s/pullrequests/%d/comments/%d", repoPath(workspace, repo), prID, commentID)
}

// ResolvePRComment resolves a comment of a pull request, or opens it again. A
// comment that was resolved already is not an error.
func (s *BitbucketCloudService) ResolvePRComment(ctx context.Context, workspace, repo string, prID, commentID int, reopen bool) error {
	path := commentPath(workspace, repo, prID, commentID) + "/resolve"
	if reopen {
		err := s.sendJSON(ctx, http.MethodDelete, path, nil, nil)
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w: there is no such comment, or it is not resolved", err)
		}
		return err
	}
	err := s.sendJSON(ctx, http.MethodPost, path, nil, nil)
	var status *client.StatusError
	if errors.As(err, &status) && status.Code == http.StatusConflict {
		return nil // documented: it has already been resolved
	}
	return err
}

// UpdatePRComment replaces the text of a comment, and returns the comment as it was
// and as it is now. before comes with the error when the edit may have been saved.
func (s *BitbucketCloudService) UpdatePRComment(ctx context.Context, workspace, repo string, prID, commentID int, message string) (before, now *PullRequestComment, err error) {
	if strings.TrimSpace(message) == "" {
		return nil, nil, errors.New("bitbucket: the text of a comment cannot be empty")
	}
	path := commentPath(workspace, repo, prID, commentID)
	before, now = &PullRequestComment{}, &PullRequestComment{}
	if err := s.getJSON(ctx, path, before); err != nil {
		return nil, nil, err
	}
	if before.Deleted {
		return nil, nil, errors.New("bitbucket: the comment is deleted")
	}
	err = s.sendJSON(ctx, http.MethodPut, path, map[string]any{"content": map[string]string{"raw": message}}, now)
	if err == nil {
		return before, now, nil
	}
	if !mayBeDone(err) {
		return nil, nil, err
	}
	return before, nil, fmt.Errorf("the result is not known, Bitbucket may have saved the edit: read the comment before trying again: %w", err)
}

// mayBeDone says whether a write that failed with err may have been done.
func mayBeDone(err error) bool {
	return client.MayBeDone(err, ErrNotFound, ErrUnauthorized, ErrRateLimit)
}

// Raw is the text of a comment as it was typed.
func (c *PullRequestComment) Raw() string {
	if c.Content == nil {
		return ""
	}
	return c.Content.Raw
}

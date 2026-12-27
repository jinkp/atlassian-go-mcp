package bitbucket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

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

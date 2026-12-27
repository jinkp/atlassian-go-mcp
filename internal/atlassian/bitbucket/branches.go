package bitbucket

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// CreateBranch creates a branch from a commit or another branch.
func (s *BitbucketCloudService) CreateBranch(ctx context.Context, workspace, repo, name, from string) (*Branch, error) {
	name, from = strings.TrimSpace(name), strings.TrimSpace(from)
	if name == "" || from == "" {
		return nil, errors.New("bitbucket: a branch needs its name and where it starts from")
	}
	if strings.HasPrefix(name, "refs/") {
		return nil, errors.New("bitbucket: the name of a branch goes without refs/heads/")
	}
	branch := &Branch{}
	in := map[string]any{"name": name, "target": map[string]string{"hash": from}}
	if err := s.sendJSON(ctx, http.MethodPost, repoPath(workspace, repo)+"/refs/branches", in, branch); err != nil {
		if mayBeDone(err) {
			err = fmt.Errorf("the result is not known, Bitbucket may have created the branch: look for it before trying again: %w", err)
		}
		return nil, err
	}
	return branch, nil
}

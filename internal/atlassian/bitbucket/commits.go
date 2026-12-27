package bitbucket

import (
	"context"
	"errors"
	"net/url"
	"regexp"
)

// CommitQuery says which commits to list. Without Revision, the ones of all the
// branches and tags.
type CommitQuery struct {
	Revision   string // a branch, a tag or a hash
	Exclude    string // leaves out the commits that are on it
	Path       string // only the commits that changed this file or folder
	MaxResults int
}

// CommitDetail is a commit with its parents and the files that it changed, against
// the first parent.
type CommitDetail struct {
	Commit
	Parents   []CommitRef           `json:"parents"`
	Files     []PullRequestDiffstat `json:"files"`
	MoreFiles bool                  `json:"more_files"` // Files does not have all of them
}

const maxCommitFiles = 500

// ListCommits lists the commits of a repository, the newest first.
func (s *BitbucketCloudService) ListCommits(ctx context.Context, workspace, repo string, q CommitQuery) ([]Commit, bool, error) {
	// include, and not the revision in the path: the name of a branch can have a "/"
	params := url.Values{}
	for name, value := range map[string]string{"include": q.Revision, "exclude": q.Exclude, "path": q.Path} {
		if value != "" {
			params.Set(name, value)
		}
	}
	path := repoPath(workspace, repo) + "/commits"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	return paginateUpTo[Commit](ctx, s, path, q.MaxResults)
}

var commitHash = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

// GetCommit returns a commit by its hash.
func (s *BitbucketCloudService) GetCommit(ctx context.Context, workspace, repo, hash string) (*CommitDetail, error) {
	if !commitHash.MatchString(hash) {
		return nil, errors.New("bitbucket: a commit is a hash of 7 to 40 characters, from bb_list_commits")
	}
	base := repoPath(workspace, repo)
	out := &CommitDetail{Parents: []CommitRef{}}
	if err := s.getJSON(ctx, base+"/commit/"+hash, out); err != nil {
		return nil, err
	}
	var err error
	out.Files, out.MoreFiles, err = paginateUpTo[PullRequestDiffstat](ctx, s, base+"/diffstat/"+hash, maxCommitFiles)
	return out, err
}

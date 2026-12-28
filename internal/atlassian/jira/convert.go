package jira

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ConvertRequest says what to turn an issue into. ParentKey is for a subtask.
type ConvertRequest struct {
	Key, IssueType, ParentKey string
	LoseStatus                bool // accept that the status changes when the new type does not have it
}

// IssuePlace is what converting an issue can change.
type IssuePlace struct {
	IssueType string `json:"issue_type"`
	Status    string `json:"status"`
	Parent    string `json:"parent,omitempty"`
}

// ConvertResult is an issue that was converted, and what it was, to put it back.
type ConvertResult struct {
	Key       string     `json:"issue_key"`
	IssueType string     `json:"issue_type"`
	Parent    string     `json:"parent,omitempty"`
	Before    IssuePlace `json:"before"`
	// StatusChanged: the new type does not have the status, and Jira put another one
	StatusChanged bool `json:"status_changed,omitempty"`
}

// ConvertPoll is how long to wait between two looks at the task that converts an
// issue. The tests change it.
var ConvertPoll = time.Second

const convertLooks = 30

// ConvertIssue turns an issue into a subtask of another one, or a subtask into an
// issue of its own. Jira does it with its bulk move: the edit of an issue does not
// change between the two.
func (s *JiraService) ConvertIssue(ctx context.Context, r ConvertRequest) (*ConvertResult, error) {
	var issue struct {
		Fields struct {
			Project struct {
				Key string `json:"key"`
			} `json:"project"`
			IssueType struct {
				Name    string `json:"name"`
				Subtask bool   `json:"subtask"`
			} `json:"issuetype"`
			Status struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"status"`
			Parent struct {
				Key string `json:"key"`
			} `json:"parent"`
			Subtasks []struct {
				Key string `json:"key"`
			} `json:"subtasks"`
		} `json:"fields"`
	}
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/issue/"+url.PathEscape(r.Key)+"?fields=project,issuetype,status,parent,subtasks", nil, &issue); err != nil {
		return nil, err
	}
	is := issue.Fields
	types, err := s.GetProjectStatuses(ctx, is.Project.Key)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(types, func(t TypeStatuses) bool {
		return strings.EqualFold(t.IssueType, r.IssueType) || t.IssueTypeID == r.IssueType
	})
	if i < 0 {
		names := make([]string, len(types))
		for i, t := range types {
			names[i] = t.IssueType
		}
		return nil, fmt.Errorf("jira: %s has no issue type %q. It has: %s", is.Project.Key, r.IssueType, strings.Join(names, ", "))
	}
	to := types[i]
	hasStatus := slices.ContainsFunc(to.Statuses, func(st Status) bool { return st.ID == is.Status.ID })
	switch {
	case to.Subtask && is.IssueType.Subtask:
		return nil, fmt.Errorf("jira: %s is already a subtask", r.Key)
	case !to.Subtask && !is.IssueType.Subtask:
		return nil, fmt.Errorf("jira: %s is not a subtask, and %s is not a type of subtask: there is nothing to convert", r.Key, to.IssueType)
	case to.Subtask && r.ParentKey == "":
		return nil, errors.New("jira: parent_key is required to convert an issue into a subtask")
	case !to.Subtask && r.ParentKey != "":
		return nil, errors.New("jira: parent_key is not for this: only a subtask gets a parent here")
	case to.Subtask && len(is.Subtasks) > 0:
		keys := make([]string, len(is.Subtasks))
		for i, sub := range is.Subtasks {
			keys[i] = sub.Key
		}
		return nil, fmt.Errorf("jira: %s has subtasks, and a subtask cannot have them: %s", r.Key, strings.Join(keys, ", "))
	case !r.LoseStatus && !hasStatus:
		return nil, fmt.Errorf("jira: the type %s does not have the status %q: Jira would change it to the first one of its workflow. To accept it, use lose_status", to.IssueType, is.Status.Name)
	}

	out := &ConvertResult{r.Key, to.IssueType, r.ParentKey, IssuePlace{is.IssueType.Name, is.Status.Name, is.Parent.Key}, !hasStatus}
	unknown := func(err error) error {
		return fmt.Errorf("%w. It is not known whether %s was converted: look at it before you try again. It was a %s in %q, with the parent %q", err, r.Key, is.IssueType.Name, is.Status.Name, is.Parent.Key)
	}
	target := is.Project.Key + "," + to.IssueTypeID
	if r.ParentKey != "" {
		target += "," + r.ParentKey
	}
	var task struct {
		ID string `json:"taskId"`
	}
	err = s.call(ctx, http.MethodPost, "/rest/api/3/bulk/issues/move", map[string]any{
		"sendBulkNotification": true,
		"targetToSourcesMapping": map[string]any{target: map[string]any{
			"issueIdsOrKeys": []string{r.Key}, "inferFieldDefaults": true, "inferStatusDefaults": true,
			"inferSubtaskTypeDefault": true, "inferClassificationDefaults": true,
		}},
	}, &task)
	if mayBeDone(err) {
		return nil, unknown(err)
	}
	if err != nil {
		return nil, err
	}
	if task.ID == "" {
		return nil, unknown(errors.New("jira: the answer does not have the task that converts it"))
	}
	if err := s.waitForMove(ctx, task.ID); err != nil {
		var failed moveFailed
		if errors.As(err, &failed) {
			return nil, err
		}
		return nil, unknown(fmt.Errorf("%w (task %s of Jira)", err, task.ID))
	}
	return out, nil
}

// moveFailed is why Jira did not move the issue.
type moveFailed string

func (e moveFailed) Error() string { return "jira: the issue was not converted: " + string(e) }

// waitForMove waits until a bulk move of one issue ends. A look that fails ends
// the wait only when the next ones would fail too, as without permission.
func (s *JiraService) waitForMove(ctx context.Context, id string) error {
	var failure error // of the last look
	for range convertLooks {
		var task struct {
			Status  string              `json:"status"`
			Failed  map[string][]string `json:"failedAccessibleIssues"`
			Invalid int                 `json:"invalidOrInaccessibleIssueCount"`
		}
		failure = s.call(ctx, http.MethodGet, "/rest/api/3/bulk/queue/"+url.PathEscape(id), nil, &task)
		if failure != nil && !mayBeDone(failure) && !errors.Is(failure, ErrRateLimit) {
			return failure // it will not change
		}
		for _, why := range task.Failed {
			return moveFailed(strings.Join(why, "; "))
		}
		switch task.Status {
		case "COMPLETE":
			if task.Invalid > 0 {
				return moveFailed("Jira says that it is not valid, or that you cannot see it")
			}
			return nil
		case "FAILED", "CANCELLED", "DEAD":
			return errors.New("jira: the task that converts it ended as " + task.Status)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(ConvertPoll):
		}
	}
	if failure != nil {
		return failure
	}
	return errors.New("jira: the task that converts it did not end in time")
}

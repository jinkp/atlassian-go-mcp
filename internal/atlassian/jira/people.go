package jira

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// Account is a person of Jira.
type Account struct {
	AccountID   string `json:"account_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email,omitempty"` // empty when the person hides it
	TimeZone    string `json:"time_zone,omitempty"`
	Active      bool   `json:"active"`
}

type accountJSON struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"emailAddress"`
	TimeZone    string `json:"timeZone"`
	Active      bool   `json:"active"`
}

// GetMyself returns the owner of the token.
func (s *JiraService) GetMyself(ctx context.Context) (*Account, error) {
	var me accountJSON
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/myself", nil, &me); err != nil {
		return nil, err
	}
	a := Account(me)
	return &a, nil
}

// SearchAssignable lists who can be assigned to an issue, or to a new issue of a
// project. query is a part of the name or of the email, or empty.
func (s *JiraService) SearchAssignable(ctx context.Context, issueKey, projectKey, query string, maxResults int) ([]Account, error) {
	if (issueKey == "") == (projectKey == "") {
		return nil, errors.New("jira: give issue_key or project_key, one of them")
	}
	params := url.Values{"query": {query}, "maxResults": {strconv.Itoa(maxResults)}}
	if issueKey != "" {
		params.Set("issueKey", issueKey)
	} else {
		params.Set("project", projectKey)
	}
	var found []accountJSON
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/user/assignable/search?"+params.Encode(), nil, &found); err != nil {
		return nil, err
	}
	out := make([]Account, len(found))
	for i, a := range found {
		out[i] = Account(a)
	}
	return out, nil
}

// WatchIssue makes the owner of the token follow an issue.
func (s *JiraService) WatchIssue(ctx context.Context, key string) error {
	// documented: without a user in the body, it is the one that calls
	return s.call(ctx, http.MethodPost, watchersPath(key), nil, nil)
}

// UnwatchIssue makes them stop following it.
func (s *JiraService) UnwatchIssue(ctx context.Context, key string) error {
	me, err := s.GetMyself(ctx)
	if err != nil {
		return err
	}
	return s.call(ctx, http.MethodDelete, watchersPath(key)+"?accountId="+url.QueryEscape(me.AccountID), nil, nil)
}

func watchersPath(key string) string {
	return "/rest/api/3/issue/" + url.PathEscape(key) + "/watchers"
}

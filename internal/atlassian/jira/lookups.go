package jira

import (
	"context"
	"net/http"
	"net/url"
)

// Component is a component of a project.
type Component struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Lead        string `json:"lead,omitempty"`
}

// GetComponents lists the components of a project.
func (s *JiraService) GetComponents(ctx context.Context, projectKey string) ([]Component, error) {
	var list []struct {
		ID          string     `json:"id"`
		Name        string     `json:"name"`
		Description string     `json:"description"`
		Lead        authorJSON `json:"lead"`
	}
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/project/"+url.PathEscape(projectKey)+"/components", nil, &list); err != nil {
		return nil, err
	}
	out := make([]Component, len(list))
	for i, c := range list {
		out[i] = Component{c.ID, c.Name, c.Description, c.Lead.DisplayName}
	}
	return out, nil
}

// Status is a status of the issues. Category is the group that Jira puts it in,
// such as "To Do".
type Status struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
}

// TypeStatuses is the statuses that the issues of a type can have in a project.
type TypeStatuses struct {
	IssueType   string   `json:"issue_type"`
	IssueTypeID string   `json:"issue_type_id"`
	Subtask     bool     `json:"subtask"`
	Statuses    []Status `json:"statuses"`
}

type statusDetailsJSON struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category struct {
		Name string `json:"name"`
	} `json:"statusCategory"`
}

func toStatuses(list []statusDetailsJSON) []Status {
	out := make([]Status, len(list))
	for i, st := range list {
		out[i] = Status{st.ID, st.Name, st.Category.Name}
	}
	return out
}

// GetStatuses lists the statuses of all the workflows that are in use.
func (s *JiraService) GetStatuses(ctx context.Context) ([]Status, error) {
	var list []statusDetailsJSON
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/status", nil, &list); err != nil {
		return nil, err
	}
	return toStatuses(list), nil
}

// GetProjectStatuses lists the issue types of a project with their statuses.
func (s *JiraService) GetProjectStatuses(ctx context.Context, projectKey string) ([]TypeStatuses, error) {
	var list []struct {
		ID       string              `json:"id"`
		Name     string              `json:"name"`
		Subtask  bool                `json:"subtask"`
		Statuses []statusDetailsJSON `json:"statuses"`
	}
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/project/"+url.PathEscape(projectKey)+"/statuses", nil, &list); err != nil {
		return nil, err
	}
	out := make([]TypeStatuses, len(list))
	for i, t := range list {
		out[i] = TypeStatuses{t.Name, t.ID, t.Subtask, toStatuses(t.Statuses)}
	}
	return out, nil
}

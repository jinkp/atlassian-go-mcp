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

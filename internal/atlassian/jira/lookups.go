package jira

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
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

// Filter is a search that somebody saved.
type Filter struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	JQL         string `json:"jql"`
	Owner       string `json:"owner,omitempty"`
	Favourite   bool   `json:"favourite"`
}

// FilterList is a list of filters. MoreResults says that there are others.
type FilterList struct {
	Filters     []Filter `json:"filters"`
	MoreResults bool     `json:"more_results"`
}

type filterJSON struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	JQL         string     `json:"jql"`
	Owner       authorJSON `json:"owner"`
	Favourite   bool       `json:"favourite"`
}

// SearchFilters lists the saved filters that have name in their name, or all the
// ones that the user can see. mine leaves only their own and their favourites.
func (s *JiraService) SearchFilters(ctx context.Context, name string, mine bool, maxResults int) (*FilterList, error) {
	q := url.Values{"expand": {"description,favourite,jql,owner"}}
	var found []filterJSON
	out := &FilterList{}
	if mine {
		q.Set("includeFavourites", "true")
		if err := s.call(ctx, http.MethodGet, "/rest/api/3/filter/my?"+q.Encode(), nil, &found); err != nil {
			return nil, err
		}
		found = slices.DeleteFunc(found, func(f filterJSON) bool {
			return !strings.Contains(strings.ToLower(f.Name), strings.ToLower(name))
		})
		if out.MoreResults = len(found) > maxResults; out.MoreResults {
			found = found[:maxResults]
		}
	} else {
		q.Set("maxResults", strconv.Itoa(maxResults))
		if name != "" {
			q.Set("filterName", name)
			q.Set("isSubstringMatch", "true")
		}
		var page struct {
			IsLast bool         `json:"isLast"`
			Values []filterJSON `json:"values"`
		}
		if err := s.call(ctx, http.MethodGet, "/rest/api/3/filter/search?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		found, out.MoreResults = page.Values, !page.IsLast
	}
	out.Filters = make([]Filter, len(found))
	for i, f := range found {
		out.Filters[i] = Filter{f.ID, f.Name, f.Description, f.JQL, f.Owner.DisplayName, f.Favourite}
	}
	return out, nil
}

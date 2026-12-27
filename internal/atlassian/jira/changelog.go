package jira

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Change is one edit of an issue: a person changed one or more fields.
type Change struct {
	ID      string
	Author  string
	Created time.Time
	Items   []ChangeItem
}

// ChangeItem is a field of a Change, with its value before and after.
type ChangeItem struct {
	Field string
	From  string
	To    string
}

type changelogPage struct {
	Total  int `json:"total"`
	Values []struct {
		ID      string     `json:"id"`
		Author  authorJSON `json:"author"`
		Created string     `json:"created"`
		Items   []struct {
			Field      string `json:"field"`
			From       string `json:"from"`
			FromString string `json:"fromString"`
			To         string `json:"to"`
			ToString   string `json:"toString"`
		} `json:"items"`
	} `json:"values"`
}

const changelogPageSize = 100

// GetChangelog returns the last maxResults changes of an issue, oldest first,
// and how many it has.
func (s *JiraService) GetChangelog(ctx context.Context, key string, maxResults int) ([]Change, int, error) {
	changes := []Change{}
	get := func(start int) (page changelogPage, err error) {
		path := fmt.Sprintf("/rest/api/3/issue/%s/changelog?startAt=%d&maxResults=%d", url.PathEscape(key), start, changelogPageSize)
		err = s.call(ctx, http.MethodGet, path, nil, &page)
		return page, err
	}
	// Jira gives the oldest first: the first page says where the last ones are.
	page, err := get(0)
	if err != nil {
		return nil, 0, err
	}
	total, at := page.Total, 0
	first := max(0, total-maxResults)
	for {
		for i, v := range page.Values {
			if at+i < first {
				continue
			}
			c := Change{ID: v.ID, Author: v.Author.DisplayName}
			if t, err := time.Parse(jiraTimeLayout, v.Created); err == nil {
				c.Created = t.UTC()
			}
			for _, it := range v.Items {
				item := ChangeItem{Field: it.Field, From: it.FromString, To: it.ToString}
				if item.From == "" {
					item.From = it.From
				}
				if item.To == "" {
					item.To = it.To
				}
				c.Items = append(c.Items, item)
			}
			changes = append(changes, c)
		}
		at = max(at+len(page.Values), first)
		if at >= total || len(page.Values) == 0 {
			return changes, total, nil
		}
		if page, err = get(at); err != nil {
			return nil, 0, err
		}
	}
}

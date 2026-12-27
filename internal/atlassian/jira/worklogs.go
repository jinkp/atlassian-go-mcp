package jira

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// LoggedTime is a worklog of an issue.
type LoggedTime struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Started   string `json:"started,omitempty"`
	TimeSpent string `json:"time_spent"`
	Seconds   int    `json:"seconds"`
	Comment   string `json:"comment,omitempty"`
}

// WorklogList is the last worklogs of an issue, the oldest first. Seconds is the
// sum of these, and Total how many the issue has.
type WorklogList struct {
	Worklogs    []LoggedTime `json:"worklogs"`
	Seconds     int          `json:"seconds"`
	Total       int          `json:"total"`
	MoreResults bool         `json:"more_results"`
}

type worklogPage struct {
	Total    int `json:"total"`
	Worklogs []struct {
		worklogItemJSON
		TimeSpent string         `json:"timeSpent"`
		Comment   map[string]any `json:"comment"`
	} `json:"worklogs"`
}

// GetWorklogs returns the last worklogs of an issue.
func (s *JiraService) GetWorklogs(ctx context.Context, key string, last int) (*WorklogList, error) {
	read := func(start int) (*worklogPage, error) {
		var p worklogPage
		return &p, s.call(ctx, http.MethodGet, fmt.Sprintf("/rest/api/3/issue/%s/worklog?maxResults=%d&startAt=%d", url.PathEscape(key), last, start), nil, &p)
	}
	p, err := read(0)
	if err == nil && p.Total > last { // the oldest come first
		p, err = read(p.Total - last)
	}
	if err != nil {
		return nil, err
	}
	out := &WorklogList{Worklogs: make([]LoggedTime, len(p.Worklogs)), Total: p.Total, MoreResults: p.Total > len(p.Worklogs)}
	for i, w := range p.Worklogs {
		l := LoggedTime{ID: w.ID, Author: w.Author.DisplayName, TimeSpent: w.TimeSpent, Seconds: w.TimeSpentSeconds, Comment: adfToPlainText(w.Comment)}
		if at, err := time.Parse(jiraTimeLayout, w.Started); err == nil {
			l.Started = at.UTC().Format(time.RFC3339)
		}
		out.Worklogs[i] = l
		out.Seconds += l.Seconds
	}
	return out, nil
}

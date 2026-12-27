package confluence

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"
)

// Label is a label of a page. The prefix is global for the ones that all see.
type Label struct {
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
}

// LabelList is a page of the labels of a page.
type LabelList struct {
	Results    []Label `json:"results"`
	NextCursor string  `json:"next_cursor,omitempty"`
}

// GetLabels lists the labels of a page.
func (s *ConfluenceService) GetLabels(ctx context.Context, pageID string, limit int, cursor string) (*LabelList, error) {
	if err := checkID("page_id", pageID); err != nil {
		return nil, err
	}
	var list struct {
		Results []Label   `json:"results"`
		Links   confLinks `json:"_links"`
	}
	if err := s.call(ctx, http.MethodGet, apiV2+"/pages/"+pageID+"/labels?"+pageOf(limit, 50, cursor).Encode(), nil, &list); err != nil {
		return nil, err
	}
	return &LabelList{append([]Label{}, list.Results...), extractCursor(list.Links.Next)}, nil
}

// AddLabels adds labels to the ones of a page, and returns all that it has then.
func (s *ConfluenceService) AddLabels(ctx context.Context, pageID string, names []string) ([]string, error) {
	if err := checkID("page_id", pageID); err != nil {
		return nil, err
	}
	var in []Label
	for _, name := range names {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if strings.ContainsFunc(name, unicode.IsSpace) {
			return nil, fmt.Errorf("confluence: the label %q has a space, and a label cannot have one", name)
		}
		in = append(in, Label{Name: name, Prefix: "global"})
	}
	if len(in) == 0 {
		return nil, errors.New("confluence: labels is required")
	}
	var has struct {
		Results []Label `json:"results"`
	}
	if err := s.call(ctx, http.MethodPost, apiV1+"/content/"+pageID+"/label", in, &has); err != nil {
		return nil, err
	}
	out := make([]string, len(has.Results))
	for i, l := range has.Results {
		out[i] = l.Name
	}
	return out, nil
}

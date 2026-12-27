package confluence

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Found is a result of SearchText.
type Found struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	URL     string `json:"url"` // after the address of the site
	Excerpt string `json:"excerpt,omitempty"`
}

// SearchText looks for words in the pages, blog posts, comments and files, and
// says if there are more results. words has no quotes and no operators.
func (s *ConfluenceService) SearchText(ctx context.Context, words string, limit int) ([]Found, bool, error) {
	q := url.Values{"cql": {`text ~ "` + words + `"`}, "limit": {strconv.Itoa(limit)}}
	var page struct {
		Results []struct {
			searchItemAPIResponse
			URL string `json:"url"`
		} `json:"results"`
		TotalSize int `json:"totalSize"`
	}
	if err := s.call(ctx, http.MethodGet, apiV1+"/search?"+q.Encode(), nil, &page); err != nil {
		return nil, false, err
	}
	out := make([]Found, len(page.Results))
	for i, r := range page.Results {
		out[i] = Found{r.Content.ID, r.Title, r.Content.Type, "/wiki" + r.URL, r.Excerpt}
	}
	return out, page.TotalSize > len(out), nil
}

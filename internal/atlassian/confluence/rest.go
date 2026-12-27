package confluence

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

const (
	apiV1 = "/wiki/rest/api"
	apiV2 = "/wiki/api/v2"
)

// call sends a request and decodes the JSON answer into out, if it is not nil. The
// status must be one of the 2xx.
func (s *ConfluenceService) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("confluence: marshaling request: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("confluence: building request: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.send(req, out)
}

func (s *ConfluenceService) send(req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := s.doer.Do(req)
	if err != nil {
		return fmt.Errorf("confluence: request failed: %w", err)
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("confluence: decoding response: %w", err)
	}
	return nil
}

func statusError(resp *http.Response) error {
	if resp.StatusCode/100 == 2 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	text := client.ErrorText(string(b))
	switch resp.StatusCode {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		if text == "" {
			return ErrUnauthorized
		}
		return fmt.Errorf("%w. Confluence says: %s", ErrUnauthorized, text) // such as a scope that the token lacks
	case http.StatusTooManyRequests:
		return ErrRateLimit
	case http.StatusConflict:
		return ErrConflict
	}
	return &client.StatusError{API: "confluence", Code: resp.StatusCode, Text: text}
}

var numericID = regexp.MustCompile(`^[0-9]+$`)

// checkID refuses an ID that is not a number. what is the argument that has it.
func checkID(what, id string) error {
	if !numericID.MatchString(id) {
		return fmt.Errorf("confluence: %s must be a number", what)
	}
	return nil
}

// pageOf is the query of a page of a list: limit is normal when it is not given,
// and at most the 250 of the API.
func pageOf(limit, normal int, cursor string) url.Values {
	if limit <= 0 {
		limit = normal
	}
	q := url.Values{"limit": {strconv.Itoa(min(limit, 250))}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	return q
}

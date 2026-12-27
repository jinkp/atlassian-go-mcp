package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// call sends a request and decodes the JSON answer into out. The status must be
// one of the 2xx.
func (s *JiraService) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("jira: marshaling request: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("jira: building request: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.send(req, out)
}

func (s *JiraService) send(req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := s.doer.Do(req)
	if err != nil {
		return fmt.Errorf("jira: request failed: %w", err)
	}
	defer resp.Body.Close()
	if err := statusError(resp); err != nil {
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("jira: decoding response: %w", err)
	}
	return nil
}

func statusError(resp *http.Response) error {
	switch {
	case resp.StatusCode/100 == 2:
		return nil
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return unauthorized(resp)
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrRateLimit
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return &unexpectedStatus{resp.StatusCode, client.ErrorText(string(b))}
}

type unexpectedStatus struct {
	code int
	text string
}

func (e *unexpectedStatus) Error() string {
	return fmt.Sprintf("jira: unexpected status %d: %s", e.code, e.text)
}

// refused says whether err is an answer of Jira that did not do what it was asked.
// With any other error, Jira may have done it.
func refused(err error) bool {
	var status *unexpectedStatus
	if errors.As(err, &status) {
		return status.code/100 == 4 && status.code != http.StatusRequestTimeout
	}
	return errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrRateLimit)
}

// unauthorized is ErrUnauthorized with what Jira says about it, such as a scope
// that the token lacks.
func unauthorized(resp *http.Response) error {
	var body struct {
		Message       string            `json:"message"`
		ErrorMessages []string          `json:"errorMessages"`
		Errors        map[string]string `json:"errors"`
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if json.Unmarshal(b, &body) != nil {
		return ErrUnauthorized
	}
	says := body.ErrorMessages
	for _, text := range body.Errors {
		says = append(says, text)
	}
	if body.Message != "" {
		says = append(says, body.Message)
	}
	if len(says) == 0 {
		return ErrUnauthorized
	}
	slices.Sort(says)
	return fmt.Errorf("%w. Jira says: %s", ErrUnauthorized, client.ErrorText(strings.Join(says, "; ")))
}

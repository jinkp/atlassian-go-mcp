package jira

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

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

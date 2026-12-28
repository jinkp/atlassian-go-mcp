package bitbucket

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
)

// refusedError is an ErrUnauthorized that says whether it was a 401 or a 403.
type refusedError struct {
	error
	forbidden bool
}

func (e *refusedError) Unwrap() error { return e.error }

func (e *refusedError) Is(target error) bool { return target == ErrForbidden && e.forbidden }

// unauthorized is ErrUnauthorized with what Bitbucket says about it: a token
// without a scope gets the ones that the call needs.
func unauthorized(resp *http.Response) error {
	return &refusedError{refusal(resp), resp.StatusCode == http.StatusForbidden}
}

func refusal(resp *http.Response) error {
	var body struct {
		Error struct {
			Message string          `json:"message"`
			Detail  json.RawMessage `json:"detail"`
		} `json:"error"`
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if json.Unmarshal(b, &body) != nil || body.Error.Message == "" {
		return ErrUnauthorized
	}
	says := []string{client.ErrorText(body.Error.Message)}
	var scopes struct{ Required, Granted []string }
	var text string
	switch {
	case json.Unmarshal(body.Error.Detail, &scopes) == nil && len(scopes.Required) > 0:
		says = append(says, "it needs the scopes: "+client.ErrorText(strings.Join(scopes.Required, ", ")))
		if len(scopes.Granted) > 0 {
			says = append(says, "the token has: "+client.ErrorText(strings.Join(scopes.Granted, ", ")))
		}
	case json.Unmarshal(body.Error.Detail, &text) == nil && text != "":
		says = append(says, client.ErrorText(text))
	}
	return fmt.Errorf("%w. Bitbucket says: %s", ErrUnauthorized, strings.Join(says, "; "))
}

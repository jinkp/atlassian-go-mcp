package jira

import (
	"context"
	"net/http"
)

// Account is a person of Jira.
type Account struct {
	AccountID   string `json:"account_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email,omitempty"` // empty when the person hides it
	TimeZone    string `json:"time_zone,omitempty"`
	Active      bool   `json:"active"`
}

type accountJSON struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"emailAddress"`
	TimeZone    string `json:"timeZone"`
	Active      bool   `json:"active"`
}

// GetMyself returns the owner of the token.
func (s *JiraService) GetMyself(ctx context.Context) (*Account, error) {
	var me accountJSON
	if err := s.call(ctx, http.MethodGet, "/rest/api/3/myself", nil, &me); err != nil {
		return nil, err
	}
	a := Account(me)
	return &a, nil
}

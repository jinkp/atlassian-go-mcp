package client

import (
	"errors"
	"fmt"
	"net/http"
)

// StatusError is an answer with a status that a service does not have an error for.
type StatusError struct {
	API  string
	Code int
	Text string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: unexpected status %d: %s", e.API, e.Code, e.Text)
}

// MayBeDone says whether a write that failed with err may have been done: the
// answer was lost, or it is not a clear refusal. refusals are the errors of the
// service for the statuses that are one.
func MayBeDone(err error, refusals ...error) bool {
	var status *StatusError
	if errors.As(err, &status) {
		return status.Code/100 != 4 || status.Code == http.StatusRequestTimeout
	}
	if errors.Is(err, ErrCloudID) {
		return false
	}
	for _, refusal := range refusals {
		if errors.Is(err, refusal) {
			return false
		}
	}
	return err != nil
}

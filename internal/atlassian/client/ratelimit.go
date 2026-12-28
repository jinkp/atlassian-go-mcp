package client

import (
	"fmt"
	"time"
)

// RateLimited is the error of a service for a 429. All of them are the same
// error for a RateLimitError.
type RateLimited string

func (e RateLimited) Error() string { return string(e) }

// RateLimitError is a 429 whose wait did not fit in the time of the request.
type RateLimitError struct {
	Wait  time.Duration
	Asked bool // the server asked for Wait, with Retry-After
}

func (e *RateLimitError) Error() string {
	if e.Asked {
		return fmt.Sprintf("rate limited: too many requests, and the wait that the server asks for does not fit in the time of this request (Retry-After: %s)", e.Wait)
	}
	return "rate limited: too many requests, and the time of this request ended before another try"
}

// Is makes it the ErrRateLimit of every service.
func (e *RateLimitError) Is(target error) bool {
	_, ok := target.(RateLimited)
	return ok
}

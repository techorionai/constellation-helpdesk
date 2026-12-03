// Package ratelimit is the port of the rate limit counter of the public web
// form.
package ratelimit

import (
	"context"
	"errors"
	"time"
)

// ErrUnavailable means that the counter cannot serve requests.
var ErrUnavailable = errors.New("the rate limit store is not available")

// Decision is the result of a count.
type Decision struct {
	// Allowed is true if the request is inside the limit.
	Allowed bool
	// RetryAfter is the time to the end of the window. It is set when Allowed
	// is false.
	RetryAfter time.Duration
}

// Limiter counts requests in a fixed window.
type Limiter interface {
	// Allow counts one request for the key of the bucket. The window starts at
	// the first request of the key. A failure of the store wraps
	// ErrUnavailable.
	Allow(ctx context.Context, bucket, key string, limit int, window time.Duration) (Decision, error)
}

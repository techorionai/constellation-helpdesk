// Package challenges is the port of the store of the used web form challenges.
package challenges

import (
	"context"
	"errors"
	"time"
)

// ErrUnavailable means that the store cannot serve requests.
var ErrUnavailable = errors.New("the challenge store is not available")

// Store keeps the challenges that a request used.
type Store interface {
	// Use marks the challenge as used. The mark ends after ttl. It returns true
	// if this call marked it, and false if an earlier call did. A failure of the
	// store wraps ErrUnavailable.
	Use(ctx context.Context, challenge string, ttl time.Duration) (bool, error)
}

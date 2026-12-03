// Package valkey holds the Valkey adapters of the rate limit port and of the
// port of the used challenges.
package valkey

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	valkeygo "github.com/valkey-io/valkey-go"

	"github.com/techorionai/constellation-helpdesk/internal/ports/challenges"
	"github.com/techorionai/constellation-helpdesk/internal/ports/ratelimit"
)

const callTimeout = 2 * time.Second

// KeyFunc makes a key with the key prefix of the service.
type KeyFunc func(parts ...string) string

// Limiter counts requests in a fixed window with INCR and PEXPIRE NX in one
// MULTI/EXEC transaction. The user of the service has no scripting right, so the
// adapter uses no script. The key is the hash of the value, so the key has no
// address.
type Limiter struct {
	client valkeygo.Client
	key    KeyFunc
}

var _ ratelimit.Limiter = (*Limiter)(nil)

// NewLimiter makes the limiter.
func NewLimiter(client valkeygo.Client, key KeyFunc) (*Limiter, error) {
	if client == nil || key == nil {
		return nil, errors.New("valkey rate limiter: the client and the key function are required")
	}
	return &Limiter{client: client, key: key}, nil
}

// Allow counts one request for the key of the bucket.
func (l *Limiter) Allow(ctx context.Context, bucket, key string, limit int, window time.Duration) (ratelimit.Decision, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	sum := sha256.Sum256([]byte(key))
	k := l.key("rl", bucket, hex.EncodeToString(sum[:]))
	ms := max(window.Milliseconds(), 1)
	res := l.client.DoMulti(ctx,
		l.client.B().Multi().Build(),
		l.client.B().Incr().Key(k).Build(),
		l.client.B().Pexpire().Key(k).Milliseconds(ms).Nx().Build(),
		l.client.B().Pttl().Key(k).Build(),
		l.client.B().Exec().Build())
	for _, r := range res {
		if err := r.Error(); err != nil {
			return ratelimit.Decision{}, fmt.Errorf("count request: %w: %w", ratelimit.ErrUnavailable, err)
		}
	}
	replies, err := res[len(res)-1].ToArray()
	if err != nil || len(replies) != 3 {
		return ratelimit.Decision{}, fmt.Errorf("count request: %w: bad reply", ratelimit.ErrUnavailable)
	}
	n, err := replies[0].AsInt64()
	if err != nil {
		return ratelimit.Decision{}, fmt.Errorf("count request: %w: %w", ratelimit.ErrUnavailable, err)
	}
	if n <= int64(limit) {
		return ratelimit.Decision{Allowed: true}, nil
	}
	ttl, err := replies[2].AsInt64()
	if err != nil || ttl < 0 {
		ttl = window.Milliseconds()
	}
	return ratelimit.Decision{Allowed: false, RetryAfter: time.Duration(ttl) * time.Millisecond}, nil
}

// Challenges is the store of the used challenges. It uses SET NX PX.
type Challenges struct {
	client valkeygo.Client
	key    KeyFunc
}

var _ challenges.Store = (*Challenges)(nil)

// NewChallenges makes the store.
func NewChallenges(client valkeygo.Client, key KeyFunc) (*Challenges, error) {
	if client == nil || key == nil {
		return nil, errors.New("valkey challenge store: the client and the key function are required")
	}
	return &Challenges{client: client, key: key}, nil
}

// Use marks the challenge as used for ttl. The challenge is a value of 64
// hexadecimal characters that the proof check made safe for a key.
func (c *Challenges) Use(ctx context.Context, challenge string, ttl time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	k := c.key("webform", "used", challenge)
	err := c.client.Do(ctx, c.client.B().Set().Key(k).Value("1").Nx().PxMilliseconds(max(ttl.Milliseconds(), 1)).Build()).Error()
	switch {
	case err == nil:
		return true, nil
	case valkeygo.IsValkeyNil(err):
		return false, nil
	default:
		return false, fmt.Errorf("mark the challenge: %w: %w", challenges.ErrUnavailable, err)
	}
}

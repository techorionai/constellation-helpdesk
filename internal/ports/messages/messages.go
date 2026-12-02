// Package messages is the port of the store of the ticket messages and of the
// idempotency keys of the replies.
package messages

import (
	"context"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Errors of the store.
var (
	// ErrNotFound means that the message does not exist.
	ErrNotFound = errors.New("message not found")
	// ErrUnavailable means that the store did not answer.
	ErrUnavailable = errors.New("the store is not available")
)

// Cursor is the position after the last message of a page.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// KeyRow is a row of the idempotency keys.
type KeyRow struct {
	RequestHash []byte
	ReplyID     string
}

// Update is the change of the delivery state of a reply. The store writes all
// fields, so the worker gives the full new state.
type Update struct {
	Status          domain.DeliveryStatus
	FailureCode     domain.FailureCode
	EmailMessageID  *string
	MessageIDHeader *string
	AcceptedAt      *time.Time
	Attempts        int
	// NextAttemptAt is nil for a final status.
	NextAttemptAt *time.Time
	UpdatedAt     time.Time
}

// Repository stores the ticket messages. A method that changes data joins the
// transaction in the context, if there is one. The caller starts the
// transaction and commits it.
type Repository interface {
	// Insert adds a message.
	Insert(ctx context.Context, m domain.TicketMessage) error
	// Get returns a message, or ErrNotFound.
	Get(ctx context.Context, id string) (domain.TicketMessage, error)
	// List returns at most limit messages of a ticket in the order createdAt,
	// then id, after the cursor. A nil cursor starts at the oldest message.
	List(ctx context.Context, ticketID string, after *Cursor, limit int) ([]domain.TicketMessage, error)
	// ThreadHeaders returns the Message-ID header values of the messages of a
	// ticket that have one, in time order.
	ThreadHeaders(ctx context.Context, ticketID string) ([]domain.ThreadHeader, error)

	// SetLockTimeout sets lock_timeout for the transaction in the context.
	SetLockTimeout(ctx context.Context, d time.Duration) error
	// LockTimeout tells whether err is a lock timeout.
	LockTimeout(err error) bool
	// ReserveKey adds the key row of a principal. It replaces a key row that is
	// older than 24 hours. It returns false if a current key row exists.
	ReserveKey(ctx context.Context, principal, key string, hash []byte, replyID string, now time.Time) (bool, error)
	// GetKey returns the key row, or ErrNotFound.
	GetKey(ctx context.Context, principal, key string) (KeyRow, error)
	// DeleteKeysBefore deletes the key rows that are older than t and returns
	// their number.
	DeleteKeysBefore(ctx context.Context, t time.Time) (int64, error)

	// Claim takes at most limit due replies (pending or accepted) with a lease:
	// it sets next_attempt_at to now plus the lease and counts one more attempt.
	// It runs in its own transaction.
	Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]domain.TicketMessage, error)
	// UpdateDelivery writes the delivery state of a reply.
	UpdateDelivery(ctx context.Context, id string, u Update) error
	// Release gives a claimed reply back: it is due at once and the attempt does
	// not count.
	Release(ctx context.Context, id string, now time.Time) error

	// Unavailable tells whether err means that the store cannot serve requests
	// now.
	Unavailable(err error) bool
}

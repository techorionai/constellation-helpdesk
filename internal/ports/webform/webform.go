// Package webform is the port of the store for the web form path: the customer
// insert and the counts of the limits. The customers, the tickets, and the
// messages use their own ports.
package webform

import (
	"context"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// ErrUnavailable means that the store cannot serve requests.
var ErrUnavailable = errors.New("the store is not available")

// Store is the store of the web form path. Each method joins the transaction in
// the context.
type Store interface {
	// InsertCustomerIfAbsent adds a customer unless the email key exists. It
	// returns true if it added the customer.
	InsertCustomerIfAbsent(ctx context.Context, c domain.Customer) (bool, error)
	// CountCustomerTickets counts the tickets of the channel web of the customer
	// that were made at or after since.
	CountCustomerTickets(ctx context.Context, customerID string, since time.Time) (int, error)
	// LockGlobal takes the transaction lock of the global limit. It waits until
	// the lock is free. The lock ends with the transaction.
	LockGlobal(ctx context.Context) error
	// CountTickets counts the tickets of the channel web that were made at or
	// after since.
	CountTickets(ctx context.Context, since time.Time) (int, error)
	// Unavailable tells whether err means that the store cannot serve requests.
	Unavailable(err error) bool
}

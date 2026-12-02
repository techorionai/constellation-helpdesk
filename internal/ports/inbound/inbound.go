// Package inbound is the port of the store for the inbound email path: the
// processed log, the thread lookups, and the counts of the limits. The
// customers, the tickets, and the messages use their own ports.
package inbound

import (
	"context"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// ErrUnavailable means that the store cannot serve requests.
var ErrUnavailable = errors.New("the store is not available")

// Entry is a row of the processed log (plan 033 D3).
type Entry struct {
	InboundMessageID string
	EventID          string
	Outcome          string
	// TicketID and MessageID are empty for an outcome with no ticket.
	TicketID    string
	MessageID   string
	ProcessedAt time.Time
}

// Store is the store of the inbound email path. Each method joins the
// transaction in the context.
type Store interface {
	// Processed tells whether the log has a row for the inbound message.
	Processed(ctx context.Context, inboundMessageID string) (bool, error)
	// Record adds a row to the log. It returns false if a row exists. The
	// existing row is from a commit of another call, so the message is done.
	Record(ctx context.Context, e Entry) (bool, error)
	// InsertCustomerIfAbsent adds a customer unless the email key exists. It
	// returns true if it added the customer.
	InsertCustomerIfAbsent(ctx context.Context, c domain.Customer) (bool, error)
	// HeaderKnown tells whether a customer message of the customer has the header
	// value.
	HeaderKnown(ctx context.Context, customerID, header string) (bool, error)
	// TicketByHeader returns the newest ticket of the customer that has a message
	// with the header value.
	TicketByHeader(ctx context.Context, customerID, header string) (string, bool, error)
	// TicketByNumber returns the ticket of the customer with the number.
	TicketByNumber(ctx context.Context, customerID string, number int64) (string, bool, error)
	// CountEmailTickets counts the tickets of the channel email of the customer
	// that were made at or after since. If verifiedOnly is true, it counts only the
	// tickets whose first message has sender_verified true.
	CountEmailTickets(ctx context.Context, customerID string, since time.Time, verifiedOnly bool) (int, error)
	// LockUnverified takes the transaction lock of the unverified limit. It
	// waits until the lock is free. The lock ends with the transaction.
	LockUnverified(ctx context.Context) error
	// CountUnverifiedTickets counts the tickets of the channel email, made at or
	// after since, whose first message has sender_verified false.
	CountUnverifiedTickets(ctx context.Context, since time.Time) (int, error)
	// Unavailable tells whether err means that the store cannot serve requests.
	Unavailable(err error) bool
}

package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inbound"
)

// unverifiedLockKey is the key of the advisory lock that makes the count of the
// unverified limit one-after-the-other for all instances (plan 033 D11). The
// value is a fixed number that no other lock of the service uses.
const unverifiedLockKey int64 = 0x68656c70_30333301

// Inbound is the PostgreSQL store of the inbound email path.
type Inbound struct {
	pool *pgxpool.Pool
}

var _ inbound.Store = (*Inbound)(nil)

// NewInbound makes the store.
func NewInbound(pool *pgxpool.Pool) *Inbound { return &Inbound{pool: pool} }

func wrapInbound(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, inbound.ErrUnavailable, err)
}

// Unavailable tells whether err means that the store cannot serve requests.
func (r *Inbound) Unavailable(err error) bool { return unavailable(err) }

// Processed tells whether the log has a row for the inbound message.
func (r *Inbound) Processed(ctx context.Context, id string) (bool, error) {
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT count(*) FROM inbound_emails WHERE inbound_message_id = $1`, id).Scan(&n)
	return n > 0, wrapInbound("read the processed log", err)
}

// Record adds a row to the log. It returns false if a row exists.
func (r *Inbound) Record(ctx context.Context, e inbound.Entry) (bool, error) {
	tag, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		INSERT INTO inbound_emails (inbound_message_id, event_id, outcome, ticket_id, message_id, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (inbound_message_id) DO NOTHING`,
		e.InboundMessageID, e.EventID, e.Outcome, nullable(e.TicketID), nullable(e.MessageID), e.ProcessedAt)
	if err != nil {
		return false, wrapInbound("write the processed log", err)
	}
	return tag.RowsAffected() == 1, nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// InsertCustomerIfAbsent adds a customer unless the email key exists. A unique
// violation would abort the transaction, so the insert skips the conflict.
func (r *Inbound) InsertCustomerIfAbsent(ctx context.Context, c domain.Customer) (bool, error) {
	ok, err := insertCustomerIfAbsent(ctx, r.pool, c)
	return ok, wrapInbound("insert customer", err)
}

// insertCustomerIfAbsent adds a customer unless the email key exists. It
// returns true if it added the customer.
func insertCustomerIfAbsent(ctx context.Context, pool *pgxpool.Pool, c domain.Customer) (bool, error) {
	tag, err := clientpg.Conn(ctx, pool).Exec(ctx, `
		INSERT INTO customers (id, name, email, email_lower, phone, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (email_lower) DO NOTHING`,
		c.ID, c.Name, c.Email, domain.EmailKey(c.Email), c.Phone, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// headerForms returns the forms of a normalized Message-ID value that a stored
// value can have: with and without angle brackets.
func headerForms(normalized string) (string, string) { return normalized, "<" + normalized + ">" }

// HeaderKnown tells whether a customer message of the customer has the header
// value.
func (r *Inbound) HeaderKnown(ctx context.Context, customerID, header string) (bool, error) {
	plain, angled := headerForms(domain.NormalizeMessageID(header))
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx, `
		SELECT count(*) FROM ticket_messages
		WHERE kind = 'customer_email' AND customer_id = $1 AND message_id_header IN ($2, $3)`,
		customerID, plain, angled).Scan(&n)
	return n > 0, wrapInbound("check for a duplicate message", err)
}

// TicketByHeader returns the newest ticket of the customer that has a message
// with the header value.
func (r *Inbound) TicketByHeader(ctx context.Context, customerID, header string) (string, bool, error) {
	plain, angled := headerForms(domain.NormalizeMessageID(header))
	var id string
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx, `
		SELECT t.id FROM tickets t
		WHERE t.customer_id = $1
		  AND EXISTS (SELECT 1 FROM ticket_messages m WHERE m.ticket_id = t.id AND m.message_id_header IN ($2, $3))
		ORDER BY t.created_at DESC, t.id DESC LIMIT 1`, customerID, plain, angled).Scan(&id)
	switch {
	case err == nil:
		return id, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return "", false, nil
	default:
		return "", false, wrapInbound("find the ticket by header", err)
	}
}

// TicketByNumber returns the ticket of the customer with the number.
func (r *Inbound) TicketByNumber(ctx context.Context, customerID string, number int64) (string, bool, error) {
	var id string
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT id FROM tickets WHERE customer_id = $1 AND number = $2`, customerID, number).Scan(&id)
	switch {
	case err == nil:
		return id, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return "", false, nil
	default:
		return "", false, wrapInbound("find the ticket by number", err)
	}
}

// CountEmailTickets counts the tickets of the channel email of the customer
// that were made at or after since. If verifiedOnly is true, it counts only the
// tickets whose first message has sender_verified true.
func (r *Inbound) CountEmailTickets(ctx context.Context, customerID string, since time.Time, verifiedOnly bool) (int, error) {
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx, `
		SELECT count(*) FROM tickets t
		WHERE t.customer_id = $1 AND t.channel = 'email' AND t.created_at >= $2
		AND (NOT $3 OR EXISTS (
			SELECT 1 FROM (
				SELECT sender_verified FROM ticket_messages WHERE ticket_id = t.id ORDER BY created_at, id LIMIT 1
			) fm WHERE fm.sender_verified = true))`,
		customerID, since, verifiedOnly).Scan(&n)
	return n, wrapInbound("count the tickets of the sender", err)
}

// LockUnverified takes the transaction lock of the unverified limit.
func (r *Inbound) LockUnverified(ctx context.Context) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, unverifiedLockKey)
	return wrapInbound("take the unverified limit lock", err)
}

// CountUnverifiedTickets counts the tickets of the channel email, made at or
// after since, whose first message has sender_verified false.
func (r *Inbound) CountUnverifiedTickets(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx, `
		SELECT count(*) FROM tickets t
		JOIN LATERAL (
			SELECT sender_verified FROM ticket_messages WHERE ticket_id = t.id ORDER BY created_at, id LIMIT 1
		) fm ON true
		WHERE t.channel = 'email' AND t.created_at >= $1 AND fm.sender_verified = false`, since).Scan(&n)
	return n, wrapInbound("count the unverified tickets", err)
}

package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/webform"
)

// webFormLockKey is the key of the advisory lock of the global limit of the web
// form (plan 014 D5). The value is a fixed number that no other lock of the
// service uses.
const webFormLockKey int64 = 0x68656c70_30313401

// WebForm is the PostgreSQL store of the web form path.
type WebForm struct {
	pool *pgxpool.Pool
}

var _ webform.Store = (*WebForm)(nil)

// NewWebForm makes the store.
func NewWebForm(pool *pgxpool.Pool) *WebForm { return &WebForm{pool: pool} }

func wrapWebForm(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, webform.ErrUnavailable, err)
}

// Unavailable tells whether err means that the store cannot serve requests.
func (r *WebForm) Unavailable(err error) bool { return unavailable(err) }

// InsertCustomerIfAbsent adds a customer unless the email key exists.
func (r *WebForm) InsertCustomerIfAbsent(ctx context.Context, c domain.Customer) (bool, error) {
	ok, err := insertCustomerIfAbsent(ctx, r.pool, c)
	return ok, wrapWebForm("insert customer", err)
}

// CountCustomerTickets counts the web tickets of the customer since a time.
func (r *WebForm) CountCustomerTickets(ctx context.Context, customerID string, since time.Time) (int, error) {
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT count(*) FROM tickets WHERE customer_id = $1 AND channel = 'web' AND created_at >= $2`,
		customerID, since).Scan(&n)
	return n, wrapWebForm("count the web tickets of the customer", err)
}

// LockGlobal takes the transaction lock of the global limit.
func (r *WebForm) LockGlobal(ctx context.Context) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, webFormLockKey)
	return wrapWebForm("take the web form limit lock", err)
}

// CountTickets counts the web tickets since a time.
func (r *WebForm) CountTickets(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT count(*) FROM tickets WHERE channel = 'web' AND created_at >= $1`, since).Scan(&n)
	return n, wrapWebForm("count the web tickets", err)
}

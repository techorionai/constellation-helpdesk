// Package postgres is the PostgreSQL adapter of the customer store.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

// uniqueViolation is the PostgreSQL error code of a unique index violation.
const uniqueViolation = "23505"

// emailIndex is the name of the unique index of the email in lower case.
const emailIndex = "customers_email_lower_key"

// Customers is the PostgreSQL repository of the customers.
type Customers struct {
	pool *pgxpool.Pool
}

var _ customers.Repository = (*Customers)(nil)

// New makes the repository.
func New(pool *pgxpool.Pool) *Customers { return &Customers{pool: pool} }

// unavailableCode tells whether a PostgreSQL error code means that the store
// cannot serve requests now. The classes are 08 (connection exception), 53
// (insufficient resources), and 57P (operator intervention: shutdown, crash
// shutdown, cannot connect now).
func unavailableCode(code string) bool {
	return strings.HasPrefix(code, "08") || strings.HasPrefix(code, "53") ||
		code == "57P01" || code == "57P02" || code == "57P03"
}

// unavailable tells whether err means that the store cannot serve requests. An
// error with a PostgreSQL error code is unavailable only for a code of class
// 08, class 53, or 57P01 to 57P03. An error with no code is unavailable only
// for a failure of the connection: a closed or refused connection, an end of
// the stream, a connection that the driver closed, or a timeout. A canceled context, a scan error, and each other
// error are not unavailable.
func unavailable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return unavailableCode(pgErr.Code)
	}
	var connErr *pgconn.ConnectError
	var netErr net.Error
	return errors.As(err, &connErr) || errors.As(err, &netErr) ||
		errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, pgconn.ErrConnClosed) ||
		pgconn.Timeout(err)
}

// wrap maps an error of the driver. An unavailable store gives
// customers.ErrUnavailable. Each other error is a failure of the service.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, customers.ErrUnavailable, err)
}

// emailTaken tells whether err is a violation of the unique index of the
// email.
func emailTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == emailIndex
}

// Unavailable tells whether err means that the store cannot serve requests.
// See unavailable for the errors that count.
func (r *Customers) Unavailable(err error) bool { return unavailable(err) }

const columns = `id, name, email, phone, created_at, updated_at`

func scan(row pgx.Row) (domain.Customer, error) {
	var c domain.Customer
	if err := row.Scan(&c.ID, &c.Name, &c.Email, &c.Phone, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return domain.Customer{}, err
	}
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, nil
}

// Insert adds a customer. It joins the transaction in the context.
func (r *Customers) Insert(ctx context.Context, c domain.Customer) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		INSERT INTO customers (id, name, email, email_lower, phone, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		c.ID, c.Name, c.Email, domain.EmailKey(c.Email), c.Phone, c.CreatedAt, c.UpdatedAt)
	switch {
	case err == nil:
		return nil
	case emailTaken(err):
		return customers.ErrEmailTaken
	default:
		return wrap("insert customer", err)
	}
}

// GetForUpdate returns a customer and locks its row.
func (r *Customers) GetForUpdate(ctx context.Context, id string) (domain.Customer, error) {
	c, err := scan(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+columns+` FROM customers WHERE id = $1 FOR UPDATE`, id))
	return result(c, err, "lock customer")
}

// Update writes the changeable fields of a customer.
func (r *Customers) Update(ctx context.Context, c domain.Customer) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE customers SET name = $2, email = $3, email_lower = $4, phone = $5, updated_at = $6
		WHERE id = $1`,
		c.ID, c.Name, c.Email, domain.EmailKey(c.Email), c.Phone, c.UpdatedAt)
	switch {
	case err == nil:
		return nil
	case emailTaken(err):
		return customers.ErrEmailTaken
	default:
		return wrap("update customer", err)
	}
}

// Get returns a customer.
func (r *Customers) Get(ctx context.Context, id string) (domain.Customer, error) {
	c, err := scan(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+columns+` FROM customers WHERE id = $1`, id))
	return result(c, err, "get customer")
}

// FindByEmail returns the customer with the email in lower case.
func (r *Customers) FindByEmail(ctx context.Context, emailLower string) (domain.Customer, error) {
	c, err := scan(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+columns+` FROM customers WHERE email_lower = $1`, emailLower))
	return result(c, err, "find customer by email")
}

// List returns a page of customers, newest first.
func (r *Customers) List(ctx context.Context, after *customers.Cursor, limit int) ([]domain.Customer, error) {
	var (
		rows pgx.Rows
		err  error
	)
	conn := clientpg.Conn(ctx, r.pool)
	if after == nil {
		rows, err = conn.Query(ctx,
			`SELECT `+columns+` FROM customers ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	} else {
		rows, err = conn.Query(ctx,
			`SELECT `+columns+` FROM customers WHERE (created_at, id) < ($1, $2)
			 ORDER BY created_at DESC, id DESC LIMIT $3`, after.CreatedAt.UTC().Truncate(time.Microsecond), after.ID, limit)
	}
	if err != nil {
		return nil, wrap("list customers", err)
	}
	defer rows.Close()
	out := []domain.Customer{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, wrap("scan customer", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("list customers", err)
	}
	return out, nil
}

func result(c domain.Customer, err error, op string) (domain.Customer, error) {
	switch {
	case err == nil:
		return c, nil
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Customer{}, customers.ErrNotFound
	default:
		return domain.Customer{}, wrap(op, err)
	}
}

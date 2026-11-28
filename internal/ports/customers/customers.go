// Package customers is the port of the customer store.
package customers

import (
	"context"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Errors of the store.
var (
	// ErrNotFound means that the customer does not exist.
	ErrNotFound = errors.New("customer not found")
	// ErrEmailTaken means that another customer has the email address, with no
	// case.
	ErrEmailTaken = errors.New("the email address is taken")
	// ErrUnavailable means that the store did not answer.
	ErrUnavailable = errors.New("the store is not available")
)

// Cursor is the position after the last customer of a page.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// Repository stores the customers. A method that changes data joins the
// transaction in the context. The caller starts the transaction and commits it.
type Repository interface {
	// Insert adds a customer. It returns ErrEmailTaken if the email is taken.
	Insert(ctx context.Context, c domain.Customer) error
	// GetForUpdate returns a customer and locks its row in the transaction. It
	// returns ErrNotFound if the customer does not exist.
	GetForUpdate(ctx context.Context, id string) (domain.Customer, error)
	// Update writes the fields name, email, phone, and updated_at of a
	// customer. It returns ErrEmailTaken if the email is taken.
	Update(ctx context.Context, c domain.Customer) error
	// Get returns a customer, or ErrNotFound.
	Get(ctx context.Context, id string) (domain.Customer, error)
	// FindByEmail returns the customer with the email in lower case, or
	// ErrNotFound.
	FindByEmail(ctx context.Context, emailLower string) (domain.Customer, error)
	// List returns at most limit customers, newest first, after the cursor. A
	// nil cursor starts at the newest customer.
	List(ctx context.Context, after *Cursor, limit int) ([]domain.Customer, error)
	// Unavailable tells whether err means that the store cannot serve requests
	// now. It covers the errors of the transaction begin and commit.
	Unavailable(err error) bool
}

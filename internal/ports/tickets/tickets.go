// Package tickets is the port of the ticket store.
package tickets

import (
	"context"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Errors of the store.
var (
	// ErrNotFound means that the ticket does not exist.
	ErrNotFound = errors.New("ticket not found")
	// ErrCustomerUnknown means that the customer of the ticket does not exist.
	ErrCustomerUnknown = errors.New("the customer does not exist")
	// ErrTeamUnknown means that the team of an assignment does not exist.
	ErrTeamUnknown = errors.New("the team does not exist")
	// ErrUnavailable means that the store did not answer.
	ErrUnavailable = errors.New("the store is not available")
)

// Cursor is the position after the last ticket of a page.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// Filter limits a list. An empty value is no filter. The filters combine with
// AND.
type Filter struct {
	Status     domain.TicketStatus
	Priority   domain.TicketPriority
	CustomerID string
	// SlaBreached is nil for no filter. True returns the tickets with a breached
	// SLA target. False returns the tickets with no breached target.
	SlaBreached *bool
	// TeamID limits the list to the tickets of this team.
	TeamID string
	// AssigneeID limits the list to the tickets of this assignee. Unassigned
	// limits the list to the tickets with no assignee. They are not both set.
	AssigneeID string
	Unassigned bool
}

// Repository stores the tickets. A method that changes data joins the
// transaction in the context. The caller starts the transaction and commits it.
type Repository interface {
	// Insert adds a ticket and returns its number. It returns
	// ErrCustomerUnknown if the customer does not exist.
	Insert(ctx context.Context, t domain.Ticket) (int64, error)
	// GetForUpdate returns a ticket and locks its row in the transaction. It
	// returns ErrNotFound if the ticket does not exist.
	GetForUpdate(ctx context.Context, id string) (domain.Ticket, error)
	// Update writes the fields subject, description, status, priority, and
	// updated_at of a ticket, and its SLA state.
	Update(ctx context.Context, t domain.Ticket) error
	// UpdateSla writes the SLA state of a ticket only. It does not change
	// updated_at.
	UpdateSla(ctx context.Context, t domain.Ticket) error
	// UpdateAssignment writes the assignment of a ticket. A nil assignment clears
	// it. It does not change updated_at. It returns ErrTeamUnknown if the team
	// does not exist.
	UpdateAssignment(ctx context.Context, id string, a *domain.Assignment) error
	// Get returns a ticket, or ErrNotFound.
	Get(ctx context.Context, id string) (domain.Ticket, error)
	// List returns at most limit tickets that match the filter, newest first,
	// after the cursor. A nil cursor starts at the newest ticket.
	List(ctx context.Context, f Filter, after *Cursor, limit int) ([]domain.Ticket, error)
	// Unavailable tells whether err means that the store cannot serve requests
	// now. It covers the errors of the transaction begin and commit.
	Unavailable(err error) bool
}

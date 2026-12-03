// Package sla is the port of the store of the SLA policies and of the claim of
// the SLA targets that are due.
package sla

import (
	"context"
	"errors"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Errors of the store.
var (
	// ErrNotFound means that the policy does not exist.
	ErrNotFound = errors.New("SLA policy not found")
	// ErrUnavailable means that the store did not answer.
	ErrUnavailable = errors.New("the store is not available")
)

// Due is a target that the claim marked as breached.
type Due struct {
	TicketID string
	Number   int64
	Priority domain.TicketPriority
	Target   domain.SlaTarget
	// DueAt is the time when the target was due.
	DueAt time.Time
}

// Store stores the SLA policies and finds the targets that are due. A method
// joins the transaction in the context, if there is one. The caller starts the
// transaction and commits it.
type Store interface {
	// List returns the 4 policies in the order urgent, high, normal, low.
	List(ctx context.Context) ([]domain.SlaPolicy, error)
	// Get returns the policy of a priority, or ErrNotFound.
	Get(ctx context.Context, priority domain.TicketPriority) (domain.SlaPolicy, error)
	// GetForUpdate returns the policy of a priority and locks its row in the
	// transaction. It returns ErrNotFound if the priority has no policy.
	GetForUpdate(ctx context.Context, priority domain.TicketPriority) (domain.SlaPolicy, error)
	// Update writes the targets and the time of a policy.
	Update(ctx context.Context, p domain.SlaPolicy) error
	// ClaimDue marks at most limit due targets as breached at the time now, and
	// returns them. It skips the rows that another transaction locks. It needs
	// a transaction in the context. The caller writes the events in the same
	// transaction.
	ClaimDue(ctx context.Context, now time.Time, limit int) ([]Due, error)
	// Unavailable tells whether err means that the store cannot serve requests
	// now.
	Unavailable(err error) bool
}

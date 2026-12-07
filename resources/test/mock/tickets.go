package mock

import (
	"context"
	"sync"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

var _ tickets.Repository = (*Tickets)(nil)

// Tickets is a mock of the ticket store. Each method calls its function. A
// method with no function returns no value and no error.
type Tickets struct {
	InsertFunc           func(ctx context.Context, t domain.Ticket) (int64, error)
	GetForUpdateFunc     func(ctx context.Context, id string) (domain.Ticket, error)
	UpdateFunc           func(ctx context.Context, t domain.Ticket) error
	UpdateSlaFunc        func(ctx context.Context, t domain.Ticket) error
	UpdateAssignmentFunc func(ctx context.Context, id string, a *domain.Assignment) error
	GetFunc              func(ctx context.Context, id string) (domain.Ticket, error)
	ListFunc             func(ctx context.Context, f tickets.Filter, after *tickets.Cursor, limit int) ([]domain.Ticket, error)
	UnavailableMatches   func(err error) bool

	mu       sync.Mutex
	inserted []domain.Ticket
	updated  []domain.Ticket
	slaWrote []domain.Ticket
	assigned []*domain.Assignment
}

// AssignmentUpdated returns the assignments of the UpdateAssignment calls.
func (m *Tickets) AssignmentUpdated() []*domain.Assignment {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*domain.Assignment(nil), m.assigned...)
}

// UpdateAssignment records the assignment and calls UpdateAssignmentFunc.
func (m *Tickets) UpdateAssignment(ctx context.Context, id string, a *domain.Assignment) error {
	m.mu.Lock()
	m.assigned = append(m.assigned, a)
	m.mu.Unlock()
	if m.UpdateAssignmentFunc != nil {
		return m.UpdateAssignmentFunc(ctx, id, a)
	}
	return nil
}

// Inserted returns the tickets of the Insert calls.
func (m *Tickets) Inserted() []domain.Ticket {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Ticket(nil), m.inserted...)
}

// Updated returns the tickets of the Update calls.
func (m *Tickets) Updated() []domain.Ticket {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Ticket(nil), m.updated...)
}

// SlaUpdated returns the tickets of the UpdateSla calls.
func (m *Tickets) SlaUpdated() []domain.Ticket {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Ticket(nil), m.slaWrote...)
}

// Insert records the ticket and calls InsertFunc. Without it, the number is 1.
func (m *Tickets) Insert(ctx context.Context, t domain.Ticket) (int64, error) {
	m.mu.Lock()
	m.inserted = append(m.inserted, t)
	m.mu.Unlock()
	if m.InsertFunc != nil {
		return m.InsertFunc(ctx, t)
	}
	return 1, nil
}

// GetForUpdate calls GetForUpdateFunc.
func (m *Tickets) GetForUpdate(ctx context.Context, id string) (domain.Ticket, error) {
	if m.GetForUpdateFunc != nil {
		return m.GetForUpdateFunc(ctx, id)
	}
	return domain.Ticket{}, tickets.ErrNotFound
}

// Update records the ticket and calls UpdateFunc.
func (m *Tickets) Update(ctx context.Context, t domain.Ticket) error {
	m.mu.Lock()
	m.updated = append(m.updated, t)
	m.mu.Unlock()
	if m.UpdateFunc != nil {
		return m.UpdateFunc(ctx, t)
	}
	return nil
}

// UpdateSla records the ticket and calls UpdateSlaFunc.
func (m *Tickets) UpdateSla(ctx context.Context, t domain.Ticket) error {
	m.mu.Lock()
	m.slaWrote = append(m.slaWrote, t)
	m.mu.Unlock()
	if m.UpdateSlaFunc != nil {
		return m.UpdateSlaFunc(ctx, t)
	}
	return nil
}

// Get calls GetFunc.
func (m *Tickets) Get(ctx context.Context, id string) (domain.Ticket, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, id)
	}
	return domain.Ticket{}, tickets.ErrNotFound
}

// List calls ListFunc.
func (m *Tickets) List(ctx context.Context, f tickets.Filter, after *tickets.Cursor, limit int) ([]domain.Ticket, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, f, after, limit)
	}
	return nil, nil
}

// Unavailable calls UnavailableMatches. Without it, no error is unavailable.
func (m *Tickets) Unavailable(err error) bool {
	if m.UnavailableMatches != nil {
		return m.UnavailableMatches(err)
	}
	return false
}

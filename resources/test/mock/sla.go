package mock

import (
	"context"
	"sync"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
)

var _ sla.Store = (*SLA)(nil)

// SLA is a mock of the SLA store. Each method calls its function. Without a
// function, the policies are the default policies of the service.
type SLA struct {
	ListFunc           func(ctx context.Context) ([]domain.SlaPolicy, error)
	GetFunc            func(ctx context.Context, p domain.TicketPriority) (domain.SlaPolicy, error)
	GetForUpdateFunc   func(ctx context.Context, p domain.TicketPriority) (domain.SlaPolicy, error)
	UpdateFunc         func(ctx context.Context, p domain.SlaPolicy) error
	ClaimDueFunc       func(ctx context.Context, now time.Time, limit int) ([]sla.Due, error)
	UnavailableMatches func(err error) bool

	mu      sync.Mutex
	updated []domain.SlaPolicy
}

// Updated returns the policies of the Update calls.
func (m *SLA) Updated() []domain.SlaPolicy {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.SlaPolicy(nil), m.updated...)
}

func defaultPolicy(p domain.TicketPriority) (domain.SlaPolicy, error) {
	for _, d := range domain.DefaultSlaPolicies(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		if d.Priority == p {
			return d, nil
		}
	}
	return domain.SlaPolicy{}, sla.ErrNotFound
}

// List calls ListFunc. Without it, it returns the default policies.
func (m *SLA) List(ctx context.Context) ([]domain.SlaPolicy, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx)
	}
	return domain.DefaultSlaPolicies(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)), nil
}

// Get calls GetFunc. Without it, it returns the default policy.
func (m *SLA) Get(ctx context.Context, p domain.TicketPriority) (domain.SlaPolicy, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, p)
	}
	return defaultPolicy(p)
}

// GetForUpdate calls GetForUpdateFunc. Without it, it returns the default policy.
func (m *SLA) GetForUpdate(ctx context.Context, p domain.TicketPriority) (domain.SlaPolicy, error) {
	if m.GetForUpdateFunc != nil {
		return m.GetForUpdateFunc(ctx, p)
	}
	return defaultPolicy(p)
}

// Update records the policy and calls UpdateFunc.
func (m *SLA) Update(ctx context.Context, p domain.SlaPolicy) error {
	m.mu.Lock()
	m.updated = append(m.updated, p)
	m.mu.Unlock()
	if m.UpdateFunc != nil {
		return m.UpdateFunc(ctx, p)
	}
	return nil
}

// ClaimDue calls ClaimDueFunc. Without it, it returns no target.
func (m *SLA) ClaimDue(ctx context.Context, now time.Time, limit int) ([]sla.Due, error) {
	if m.ClaimDueFunc != nil {
		return m.ClaimDueFunc(ctx, now, limit)
	}
	return nil, nil
}

// Unavailable calls UnavailableMatches. Without it, no error is unavailable.
func (m *SLA) Unavailable(err error) bool {
	if m.UnavailableMatches != nil {
		return m.UnavailableMatches(err)
	}
	return false
}

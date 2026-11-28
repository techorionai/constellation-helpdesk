// Package mock has the mocks of the ports for unit tests. Integration tests
// do not use it.
package mock

import (
	"context"
	"sync"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

var _ customers.Repository = (*Customers)(nil)

// Customers is a mock of the customer store. Each method calls its function. A
// method with no function returns no value and no error.
type Customers struct {
	InsertFunc         func(ctx context.Context, c domain.Customer) error
	GetForUpdateFunc   func(ctx context.Context, id string) (domain.Customer, error)
	UpdateFunc         func(ctx context.Context, c domain.Customer) error
	GetFunc            func(ctx context.Context, id string) (domain.Customer, error)
	FindByEmailFunc    func(ctx context.Context, emailLower string) (domain.Customer, error)
	ListFunc           func(ctx context.Context, after *customers.Cursor, limit int) ([]domain.Customer, error)
	UnavailableMatches func(err error) bool

	mu       sync.Mutex
	inserted []domain.Customer
	updated  []domain.Customer
}

// Inserted returns the customers of the Insert calls.
func (m *Customers) Inserted() []domain.Customer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Customer(nil), m.inserted...)
}

// Updated returns the customers of the Update calls.
func (m *Customers) Updated() []domain.Customer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Customer(nil), m.updated...)
}

// Insert records the customer and calls InsertFunc.
func (m *Customers) Insert(ctx context.Context, c domain.Customer) error {
	m.mu.Lock()
	m.inserted = append(m.inserted, c)
	m.mu.Unlock()
	if m.InsertFunc != nil {
		return m.InsertFunc(ctx, c)
	}
	return nil
}

// GetForUpdate calls GetForUpdateFunc.
func (m *Customers) GetForUpdate(ctx context.Context, id string) (domain.Customer, error) {
	if m.GetForUpdateFunc != nil {
		return m.GetForUpdateFunc(ctx, id)
	}
	return domain.Customer{}, customers.ErrNotFound
}

// Update records the customer and calls UpdateFunc.
func (m *Customers) Update(ctx context.Context, c domain.Customer) error {
	m.mu.Lock()
	m.updated = append(m.updated, c)
	m.mu.Unlock()
	if m.UpdateFunc != nil {
		return m.UpdateFunc(ctx, c)
	}
	return nil
}

// Get calls GetFunc.
func (m *Customers) Get(ctx context.Context, id string) (domain.Customer, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, id)
	}
	return domain.Customer{}, customers.ErrNotFound
}

// FindByEmail calls FindByEmailFunc.
func (m *Customers) FindByEmail(ctx context.Context, emailLower string) (domain.Customer, error) {
	if m.FindByEmailFunc != nil {
		return m.FindByEmailFunc(ctx, emailLower)
	}
	return domain.Customer{}, customers.ErrNotFound
}

// List calls ListFunc.
func (m *Customers) List(ctx context.Context, after *customers.Cursor, limit int) ([]domain.Customer, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, after, limit)
	}
	return nil, nil
}

// Unavailable calls UnavailableMatches. Without it, no error is unavailable.
func (m *Customers) Unavailable(err error) bool {
	if m.UnavailableMatches != nil {
		return m.UnavailableMatches(err)
	}
	return false
}

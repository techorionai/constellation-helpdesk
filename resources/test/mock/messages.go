package mock

import (
	"context"
	"sync"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/mailer"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
)

var _ messages.Repository = (*Messages)(nil)

// Messages is a mock of the message store. Each method calls its function. A
// method with no function returns no value and no error. The mock keeps the
// messages that Insert and UpdateDelivery write.
type Messages struct {
	InsertFunc         func(ctx context.Context, m domain.TicketMessage) error
	GetFunc            func(ctx context.Context, id string) (domain.TicketMessage, error)
	ListFunc           func(ctx context.Context, ticketID string, after *messages.Cursor, limit int) ([]domain.TicketMessage, error)
	ThreadHeadersFunc  func(ctx context.Context, ticketID string) ([]domain.ThreadHeader, error)
	ReserveKeyFunc     func(ctx context.Context, principal, key string, hash []byte, replyID string, now time.Time) (bool, error)
	GetKeyFunc         func(ctx context.Context, principal, key string) (messages.KeyRow, error)
	ClaimFunc          func(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]domain.TicketMessage, error)
	UpdateDeliveryFunc func(ctx context.Context, id string, u messages.Update) error
	LockTimeoutMatches func(err error) bool
	UnavailableMatches func(err error) bool

	mu       sync.Mutex
	inserted []domain.TicketMessage
	updates  []Update
	released []string
	deleted  []time.Time
}

// Update is a call of UpdateDelivery.
type Update struct {
	ID     string
	Update messages.Update
}

// Inserted returns the messages of the Insert calls.
func (m *Messages) Inserted() []domain.TicketMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.TicketMessage(nil), m.inserted...)
}

// Updates returns the calls of UpdateDelivery.
func (m *Messages) Updates() []Update {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Update(nil), m.updates...)
}

// KeysDeleted returns the times of the DeleteKeysBefore calls.
func (m *Messages) KeysDeleted() []time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]time.Time(nil), m.deleted...)
}

// Released returns the IDs of the Release calls.
func (m *Messages) Released() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.released...)
}

// Insert records the message and calls InsertFunc.
func (m *Messages) Insert(ctx context.Context, msg domain.TicketMessage) error {
	m.mu.Lock()
	m.inserted = append(m.inserted, msg)
	m.mu.Unlock()
	if m.InsertFunc != nil {
		return m.InsertFunc(ctx, msg)
	}
	return nil
}

// Get calls GetFunc.
func (m *Messages) Get(ctx context.Context, id string) (domain.TicketMessage, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, id)
	}
	return domain.TicketMessage{}, messages.ErrNotFound
}

// List calls ListFunc.
func (m *Messages) List(ctx context.Context, ticketID string, after *messages.Cursor, limit int) ([]domain.TicketMessage, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, ticketID, after, limit)
	}
	return nil, nil
}

// ThreadHeaders calls ThreadHeadersFunc.
func (m *Messages) ThreadHeaders(ctx context.Context, ticketID string) ([]domain.ThreadHeader, error) {
	if m.ThreadHeadersFunc != nil {
		return m.ThreadHeadersFunc(ctx, ticketID)
	}
	return nil, nil
}

// SetLockTimeout does nothing.
func (m *Messages) SetLockTimeout(context.Context, time.Duration) error { return nil }

// LockTimeout calls LockTimeoutMatches.
func (m *Messages) LockTimeout(err error) bool {
	return m.LockTimeoutMatches != nil && m.LockTimeoutMatches(err)
}

// ReserveKey calls ReserveKeyFunc. Without it, the key is new.
func (m *Messages) ReserveKey(ctx context.Context, principal, key string, hash []byte, replyID string, now time.Time) (bool, error) {
	if m.ReserveKeyFunc != nil {
		return m.ReserveKeyFunc(ctx, principal, key, hash, replyID, now)
	}
	return true, nil
}

// GetKey calls GetKeyFunc.
func (m *Messages) GetKey(ctx context.Context, principal, key string) (messages.KeyRow, error) {
	if m.GetKeyFunc != nil {
		return m.GetKeyFunc(ctx, principal, key)
	}
	return messages.KeyRow{}, messages.ErrNotFound
}

// DeleteKeysBefore records the time.
func (m *Messages) DeleteKeysBefore(_ context.Context, t time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleted = append(m.deleted, t)
	return 0, nil
}

// Claim calls ClaimFunc.
func (m *Messages) Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]domain.TicketMessage, error) {
	if m.ClaimFunc != nil {
		return m.ClaimFunc(ctx, now, limit, lease)
	}
	return nil, nil
}

// UpdateDelivery records the call and calls UpdateDeliveryFunc.
func (m *Messages) UpdateDelivery(ctx context.Context, id string, u messages.Update) error {
	m.mu.Lock()
	m.updates = append(m.updates, Update{ID: id, Update: u})
	m.mu.Unlock()
	if m.UpdateDeliveryFunc != nil {
		return m.UpdateDeliveryFunc(ctx, id, u)
	}
	return nil
}

// Release records the ID.
func (m *Messages) Release(_ context.Context, id string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.released = append(m.released, id)
	return nil
}

// Unavailable calls UnavailableMatches.
func (m *Messages) Unavailable(err error) bool {
	return m.UnavailableMatches != nil && m.UnavailableMatches(err)
}

var _ mailer.Mailer = (*Mailer)(nil)

// Mailer is a mock of the email service. Each method calls its function.
type Mailer struct {
	SendFunc func(ctx context.Context, r mailer.Request) (domain.EmailMessage, error)
	GetFunc  func(ctx context.Context, id string) (domain.EmailMessage, error)

	mu    sync.Mutex
	sends []mailer.Request
}

// Sends returns the requests of the Send calls.
func (m *Mailer) Sends() []mailer.Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mailer.Request(nil), m.sends...)
}

// Send records the request and calls SendFunc.
func (m *Mailer) Send(ctx context.Context, r mailer.Request) (domain.EmailMessage, error) {
	m.mu.Lock()
	m.sends = append(m.sends, r)
	m.mu.Unlock()
	if m.SendFunc != nil {
		return m.SendFunc(ctx, r)
	}
	return domain.EmailMessage{}, nil
}

// Get calls GetFunc.
func (m *Mailer) Get(ctx context.Context, id string) (domain.EmailMessage, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, id)
	}
	return domain.EmailMessage{}, nil
}

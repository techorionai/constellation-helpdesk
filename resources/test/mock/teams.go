package mock

import (
	"context"
	"sync"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
)

var _ teams.Store = (*Teams)(nil)

// Teams is a mock of the team store. Each method calls its function. A method
// with no function returns no value and no error, except where the comment of the
// method says otherwise.
type Teams struct {
	InsertFunc             func(ctx context.Context, t domain.Team) error
	GetFunc                func(ctx context.Context, id string) (domain.Team, error)
	GetForUpdateFunc       func(ctx context.Context, id string) (domain.Team, error)
	TeamForShareFunc       func(ctx context.Context, id string) (domain.Team, error)
	UpdateFunc             func(ctx context.Context, t domain.Team) error
	DeleteFunc             func(ctx context.Context, id string) error
	ListFunc               func(ctx context.Context, after *teams.Cursor, limit int) ([]domain.Team, error)
	MembersFunc            func(ctx context.Context, teamID string) ([]domain.TeamMember, error)
	MemberFunc             func(ctx context.Context, teamID, principalID string) (domain.TeamMember, error)
	PrincipalTypeFunc      func(ctx context.Context, principalID string) (domain.TeamPrincipalType, bool, error)
	AddMemberFunc          func(ctx context.Context, m domain.TeamMember) error
	RemoveMemberFunc       func(ctx context.Context, teamID, principalID string) error
	MembersForFunc         func(ctx context.Context, principalID, teamID string) ([]domain.TeamMember, error)
	LockTicketsFunc        func(ctx context.Context, teamID string) error
	OpenTicketCountFunc    func(ctx context.Context, teamID string) (int, error)
	ClearClosedTicketsFunc func(ctx context.Context, teamID string) (int, error)
	UnavailableMatches     func(err error) bool

	mu       sync.Mutex
	inserted []domain.Team
	updated  []domain.Team
	deleted  []string
	added    []domain.TeamMember
	removed  []string
}

// Inserted returns the teams of the Insert calls.
func (m *Teams) Inserted() []domain.Team {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Team(nil), m.inserted...)
}

// Updated returns the teams of the Update calls.
func (m *Teams) Updated() []domain.Team {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.Team(nil), m.updated...)
}

// Deleted returns the IDs of the Delete calls.
func (m *Teams) Deleted() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.deleted...)
}

// Added returns the members of the AddMember calls.
func (m *Teams) Added() []domain.TeamMember {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.TeamMember(nil), m.added...)
}

// Removed returns the principal IDs of the RemoveMember calls.
func (m *Teams) Removed() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.removed...)
}

// Insert records the team and calls InsertFunc.
func (m *Teams) Insert(ctx context.Context, t domain.Team) error {
	m.mu.Lock()
	m.inserted = append(m.inserted, t)
	m.mu.Unlock()
	if m.InsertFunc != nil {
		return m.InsertFunc(ctx, t)
	}
	return nil
}

// Get calls GetFunc. Without it, the team does not exist.
func (m *Teams) Get(ctx context.Context, id string) (domain.Team, error) {
	if m.GetFunc != nil {
		return m.GetFunc(ctx, id)
	}
	return domain.Team{}, teams.ErrNotFound
}

// GetForUpdate calls GetForUpdateFunc. Without it, the team does not exist.
func (m *Teams) GetForUpdate(ctx context.Context, id string) (domain.Team, error) {
	if m.GetForUpdateFunc != nil {
		return m.GetForUpdateFunc(ctx, id)
	}
	return domain.Team{}, teams.ErrNotFound
}

// TeamForShare calls TeamForShareFunc. Without it, the team does not exist.
func (m *Teams) TeamForShare(ctx context.Context, id string) (domain.Team, error) {
	if m.TeamForShareFunc != nil {
		return m.TeamForShareFunc(ctx, id)
	}
	return domain.Team{}, teams.ErrNotFound
}

// Update records the team and calls UpdateFunc.
func (m *Teams) Update(ctx context.Context, t domain.Team) error {
	m.mu.Lock()
	m.updated = append(m.updated, t)
	m.mu.Unlock()
	if m.UpdateFunc != nil {
		return m.UpdateFunc(ctx, t)
	}
	return nil
}

// Delete records the ID and calls DeleteFunc.
func (m *Teams) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	m.deleted = append(m.deleted, id)
	m.mu.Unlock()
	if m.DeleteFunc != nil {
		return m.DeleteFunc(ctx, id)
	}
	return nil
}

// List calls ListFunc.
func (m *Teams) List(ctx context.Context, after *teams.Cursor, limit int) ([]domain.Team, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, after, limit)
	}
	return nil, nil
}

// Members calls MembersFunc.
func (m *Teams) Members(ctx context.Context, teamID string) ([]domain.TeamMember, error) {
	if m.MembersFunc != nil {
		return m.MembersFunc(ctx, teamID)
	}
	return nil, nil
}

// Member calls MemberFunc. Without it, the principal is not a member.
func (m *Teams) Member(ctx context.Context, teamID, principalID string) (domain.TeamMember, error) {
	if m.MemberFunc != nil {
		return m.MemberFunc(ctx, teamID, principalID)
	}
	return domain.TeamMember{}, teams.ErrMemberNotFound
}

// PrincipalType calls PrincipalTypeFunc. Without it, the principal is a member
// of no team.
func (m *Teams) PrincipalType(ctx context.Context, principalID string) (domain.TeamPrincipalType, bool, error) {
	if m.PrincipalTypeFunc != nil {
		return m.PrincipalTypeFunc(ctx, principalID)
	}
	return "", false, nil
}

// AddMember records the member and calls AddMemberFunc.
func (m *Teams) AddMember(ctx context.Context, member domain.TeamMember) error {
	m.mu.Lock()
	m.added = append(m.added, member)
	m.mu.Unlock()
	if m.AddMemberFunc != nil {
		return m.AddMemberFunc(ctx, member)
	}
	return nil
}

// RemoveMember records the principal ID and calls RemoveMemberFunc.
func (m *Teams) RemoveMember(ctx context.Context, teamID, principalID string) error {
	m.mu.Lock()
	m.removed = append(m.removed, principalID)
	m.mu.Unlock()
	if m.RemoveMemberFunc != nil {
		return m.RemoveMemberFunc(ctx, teamID, principalID)
	}
	return nil
}

// MembersFor calls MembersForFunc.
func (m *Teams) MembersFor(ctx context.Context, principalID, teamID string) ([]domain.TeamMember, error) {
	if m.MembersForFunc != nil {
		return m.MembersForFunc(ctx, principalID, teamID)
	}
	return nil, nil
}

// LockTickets calls LockTicketsFunc.
func (m *Teams) LockTickets(ctx context.Context, teamID string) error {
	if m.LockTicketsFunc != nil {
		return m.LockTicketsFunc(ctx, teamID)
	}
	return nil
}

// OpenTicketCount calls OpenTicketCountFunc.
func (m *Teams) OpenTicketCount(ctx context.Context, teamID string) (int, error) {
	if m.OpenTicketCountFunc != nil {
		return m.OpenTicketCountFunc(ctx, teamID)
	}
	return 0, nil
}

// ClearClosedTickets calls ClearClosedTicketsFunc.
func (m *Teams) ClearClosedTickets(ctx context.Context, teamID string) (int, error) {
	if m.ClearClosedTicketsFunc != nil {
		return m.ClearClosedTicketsFunc(ctx, teamID)
	}
	return 0, nil
}

// Unavailable calls UnavailableMatches. Without it, no error is unavailable.
func (m *Teams) Unavailable(err error) bool {
	if m.UnavailableMatches != nil {
		return m.UnavailableMatches(err)
	}
	return false
}

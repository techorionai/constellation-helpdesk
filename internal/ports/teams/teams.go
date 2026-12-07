// Package teams is the port of the team store.
package teams

import (
	"context"
	"errors"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Errors of the store.
var (
	// ErrNotFound means that the team does not exist.
	ErrNotFound = errors.New("team not found")
	// ErrNameTaken means that another team has the name. The compare ignores case.
	ErrNameTaken = errors.New("the team name is taken")
	// ErrMemberNotFound means that the principal is not a member of the team.
	ErrMemberNotFound = errors.New("team member not found")
	// ErrUnavailable means that the store did not answer.
	ErrUnavailable = errors.New("the store is not available")
)

// Cursor is the position after the last team of a page. Name is the name of the
// team. The store compares the name in lower case.
type Cursor struct {
	Name string
	ID   string
}

// Store stores the teams and their members. A method that changes data joins the
// transaction in the context. The caller starts the transaction and commits it.
type Store interface {
	// Insert adds a team. It returns ErrNameTaken if the name is taken.
	Insert(ctx context.Context, t domain.Team) error
	// Get returns a team with its member count, or ErrNotFound.
	Get(ctx context.Context, id string) (domain.Team, error)
	// GetForUpdate returns a team with its member count and locks its row in the
	// transaction. It returns ErrNotFound if the team does not exist.
	GetForUpdate(ctx context.Context, id string) (domain.Team, error)
	// Update writes the name, the description, and updated_at of a team. It
	// returns ErrNameTaken if the name is taken.
	Update(ctx context.Context, t domain.Team) error
	// Delete removes a team. The members go with it, and the ticket rows lose the
	// team.
	Delete(ctx context.Context, id string) error
	// List returns at most limit teams in the order of the name in lower case,
	// then the ID, after the cursor. A nil cursor starts at the first team.
	List(ctx context.Context, after *Cursor, limit int) ([]domain.Team, error)
	// Members returns all members of a team in the order added_at, principal_id.
	Members(ctx context.Context, teamID string) ([]domain.TeamMember, error)
	// Member returns one member, or ErrMemberNotFound.
	Member(ctx context.Context, teamID, principalID string) (domain.TeamMember, error)
	// PrincipalType returns the type that the principal has in any team. The
	// second value is false if the principal is a member of no team.
	PrincipalType(ctx context.Context, principalID string) (domain.TeamPrincipalType, bool, error)
	// AddMember adds a member.
	AddMember(ctx context.Context, m domain.TeamMember) error
	// RemoveMember removes a member. It returns ErrMemberNotFound if the principal
	// is not a member.
	RemoveMember(ctx context.Context, teamID, principalID string) error
	// MembersFor returns the first member row of a principal and locks it with
	// FOR SHARE in the transaction. A non-empty teamID limits the row to that
	// team. The order is added_at, team_id. It returns at most one row.
	MembersFor(ctx context.Context, principalID, teamID string) ([]domain.TeamMember, error)
	// TeamForShare reads a team row with FOR SHARE. It returns ErrNotFound if the
	// team does not exist.
	TeamForShare(ctx context.Context, id string) (domain.Team, error)
	// LockTickets locks the tickets of the team with FOR UPDATE in the
	// transaction.
	LockTickets(ctx context.Context, teamID string) error
	// OpenTicketCount returns the number of tickets of the team with a status
	// other than closed.
	OpenTicketCount(ctx context.Context, teamID string) (int, error)
	// ClearClosedTickets removes the assignment of the closed tickets of the
	// team and returns their number. It does not change updated_at.
	ClearClosedTickets(ctx context.Context, teamID string) (int, error)
	// Unavailable tells whether err means that the store cannot serve requests
	// now.
	Unavailable(err error) bool
}

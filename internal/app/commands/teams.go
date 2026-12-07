package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/transaction"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
)

// Actions and target type of the audit entries of a team and of its members.
const (
	ActionTeamCreate       = "helpdesk:team:create"
	ActionTeamUpdate       = "helpdesk:team:update"
	ActionTeamDelete       = "helpdesk:team:delete"
	ActionTeamAddMember    = "helpdesk:team:add_member"
	ActionTeamRemoveMember = "helpdesk:team:remove_member"
	TargetTeam             = "team"
)

// Codes of the Problem of a refused team request.
const (
	CodeTeamNotFound           = "team_not_found"
	CodeTeamNameTaken          = "team_name_taken"
	CodeTeamInUse              = "team_in_use"
	CodeTeamMemberNotFound     = "team_member_not_found"
	CodeTeamMemberLimit        = "team_member_limit"
	CodeTeamMemberTypeConflict = "team_member_type_conflict"
)

var (
	errTeamInUse          = errors.New("the team is in the assignment of an open ticket")
	errMemberLimit        = errors.New("the team has the largest number of members")
	errMemberTypeConflict = errors.New("the principal has another type in a team")
	errTeamMemberNotFound = errors.New("the principal is not a member of the team")
)

// TeamDeps are the dependencies of the team commands.
type TeamDeps struct {
	Teams teams.Store
	// Tx runs a change in a transaction.
	Tx transaction.Transactor
	// Audit writes the audit entries in the transaction of the context.
	Audit audit.Writer
	// Refusals writes the audit entries of refused requests. It is required.
	Refusals *Refusals
	// NotifyAudit tells the audit relay that a new entry exists. It runs after
	// the commit. It can be nil.
	NotifyAudit func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
	// NewID makes the ID of a team. A nil value makes a UUIDv7.
	NewID func() (string, error)
}

func (d *TeamDeps) check() error {
	if d.Teams == nil || d.Tx == nil || d.Audit == nil || d.Refusals == nil {
		return errors.New("make the team command: the store, the transactor, the audit writer, and the refusals writer are required")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.NotifyAudit == nil {
		d.NotifyAudit = func() {}
	}
	if d.NewID == nil {
		d.NewID = newID
	}
	return nil
}

// teamFailure maps the error of the transaction of a team change. A database
// error gives 503. A rule error of a writer gives a plain error that the server
// maps to 500 internal_error.
func teamFailure(ctx context.Context, d TeamDeps, err error) error {
	if mapped := writeFailure(ctx, d.Log, err); mapped != nil {
		return mapped
	}
	if errors.Is(err, teams.ErrUnavailable) || d.Teams.Unavailable(err) {
		return apperrors.NewUnavailable()
	}
	return fmt.Errorf("team change: %w", err)
}

func teamNotFound() error {
	return apperrors.NewNotFound(CodeTeamNotFound, "The team does not exist.")
}

func teamNameTaken() error {
	return apperrors.NewConflict(CodeTeamNameTaken, "Another team has this name.")
}

// writeTeamAudit writes the audit entry of a successful team change. The details
// have IDs, counts, and field names. They never have the name or the description.
func writeTeamAudit(ctx context.Context, d TeamDeps, action, summary, teamID string, details map[string]any, at time.Time) error {
	if err := d.Audit.Write(ctx, audit.Entry{
		Action:  action,
		Result:  audit.Success,
		Target:  &audit.Target{Type: TargetTeam, ID: teamID},
		Summary: summary,
		Details: withChannel(ctx, details),
		Time:    at,
	}); err != nil {
		return &writeError{what: "audit entry", err: err}
	}
	d.Tx.AfterCommit(ctx, func(context.Context) { d.NotifyAudit() })
	return nil
}

// CreateTeam is the command that creates a team.
type CreateTeam struct {
	Input domain.TeamInput
	// Principal is the caller.
	Principal auth.Principal
}

// CreateTeamHandler runs CreateTeam.
type CreateTeamHandler struct{ d TeamDeps }

// NewCreateTeam makes the handler.
func NewCreateTeam(d TeamDeps) (*CreateTeamHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &CreateTeamHandler{d: d}, nil
}

// Execute checks the input, then stores the team and the audit entry in one
// transaction.
func (h *CreateTeamHandler) Execute(ctx context.Context, cmd CreateTeam) (domain.Team, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTeamCreate, Result: audit.Invalid, Code: code, Summary: "Team create refused",
		})
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Team{}, validationError(errs)
	}
	id, err := h.d.NewID()
	if err != nil {
		return domain.Team{}, fmt.Errorf("make the team ID: %w", err)
	}
	now := timestamp(h.d.Now)
	t := domain.Team{
		ID: id, Name: strings.TrimSpace(cmd.Input.Name), Description: cmd.Input.Description, CreatedAt: now, UpdatedAt: now,
	}
	err = h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := h.d.Teams.Insert(ctx, t); err != nil {
			return err
		}
		return writeTeamAudit(ctx, h.d, ActionTeamCreate, "Team created", t.ID, nil, now)
	}, transaction.Name("create_team"))
	switch {
	case errors.Is(err, teams.ErrNameTaken):
		refuse(CodeTeamNameTaken)
		return domain.Team{}, teamNameTaken()
	case err != nil:
		return domain.Team{}, teamFailure(ctx, h.d, err)
	}
	return t, nil
}

// UpdateTeam is the command that changes a team.
type UpdateTeam struct {
	// ID is the ID of the team, in lower case text form.
	ID    string
	Input domain.TeamUpdateInput
	// Principal is the caller.
	Principal auth.Principal
}

// UpdateTeamHandler runs UpdateTeam.
type UpdateTeamHandler struct{ d TeamDeps }

// NewUpdateTeam makes the handler.
func NewUpdateTeam(d TeamDeps) (*UpdateTeamHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &UpdateTeamHandler{d: d}, nil
}

// Execute checks the input, then changes the team and writes the audit entry in
// one transaction. An update with no real change writes no audit entry (D11).
func (h *UpdateTeamHandler) Execute(ctx context.Context, cmd UpdateTeam) (domain.Team, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTeamUpdate, Result: audit.Invalid, TargetType: TargetTeam, TargetID: cmd.ID,
			Code: code, Summary: "Team update refused",
		})
	}
	if cmd.Input.Empty() {
		refuse(CodeEmptyUpdate)
		return domain.Team{}, apperrors.NewBadRequest(CodeEmptyUpdate, "The request has no field to change.")
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Team{}, validationError(errs)
	}
	var result domain.Team
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := h.d.Teams.GetForUpdate(ctx, cmd.ID)
		if err != nil {
			return err
		}
		changed := current.ChangedFields(cmd.Input)
		if len(changed) == 0 {
			result = current
			return nil
		}
		updated := current.Apply(cmd.Input, timestamp(h.d.Now))
		if err := h.d.Teams.Update(ctx, updated); err != nil {
			return err
		}
		result = updated
		return writeTeamAudit(ctx, h.d, ActionTeamUpdate, "Team updated", updated.ID,
			map[string]any{"changedFields": changed}, updated.UpdatedAt)
	}, transaction.Name("update_team"))
	switch {
	case errors.Is(err, teams.ErrNotFound):
		refuse(CodeTeamNotFound)
		return domain.Team{}, teamNotFound()
	case errors.Is(err, teams.ErrNameTaken):
		refuse(CodeTeamNameTaken)
		return domain.Team{}, teamNameTaken()
	case err != nil:
		return domain.Team{}, teamFailure(ctx, h.d, err)
	}
	return result, nil
}

// DeleteTeam is the command that deletes a team.
type DeleteTeam struct {
	// ID is the ID of the team, in lower case text form.
	ID string
	// Principal is the caller.
	Principal auth.Principal
}

// DeleteTeamHandler runs DeleteTeam.
type DeleteTeamHandler struct{ d TeamDeps }

// NewDeleteTeam makes the handler.
func NewDeleteTeam(d TeamDeps) (*DeleteTeamHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &DeleteTeamHandler{d: d}, nil
}

// Execute locks the tickets of the team, locks the team, refuses the delete if a ticket of the team is not
// closed, clears the assignment of the closed tickets, and deletes the team (D2).
func (h *DeleteTeamHandler) Execute(ctx context.Context, cmd DeleteTeam) error {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTeamDelete, Result: audit.Invalid, TargetType: TargetTeam, TargetID: cmd.ID,
			Code: code, Summary: "Team delete refused",
		})
	}
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		// Lock order: tickets before the team. AssignTicket locks the ticket,
		// then the team. This command uses the same order, so the two never wait
		// for each other in a cycle. A reopen of a closed ticket of the team
		// waits here, and the count below sees the status after the reopen. A
		// ticket that is assigned to the team after this lock needs the team
		// lock, so the count after the team lock sees it.
		if err := h.d.Teams.LockTickets(ctx, cmd.ID); err != nil {
			return err
		}
		team, err := h.d.Teams.GetForUpdate(ctx, cmd.ID)
		if err != nil {
			return err
		}
		open, err := h.d.Teams.OpenTicketCount(ctx, cmd.ID)
		if err != nil {
			return err
		}
		if open > 0 {
			return errTeamInUse
		}
		cleared, err := h.d.Teams.ClearClosedTickets(ctx, cmd.ID)
		if err != nil {
			return err
		}
		if err := h.d.Teams.Delete(ctx, cmd.ID); err != nil {
			return err
		}
		return writeTeamAudit(ctx, h.d, ActionTeamDelete, "Team deleted", cmd.ID,
			map[string]any{"memberCount": team.MemberCount, "closedTicketsCleared": cleared}, timestamp(h.d.Now))
	}, transaction.Name("delete_team"))
	switch {
	case errors.Is(err, teams.ErrNotFound):
		refuse(CodeTeamNotFound)
		return teamNotFound()
	case errors.Is(err, errTeamInUse):
		refuse(CodeTeamInUse)
		return apperrors.NewConflict(CodeTeamInUse, "A ticket of the team is not closed.")
	case err != nil:
		return teamFailure(ctx, h.d, err)
	}
	return nil
}

// AddTeamMember is the command that adds a principal to a team.
type AddTeamMember struct {
	// TeamID and PrincipalID are UUIDs in lower case text form.
	TeamID        string
	PrincipalID   string
	PrincipalType domain.TeamPrincipalType
	// Principal is the caller.
	Principal auth.Principal
}

// AddTeamMemberHandler runs AddTeamMember.
type AddTeamMemberHandler struct{ d TeamDeps }

// NewAddTeamMember makes the handler.
func NewAddTeamMember(d TeamDeps) (*AddTeamMemberHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &AddTeamMemberHandler{d: d}, nil
}

// Execute checks the type, locks the team (D13), and adds the member. A principal
// that is a member already with the same type gives the member and no audit entry.
// A principal has the same type in all teams.
func (h *AddTeamMemberHandler) Execute(ctx context.Context, cmd AddTeamMember) (domain.TeamMember, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTeamAddMember, Result: audit.Invalid, TargetType: TargetTeam, TargetID: cmd.TeamID,
			Code: code, Summary: "Team member add refused",
		})
	}
	if !cmd.PrincipalType.Valid() {
		refuse(domain.CodeValidationFailed)
		return domain.TeamMember{}, validationError([]domain.FieldError{{
			Field: "/principalType", Code: domain.CodeInvalidValue, Message: "The principalType must be user or agent.",
		}})
	}
	var result domain.TeamMember
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		team, err := h.d.Teams.GetForUpdate(ctx, cmd.TeamID)
		if err != nil {
			return err
		}
		existing, err := h.d.Teams.Member(ctx, cmd.TeamID, cmd.PrincipalID)
		switch {
		case err == nil:
			if existing.PrincipalType != cmd.PrincipalType {
				return errMemberTypeConflict
			}
			result = existing
			return nil
		case !errors.Is(err, teams.ErrMemberNotFound):
			return err
		}
		other, has, err := h.d.Teams.PrincipalType(ctx, cmd.PrincipalID)
		if err != nil {
			return err
		}
		if has && other != cmd.PrincipalType {
			return errMemberTypeConflict
		}
		if team.MemberCount >= domain.MaxTeamMembers {
			return errMemberLimit
		}
		member := domain.TeamMember{
			TeamID: cmd.TeamID, PrincipalID: cmd.PrincipalID, PrincipalType: cmd.PrincipalType, AddedAt: timestamp(h.d.Now),
		}
		if err := h.d.Teams.AddMember(ctx, member); err != nil {
			return err
		}
		result = member
		return writeTeamAudit(ctx, h.d, ActionTeamAddMember, "Team member added", cmd.TeamID,
			map[string]any{"teamId": cmd.TeamID, "principalId": cmd.PrincipalID, "principalType": string(cmd.PrincipalType)},
			member.AddedAt)
	}, transaction.Name("add_team_member"))
	switch {
	case errors.Is(err, teams.ErrNotFound):
		refuse(CodeTeamNotFound)
		return domain.TeamMember{}, teamNotFound()
	case errors.Is(err, errMemberLimit):
		refuse(CodeTeamMemberLimit)
		return domain.TeamMember{}, apperrors.NewConflict(CodeTeamMemberLimit, "The team has the largest number of members.")
	case errors.Is(err, errMemberTypeConflict):
		refuse(CodeTeamMemberTypeConflict)
		return domain.TeamMember{}, apperrors.NewConflict(CodeTeamMemberTypeConflict, "The principal has another type in a team.")
	case err != nil:
		return domain.TeamMember{}, teamFailure(ctx, h.d, err)
	}
	return result, nil
}

// RemoveTeamMember is the command that removes a principal from a team.
type RemoveTeamMember struct {
	TeamID      string
	PrincipalID string
	// Principal is the caller.
	Principal auth.Principal
}

// RemoveTeamMemberHandler runs RemoveTeamMember.
type RemoveTeamMemberHandler struct{ d TeamDeps }

// NewRemoveTeamMember makes the handler.
func NewRemoveTeamMember(d TeamDeps) (*RemoveTeamMemberHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &RemoveTeamMemberHandler{d: d}, nil
}

// Execute locks the team (D13) and removes the member. The open tickets of the
// member keep their assignee.
func (h *RemoveTeamMemberHandler) Execute(ctx context.Context, cmd RemoveTeamMember) error {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTeamRemoveMember, Result: audit.Invalid, TargetType: TargetTeam, TargetID: cmd.TeamID,
			Code: code, Summary: "Team member remove refused",
		})
	}
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := h.d.Teams.GetForUpdate(ctx, cmd.TeamID); err != nil {
			return err
		}
		if err := h.d.Teams.RemoveMember(ctx, cmd.TeamID, cmd.PrincipalID); err != nil {
			if errors.Is(err, teams.ErrMemberNotFound) {
				return errTeamMemberNotFound
			}
			return err
		}
		return writeTeamAudit(ctx, h.d, ActionTeamRemoveMember, "Team member removed", cmd.TeamID,
			map[string]any{"teamId": cmd.TeamID, "principalId": cmd.PrincipalID}, timestamp(h.d.Now))
	}, transaction.Name("remove_team_member"))
	switch {
	case errors.Is(err, teams.ErrNotFound):
		refuse(CodeTeamNotFound)
		return teamNotFound()
	case errors.Is(err, errTeamMemberNotFound):
		refuse(CodeTeamMemberNotFound)
		return apperrors.NewNotFound(CodeTeamMemberNotFound, "The principal is not a member of the team.")
	case err != nil:
		return teamFailure(ctx, h.d, err)
	}
	return nil
}

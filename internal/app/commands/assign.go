package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/outbox"
	"github.com/techorionai/constellation-platform-go/transaction"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// ActionTicketAssign is the action of the audit entry of an assignment.
const ActionTicketAssign = "helpdesk:ticket:assign"

// Codes of the 422 Problem of a refused assignment.
const (
	CodeTeamUnknown       = "team_unknown"
	CodeAssigneeNotMember = "assignee_not_member"
)

var (
	errAssignClosed    = errors.New("the ticket is closed")
	errAssignTeam      = errors.New("the team does not exist")
	errAssignNotMember = errors.New("the assignee is not a member")
)

// AssignDeps are the dependencies of the assignment command.
type AssignDeps struct {
	Repo  tickets.Repository
	Teams teams.Store
	// Tx runs a change in a transaction.
	Tx transaction.Transactor
	// Events writes the events in the transaction of the context.
	Events outbox.Writer
	// Audit writes the audit entries in the transaction of the context.
	Audit audit.Writer
	// Refusals writes the audit entries of refused requests. It is required.
	Refusals *Refusals
	// NotifyEvents and NotifyAudit run after the commit. They can be nil.
	NotifyEvents func()
	NotifyAudit  func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
}

func (d *AssignDeps) check() error {
	if d.Repo == nil || d.Teams == nil || d.Tx == nil || d.Events == nil || d.Audit == nil || d.Refusals == nil {
		return errors.New("make the assign command: the ticket store, the team store, the transactor, the event writer, the audit writer, and the refusals writer are required")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.NotifyEvents == nil {
		d.NotifyEvents = func() {}
	}
	if d.NotifyAudit == nil {
		d.NotifyAudit = func() {}
	}
	return nil
}

// AssignTicket is the command that replaces the assignment of a ticket.
type AssignTicket struct {
	// ID is the ID of the ticket, in lower case text form.
	ID    string
	Input domain.AssignmentInput
	// Principal is the caller.
	Principal auth.Principal
}

// AssignTicketHandler runs AssignTicket.
type AssignTicketHandler struct {
	d        AssignDeps
	assigned metric.Int64Counter
}

// NewAssignTicket makes the handler.
func NewAssignTicket(d AssignDeps) (*AssignTicketHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	assigned, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.tickets.assigned",
		metric.WithUnit("{ticket}"),
		metric.WithDescription("Changes of the assignment of a ticket."))
	if err != nil {
		return nil, fmt.Errorf("make the assigned counter: %w", err)
	}
	return &AssignTicketHandler{d: d, assigned: assigned}, nil
}

func assignmentOf(t domain.Ticket) domain.Assignment {
	if t.Assignment == nil {
		return domain.Assignment{}
	}
	return *t.Assignment
}

func assignmentDetails(data domain.TicketAssignedData) map[string]any {
	out := map[string]any{}
	for k, v := range map[string]string{
		"teamId": data.TeamID, "assigneeId": data.AssigneeID,
		"previousTeamId": data.PreviousTeamID, "previousAssigneeId": data.PreviousAssigneeID,
	} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

// Execute runs the checks of the contract in this order, in one transaction:
// the ticket exists, the status is not closed, the request has a real change, the
// team exists, and the assignee is a member (D3). Then it writes the assignment,
// the event, and the audit entry. It does not change updated_at (D4).
func (h *AssignTicketHandler) Execute(ctx context.Context, cmd AssignTicket) (domain.Ticket, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTicketAssign, Result: audit.Invalid, TargetType: TargetTicket, TargetID: cmd.ID,
			Code: code, Summary: "Ticket assignment refused",
		})
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Ticket{}, validationError(errs)
	}
	assigneeID := cmd.Input.AssigneeID
	if assigneeID == domain.AssigneeMe {
		assigneeID = cmd.Principal.ID
	}
	teamID := cmd.Input.TeamID
	var (
		result domain.Ticket
		data   domain.TicketAssignedData
		wrote  bool
	)
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		wrote = false
		current, err := h.d.Repo.GetForUpdate(ctx, cmd.ID)
		if err != nil {
			return err
		}
		if current.Status == domain.StatusClosed {
			return errAssignClosed
		}
		before := assignmentOf(current)
		if before.TeamID == teamID && before.AssigneeID == assigneeID {
			result = current
			return nil
		}
		if teamID != "" {
			if _, err := h.d.Teams.TeamForShare(ctx, teamID); err != nil {
				if errors.Is(err, teams.ErrNotFound) {
					return errAssignTeam
				}
				return err
			}
		}
		var next *domain.Assignment
		if teamID != "" || assigneeID != "" {
			next = &domain.Assignment{TeamID: teamID, AssignedAt: timestamp(h.d.Now)}
		}
		if assigneeID != "" {
			// A principal that is not a UUID, for example the client ID of a
			// service, is never a member.
			if !domain.IsUUID(assigneeID) {
				return errAssignNotMember
			}
			rows, err := h.d.Teams.MembersFor(ctx, assigneeID, teamID)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return errAssignNotMember
			}
			next.AssigneeID, next.AssigneeType = assigneeID, rows[0].PrincipalType
		}
		if err := h.d.Repo.UpdateAssignment(ctx, current.ID, next); err != nil {
			if errors.Is(err, tickets.ErrTeamUnknown) {
				return errAssignTeam
			}
			return err
		}
		data = domain.TicketAssignedData{
			TicketID: current.ID, Number: current.Number, PreviousTeamID: before.TeamID, PreviousAssigneeID: before.AssigneeID,
		}
		at := time.Time{}
		if next != nil {
			data.TeamID, data.AssigneeID, data.AssigneeType = next.TeamID, next.AssigneeID, next.AssigneeType
			at = next.AssignedAt
		} else {
			at = timestamp(h.d.Now)
		}
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventTicketAssigned,
			Subject: domain.TicketSubject(current.ID),
			Data:    data,
			Actor:   outbox.ActorFromPrincipal(cmd.Principal),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionTicketAssign,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetTicket, ID: current.ID},
			Summary: "Ticket assigned",
			Details: withChannel(ctx, assignmentDetails(data)),
			Time:    at,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
		})
		current.Assignment = next
		result, wrote = current, true
		return nil
	}, transaction.Name("assign_ticket"))
	switch {
	case errors.Is(err, tickets.ErrNotFound):
		refuse(CodeTicketNotFound)
		return domain.Ticket{}, ticketNotFound()
	case errors.Is(err, errAssignClosed):
		refuse(CodeTicketClosed)
		return domain.Ticket{}, apperrors.NewConflict(CodeTicketClosed, "The ticket is closed.")
	case errors.Is(err, errAssignTeam):
		refuse(CodeTeamUnknown)
		return domain.Ticket{}, &apperrors.ValidationError{
			Code:   CodeTeamUnknown,
			Fields: []apperrors.FieldError{{Field: "/teamId", Code: CodeTeamUnknown, Message: "The team does not exist."}},
		}
	case errors.Is(err, errAssignNotMember):
		refuse(CodeAssigneeNotMember)
		return domain.Ticket{}, &apperrors.ValidationError{
			Code:   CodeAssigneeNotMember,
			Fields: []apperrors.FieldError{{Field: "/assigneeId", Code: CodeAssigneeNotMember, Message: "The assignee is not a member of the team."}},
		}
	case err != nil:
		return domain.Ticket{}, h.failure(ctx, err)
	}
	if wrote {
		outcome := "assigned"
		if result.Assignment == nil {
			outcome = "unassigned"
		}
		h.assigned.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
	}
	return result, nil
}

// failure maps the error of the transaction of an assignment.
func (h *AssignTicketHandler) failure(ctx context.Context, err error) error {
	if mapped := writeFailure(ctx, h.d.Log, err); mapped != nil {
		return mapped
	}
	if errors.Is(err, tickets.ErrUnavailable) || errors.Is(err, teams.ErrUnavailable) || h.d.Repo.Unavailable(err) || h.d.Teams.Unavailable(err) {
		return apperrors.NewUnavailable()
	}
	return fmt.Errorf("ticket assignment: %w", err)
}

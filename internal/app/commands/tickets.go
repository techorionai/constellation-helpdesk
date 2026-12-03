package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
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
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// TicketDeps are the dependencies of the ticket commands. The fields are the
// fields of Deps, with the ticket store in place of the customer store.
type TicketDeps struct {
	Repo tickets.Repository
	// SLA reads the SLA policies. It is required.
	SLA sla.Store
	// ClientID is the client ID of the service. It is the actor of the event
	// helpdesk.sla.breached. It is required.
	ClientID string
	// Tx runs a change in a transaction.
	Tx transaction.Transactor
	// Events writes the events in the transaction of the context.
	Events outbox.Writer
	// Audit writes the audit entries in the transaction of the context.
	Audit audit.Writer
	// Refusals writes the audit entries of refused requests. It is required.
	Refusals *Refusals
	// NotifyEvents tells the event relay that a new event exists. NotifyAudit
	// tells the audit relay that a new entry exists. They run after the commit.
	// They can be nil.
	NotifyEvents func()
	NotifyAudit  func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
	// NewID makes the ID of a ticket. A nil value makes a UUIDv7.
	NewID func() (string, error)
}

// check sets the default values. It returns an error if a required dependency
// is missing.
func (d *TicketDeps) check() error {
	if d.Repo == nil || d.SLA == nil || d.Tx == nil || d.Events == nil || d.Audit == nil || d.Refusals == nil || d.ClientID == "" {
		return errors.New("make the ticket command: the repository, the SLA store, the transactor, the event writer, the audit writer, the refusals writer, and the client ID are required")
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
	if d.NewID == nil {
		d.NewID = newID
	}
	return nil
}

// ticketFailure maps the error of the transaction of a ticket change. A database
// error gives 503. A rule error of a writer gives a plain error that the server
// maps to 500 internal_error.
func ticketFailure(ctx context.Context, d TicketDeps, err error) error {
	if mapped := writeFailure(ctx, d.Log, err); mapped != nil {
		return mapped
	}
	if errors.Is(err, tickets.ErrUnavailable) || errors.Is(err, sla.ErrUnavailable) || d.Repo.Unavailable(err) {
		return apperrors.NewUnavailable()
	}
	return fmt.Errorf("ticket change: %w", err)
}

func ticketNotFound() error {
	return apperrors.NewNotFound(CodeTicketNotFound, "The ticket does not exist.")
}

// CreateTicket is the command that creates a ticket.
type CreateTicket struct {
	Input domain.NewTicketInput
	// Principal is the caller.
	Principal auth.Principal
}

// CreateTicketHandler runs CreateTicket.
type CreateTicketHandler struct {
	d       TicketDeps
	created metric.Int64Counter
}

// NewCreateTicket makes the handler.
func NewCreateTicket(d TicketDeps) (*CreateTicketHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	created, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.tickets.created",
		metric.WithUnit("{ticket}"),
		metric.WithDescription("Tickets that the service created."))
	if err != nil {
		return nil, fmt.Errorf("make the ticket counter: %w", err)
	}
	return &CreateTicketHandler{d: d, created: created}, nil
}

// Execute checks the input, then stores the ticket, the event, and the audit
// entry in one transaction.
func (h *CreateTicketHandler) Execute(ctx context.Context, cmd CreateTicket) (domain.Ticket, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTicketCreate, Result: audit.Invalid, Code: code, Summary: "Ticket create refused",
		})
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Ticket{}, validationError(errs)
	}
	id, err := h.d.NewID()
	if err != nil {
		return domain.Ticket{}, fmt.Errorf("make the ticket ID: %w", err)
	}
	now := timestamp(h.d.Now)
	t := domain.NewTicket(id, cmd.Input, now)
	err = h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		// The policy at the time of the create applies (D3).
		policy, err := policyOf(ctx, h.d.SLA, t.Priority)
		if err != nil {
			return err
		}
		t.StartSla(policy)
		number, err := h.d.Repo.Insert(ctx, t)
		if err != nil {
			return err
		}
		t.Number = number
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventTicketCreated,
			Subject: domain.TicketSubject(t.ID),
			Data: domain.TicketCreatedData{
				TicketID: t.ID, Number: t.Number, Status: t.Status, Priority: t.Priority, CustomerID: t.CustomerID,
			},
			Actor: outbox.ActorFromPrincipal(cmd.Principal),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionTicketCreate,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetTicket, ID: t.ID},
			Summary: "Ticket created",
			Details: withChannel(ctx, nil),
			Time:    now,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
		})
		return nil
	}, transaction.Name("create_ticket"))
	switch {
	case errors.Is(err, tickets.ErrCustomerUnknown):
		refuse(CodeCustomerUnknown)
		return domain.Ticket{}, &apperrors.ValidationError{
			Code: CodeCustomerUnknown,
			Fields: []apperrors.FieldError{{
				Field: "/customerId", Code: CodeCustomerUnknown, Message: "The customer does not exist.",
			}},
		}
	case err != nil:
		return domain.Ticket{}, ticketFailure(ctx, h.d, err)
	}
	h.created.Add(context.WithoutCancel(ctx), 1,
		metric.WithAttributes(attribute.String("priority", string(t.Priority)),
			attribute.String("channel", string(domain.ChannelAPI))))
	return t, nil
}

// UpdateTicket is the command that changes a ticket.
type UpdateTicket struct {
	// ID is the ID of the ticket, in lower case text form.
	ID    string
	Input domain.UpdateTicketInput
	// Principal is the caller.
	Principal auth.Principal
}

// UpdateTicketHandler runs UpdateTicket.
type UpdateTicketHandler struct {
	d             TicketDeps
	statusChanged metric.Int64Counter
	sla           *SlaMetrics
}

// NewUpdateTicket makes the handler.
func NewUpdateTicket(d TicketDeps) (*UpdateTicketHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	changed, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.tickets.status_changed",
		metric.WithUnit("{change}"),
		metric.WithDescription("Changes of the status of a ticket."))
	if err != nil {
		return nil, fmt.Errorf("make the status counter: %w", err)
	}
	slaMetrics, err := NewSlaMetrics()
	if err != nil {
		return nil, err
	}
	return &UpdateTicketHandler{d: d, statusChanged: changed, sla: slaMetrics}, nil
}

// Execute checks the input, then changes the ticket, writes the events, and
// writes the audit entry in one transaction. The row lock makes parallel updates
// compute their changes one after the other. An update with no real change
// writes no event and no audit entry.
func (h *UpdateTicketHandler) Execute(ctx context.Context, cmd UpdateTicket) (domain.Ticket, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTicketUpdate, Result: audit.Invalid, TargetType: TargetTicket, TargetID: cmd.ID,
			Code: code, Summary: "Ticket update refused",
		})
	}
	if cmd.Input.Empty() {
		refuse(CodeEmptyUpdate)
		return domain.Ticket{}, apperrors.NewBadRequest(CodeEmptyUpdate, "The request has no field to change.")
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Ticket{}, validationError(errs)
	}
	var (
		result   domain.Ticket
		changes  domain.TicketChanges
		breaches []domain.SlaBreach
		// resolvedAt is set when this update is the first resolution of a ticket
		// with timers.
		resolvedAt *time.Time
	)
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		// A retry of the function starts with no change.
		changes, breaches, resolvedAt = domain.TicketChanges{}, nil, nil
		current, err := h.d.Repo.GetForUpdate(ctx, cmd.ID)
		if err != nil {
			return err
		}
		changes = domain.ChangesOf(current, cmd.Input)
		if changes.None() {
			result = current
			return nil
		}
		updated := current.Apply(cmd.Input)
		updated.UpdatedAt = timestamp(h.d.Now)
		// The status change acts on the timers first, then the priority change
		// (D6, D7).
		if changes.StatusChanged {
			breaches = append(breaches, updated.ApplyStatusChange(changes.From, changes.To, updated.UpdatedAt)...)
			if current.Sla.ResolvedAt == nil && updated.Sla.ResolvedAt != nil {
				resolvedAt = updated.Sla.ResolvedAt
			}
		}
		if slices.Contains(changes.Fields, domain.FieldPriority) && updated.Sla.Tracked {
			policy, err := policyOf(ctx, h.d.SLA, updated.Priority)
			if err != nil {
				return err
			}
			breaches = append(breaches, updated.ApplyPriorityChange(policy, updated.UpdatedAt)...)
		}
		if err := h.d.Repo.Update(ctx, updated); err != nil {
			return err
		}
		actor := outbox.ActorFromPrincipal(cmd.Principal)
		if changes.StatusChanged {
			if err := h.d.Events.Write(ctx, outbox.Event{
				Type:    domain.EventTicketStatusChanged,
				Subject: domain.TicketSubject(updated.ID),
				Data: domain.TicketStatusChangedData{
					TicketID: updated.ID, Number: updated.Number, From: changes.From, To: changes.To,
				},
				Actor: actor,
			}); err != nil {
				return &writeError{what: "event", err: err}
			}
		}
		if len(changes.Fields) > 0 {
			if err := h.d.Events.Write(ctx, outbox.Event{
				Type:    domain.EventTicketUpdated,
				Subject: domain.TicketSubject(updated.ID),
				Data: domain.TicketUpdatedData{
					TicketID: updated.ID, Number: updated.Number, ChangedFields: changes.Fields,
				},
				Actor: actor,
			}); err != nil {
				return &writeError{what: "event", err: err}
			}
		}
		if err := writeSlaBreaches(ctx, h.d.Events, h.d.ClientID, updated, breaches); err != nil {
			return err
		}
		details := map[string]any{"changedFields": changes.AllFields()}
		if changes.StatusChanged {
			details["from"], details["to"] = string(changes.From), string(changes.To)
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionTicketUpdate,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetTicket, ID: updated.ID},
			Summary: "Ticket updated",
			Details: withChannel(ctx, details),
			Time:    updated.UpdatedAt,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
		})
		result = updated
		return nil
	}, transaction.Name("update_ticket"))
	switch {
	case errors.Is(err, tickets.ErrNotFound):
		refuse(CodeTicketNotFound)
		return domain.Ticket{}, ticketNotFound()
	case err != nil:
		return domain.Ticket{}, ticketFailure(ctx, h.d, err)
	}
	if changes.StatusChanged {
		h.statusChanged.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(
			attribute.String("from", string(changes.From)), attribute.String("to", string(changes.To))))
	}
	h.sla.Breaches(ctx, h.d.Log, result, breaches)
	if resolvedAt != nil {
		h.sla.Resolution(ctx, result, *resolvedAt)
	}
	return result, nil
}

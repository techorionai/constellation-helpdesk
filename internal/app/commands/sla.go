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
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
)

// Action and target type of the audit entries of an SLA policy.
const (
	ActionSlaPolicyUpdate = "helpdesk:sla_policy:update"
	TargetSlaPolicy       = "sla_policy"
)

// CodeSlaPolicyNotFound is the code of the 404 Problem of a priority that has no
// policy.
const CodeSlaPolicyNotFound = "sla_policy_not_found"

// TimeBucketBounds are the bucket limits of the histograms of the first response
// time and of the resolution time, in seconds (plan 012 D13): 1 minute, 5 minutes,
// 15 minutes, 30 minutes, 1 hour, 2 hours, 4 hours, 8 hours, 1 day, 2 days,
// 3 days, and 7 days. The default limits of OpenTelemetry are for milliseconds.
var TimeBucketBounds = []float64{60, 300, 900, 1800, 3600, 7200, 14400, 28800, 86400, 172800, 259200, 604800}

// SlaMetrics are the instruments of the SLA data and of the business metrics of
// the ticket time (plan 012 D13).
type SlaMetrics struct {
	breaches      metric.Int64Counter
	firstResponse metric.Float64Histogram
	resolution    metric.Float64Histogram
}

// NewSlaMetrics makes the instruments. The same call in another package gives the
// same instruments.
func NewSlaMetrics() (*SlaMetrics, error) {
	m := otel.Meter("helpdesk")
	breaches, err := m.Int64Counter("constellation.helpdesk.sla.breaches",
		metric.WithUnit("{breach}"), metric.WithDescription("SLA targets that breached."))
	if err != nil {
		return nil, fmt.Errorf("make the SLA breach counter: %w", err)
	}
	first, err := m.Float64Histogram("constellation.helpdesk.tickets.first_response_time",
		metric.WithUnit("s"), metric.WithDescription("Time from the creation of a ticket to its first reply."),
		metric.WithExplicitBucketBoundaries(TimeBucketBounds...))
	if err != nil {
		return nil, fmt.Errorf("make the first response time histogram: %w", err)
	}
	res, err := m.Float64Histogram("constellation.helpdesk.tickets.resolution_time",
		metric.WithUnit("s"), metric.WithDescription("Time from the creation of a ticket to its first resolution."),
		metric.WithExplicitBucketBoundaries(TimeBucketBounds...))
	if err != nil {
		return nil, fmt.Errorf("make the resolution time histogram: %w", err)
	}
	return &SlaMetrics{breaches: breaches, firstResponse: first, resolution: res}, nil
}

// Breaches counts the breached targets of a ticket and writes a log record for
// each. The log record has the ticket ID and the target, and no text of the
// customer (D10).
func (m *SlaMetrics) Breaches(ctx context.Context, log *slog.Logger, t domain.Ticket, breaches []domain.SlaBreach) {
	bg := context.WithoutCancel(ctx)
	for _, b := range breaches {
		m.breaches.Add(bg, 1, metric.WithAttributes(
			attribute.String("target", string(b.Target)), attribute.String("priority", string(t.Priority))))
		log.InfoContext(bg, "an SLA target breached", "ticket_id", t.ID, "target", string(b.Target))
	}
}

// FirstResponse records the first response time of a ticket.
func (m *SlaMetrics) FirstResponse(ctx context.Context, t domain.Ticket, at time.Time, authorType domain.AuthorType) {
	author := string(authorType)
	if author == "" {
		author = "unknown"
	}
	m.firstResponse.Record(context.WithoutCancel(ctx), at.Sub(t.CreatedAt).Seconds(), metric.WithAttributes(
		attribute.String("priority", string(t.Priority)), attribute.String("channel", string(t.Channel)),
		attribute.String("author_type", author)))
}

// Resolution records the resolution time of a ticket.
func (m *SlaMetrics) Resolution(ctx context.Context, t domain.Ticket, at time.Time) {
	m.resolution.Record(context.WithoutCancel(ctx), at.Sub(t.CreatedAt).Seconds(), metric.WithAttributes(
		attribute.String("priority", string(t.Priority)), attribute.String("channel", string(t.Channel))))
}

// writeSlaBreaches writes the event helpdesk.sla.breached for each breach in the
// transaction of the context. The actor is the service (D10). The ticket has its
// number and its priority.
func writeSlaBreaches(ctx context.Context, w outbox.Writer, clientID string, t domain.Ticket, breaches []domain.SlaBreach) error {
	for _, b := range breaches {
		if err := w.Write(ctx, outbox.Event{
			Type:    domain.EventSlaBreached,
			Subject: domain.TicketSubject(t.ID),
			Data: domain.SlaBreachedData{
				TicketID: t.ID, Number: t.Number, Target: b.Target, Priority: t.Priority, DueAt: b.DueAt.UTC(),
			},
			Actor: outbox.ServiceActor(clientID),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
	}
	return nil
}

// policyOf reads the policy of a priority. A priority with no row is an error
// of the service, because the migration adds the 4 rows.
func policyOf(ctx context.Context, s sla.Store, p domain.TicketPriority) (domain.SlaPolicy, error) {
	pol, err := s.Get(ctx, p)
	if err != nil {
		return domain.SlaPolicy{}, fmt.Errorf("read the SLA policy of the priority %s: %w", p, err)
	}
	return pol, nil
}

// SlaPolicyDeps are the dependencies of the SLA policy command.
type SlaPolicyDeps struct {
	Store sla.Store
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

func (d *SlaPolicyDeps) check() error {
	if d.Store == nil || d.Tx == nil || d.Events == nil || d.Audit == nil || d.Refusals == nil {
		return errors.New("make the SLA policy command: the store, the transactor, the event writer, the audit writer, and the refusals writer are required")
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

// UpdateSlaPolicy is the command that replaces the SLA policy of one priority.
type UpdateSlaPolicy struct {
	// Priority is the priority of the policy, as the caller wrote it.
	Priority string
	Input    domain.SlaPolicyInput
	// Principal is the caller.
	Principal auth.Principal
}

// UpdateSlaPolicyHandler runs UpdateSlaPolicy.
type UpdateSlaPolicyHandler struct{ d SlaPolicyDeps }

// NewUpdateSlaPolicy makes the handler.
func NewUpdateSlaPolicy(d SlaPolicyDeps) (*UpdateSlaPolicyHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &UpdateSlaPolicyHandler{d: d}, nil
}

func policyNotFound() error {
	return apperrors.NewNotFound(CodeSlaPolicyNotFound, "The SLA policy does not exist.")
}

func minutesDetail(p domain.SlaPolicy) map[string]any {
	out := map[string]any{}
	if p.FirstResponseMinutes != nil {
		out[domain.FieldFirstResponseMinutes] = *p.FirstResponseMinutes
	}
	if p.ResolutionMinutes != nil {
		out[domain.FieldResolutionMinutes] = *p.ResolutionMinutes
	}
	return out
}

// Execute checks the input, then replaces the policy, writes the event, and writes
// the audit entry in one transaction. An update with no real change writes no
// event and no audit entry (plan 012 D11).
func (h *UpdateSlaPolicyHandler) Execute(ctx context.Context, cmd UpdateSlaPolicy) (domain.SlaPolicy, error) {
	priority := domain.TicketPriority(cmd.Priority)
	refuse := func(code string) {
		f := Refused{
			Action: ActionSlaPolicyUpdate, Result: audit.Invalid, Code: code, Summary: "SLA policy update refused",
		}
		// A priority that is not valid never goes into the audit trail.
		if priority.Valid() {
			f.TargetType, f.TargetID = TargetSlaPolicy, string(priority)
		}
		h.d.Refusals.Write(ctx, cmd.Principal, f)
	}
	if !priority.Valid() {
		refuse(CodeSlaPolicyNotFound)
		return domain.SlaPolicy{}, policyNotFound()
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.SlaPolicy{}, validationError(errs)
	}
	var result domain.SlaPolicy
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := h.d.Store.GetForUpdate(ctx, priority)
		if err != nil {
			return err
		}
		changed := current.ChangedFields(cmd.Input)
		if len(changed) == 0 {
			result = current
			return nil
		}
		updated := current.Apply(cmd.Input, timestamp(h.d.Now))
		if err := h.d.Store.Update(ctx, updated); err != nil {
			return err
		}
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventSlaPolicyUpdated,
			Subject: domain.SlaPolicySubject(priority),
			Data:    domain.SlaPolicyUpdatedData{Priority: priority, ChangedFields: changed},
			Actor:   outbox.ActorFromPrincipal(cmd.Principal),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionSlaPolicyUpdate,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetSlaPolicy, ID: string(priority)},
			Summary: "SLA policy updated",
			Details: withChannel(ctx, map[string]any{
				"priority": string(priority), "changedFields": changed,
				"from": minutesDetail(current), "to": minutesDetail(updated),
			}),
			Time: updated.UpdatedAt,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
		})
		result = updated
		return nil
	}, transaction.Name("update_sla_policy"))
	switch {
	case errors.Is(err, sla.ErrNotFound):
		refuse(CodeSlaPolicyNotFound)
		return domain.SlaPolicy{}, policyNotFound()
	case err != nil:
		if mapped := writeFailure(ctx, h.d.Log, err); mapped != nil {
			return domain.SlaPolicy{}, mapped
		}
		if errors.Is(err, sla.ErrUnavailable) || h.d.Store.Unavailable(err) {
			return domain.SlaPolicy{}, apperrors.NewUnavailable()
		}
		return domain.SlaPolicy{}, fmt.Errorf("update SLA policy: %w", err)
	}
	return result, nil
}

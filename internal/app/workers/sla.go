package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/techorionai/constellation-platform-go/outbox"
	"github.com/techorionai/constellation-platform-go/transaction"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
)

// SLADeps are the dependencies of the SLA worker.
type SLADeps struct {
	Store sla.Store
	// Tx runs a batch in a transaction.
	Tx transaction.Transactor
	// Events writes the events in the transaction of the context.
	Events outbox.Writer
	// ClientID is the client ID of the service. It is the actor of the events.
	ClientID string
	// NotifyEvents tells the event relay that a new event exists. It runs after
	// the commit. It can be nil.
	NotifyEvents func()
	// PollInterval is the time between two claims of due targets.
	PollInterval time.Duration
	// BatchSize is the largest number of targets of one claim.
	BatchSize int
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
}

// SLAWorker marks the SLA targets that are due, writes the event
// helpdesk.sla.breached for each, and counts them (plan 012 D8, D10).
type SLAWorker struct {
	d        SLADeps
	breaches metric.Int64Counter
}

// NewSLAWorker makes the worker.
func NewSLAWorker(d SLADeps) (*SLAWorker, error) {
	if d.Store == nil || d.Tx == nil || d.Events == nil || d.ClientID == "" {
		return nil, errors.New("make the SLA worker: the store, the transactor, the event writer, and the client ID are required")
	}
	if d.PollInterval <= 0 || d.BatchSize < 1 {
		return nil, errors.New("make the SLA worker: the poll interval and the batch size are required")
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
	breaches, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.sla.breaches",
		metric.WithUnit("{breach}"), metric.WithDescription("SLA targets that breached."))
	if err != nil {
		return nil, fmt.Errorf("make the SLA breach counter: %w", err)
	}
	return &SLAWorker{d: d, breaches: breaches}, nil
}

// Run marks due targets until ctx ends. It returns ctx.Err().
func (w *SLAWorker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.d.PollInterval)
	defer ticker.Stop()
	for {
		n, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.d.Log.ErrorContext(ctx, "the SLA worker cannot mark the due targets", "error_type", errorType(err))
		}
		if err == nil && n >= w.d.BatchSize {
			// More targets can be due: claim again at once.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// RunOnce marks one batch of due targets. It returns the number of targets that
// it marked. The marks and the events are in one transaction.
func (w *SLAWorker) RunOnce(ctx context.Context) (int, error) {
	now := w.d.Now().UTC().Truncate(time.Microsecond)
	var claimed []sla.Due
	err := w.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		claimed = nil
		due, err := w.d.Store.ClaimDue(ctx, now, w.d.BatchSize)
		if err != nil {
			return err
		}
		for _, d := range due {
			if err := w.d.Events.Write(ctx, outbox.Event{
				Type:    domain.EventSlaBreached,
				Subject: domain.TicketSubject(d.TicketID),
				Data: domain.SlaBreachedData{
					TicketID: d.TicketID, Number: d.Number, Target: d.Target, Priority: d.Priority, DueAt: d.DueAt.UTC(),
				},
				Actor: outbox.ServiceActor(w.d.ClientID),
			}); err != nil {
				return fmt.Errorf("write the SLA breach event: %w", err)
			}
		}
		claimed = due
		if len(due) > 0 {
			w.d.Tx.AfterCommit(ctx, func(context.Context) { w.d.NotifyEvents() })
		}
		return nil
	}, transaction.Name("sla_breach_batch"))
	if err != nil {
		return 0, err
	}
	bg := context.WithoutCancel(ctx)
	for _, d := range claimed {
		w.breaches.Add(bg, 1, metric.WithAttributes(
			attribute.String("target", string(d.Target)), attribute.String("priority", string(d.Priority))))
		w.d.Log.InfoContext(bg, "an SLA target breached", "ticket_id", d.TicketID, "target", string(d.Target))
	}
	return len(claimed), nil
}

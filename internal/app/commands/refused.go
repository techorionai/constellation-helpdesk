// Package commands holds the use cases that change the helpdesk data.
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
	"go.opentelemetry.io/otel/metric"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
)

// Actions of the audit entries. They are permission-like keys with the prefix
// of the app.
const (
	ActionCustomerCreate = "helpdesk:customer:create"
	ActionCustomerUpdate = "helpdesk:customer:update"
	ActionTicketCreate   = "helpdesk:ticket:create"
	ActionTicketUpdate   = "helpdesk:ticket:update"
	ActionTicketReply    = "helpdesk:ticket:reply"
)

// Target types of the audit entries.
const (
	TargetCustomer = "customer"
	TargetTicket   = "ticket"
)

// Codes of the Problem of a refused request.
const (
	CodeCustomerNotFound   = "customer_not_found"
	CodeCustomerEmailTaken = "customer_email_taken"
	CodeEmptyUpdate        = "empty_update"
	CodeTicketNotFound     = "ticket_not_found"
	CodeCustomerUnknown    = "customer_unknown"
	CodeTicketClosed       = "ticket_closed"
	// CodeIdempotencyKeyReused and CodeIdempotencyInProgress are the codes of an
	// Idempotency-Key that has another request, or a request in progress.
	CodeIdempotencyKeyReused = "idempotency_key_reused"
	// CodeInvalidIdempotencyKey is the code of the 400 Problem of an
	// Idempotency-Key that is not valid.
	CodeInvalidIdempotencyKey = "invalid_parameter"
	CodeIdempotencyInProgress = "idempotency_request_in_progress"
	// CodeForbidden is the code in the details of a denied entry.
	CodeForbidden = "forbidden"
)

// RefusedWriteTimeout is the time limit of the write of a refused entry.
const RefusedWriteTimeout = 2 * time.Second

// Refusals writes the audit entries of refused requests. An entry has the
// result denied or invalid. It is written in a short transaction of its own,
// because the transaction of the refused change rolled back. A limit for each
// principal stops a caller that fills the audit trail.
type Refusals struct {
	tx      transaction.Transactor
	writer  audit.Writer
	limiter *RefusedLimiter
	notify  func()
	log     *slog.Logger
	now     func() time.Time
	dropped metric.Int64Counter
}

// RefusalsDeps are the dependencies of Refusals.
type RefusalsDeps struct {
	Tx      transaction.Transactor
	Writer  audit.Writer
	Limiter *RefusedLimiter
	// NotifyAudit tells the audit relay that a new entry exists. It runs after
	// the commit. It can be nil.
	NotifyAudit func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
}

// NewRefusals makes Refusals.
func NewRefusals(d RefusalsDeps) (*Refusals, error) {
	if d.Tx == nil || d.Writer == nil || d.Limiter == nil {
		return nil, errors.New("make the refusals writer: the transactor, the audit writer, and the limiter are required")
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
	dropped, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.audit.refused_dropped",
		metric.WithUnit("{entry}"),
		metric.WithDescription("Audit entries of refused requests that the limit of each principal dropped."))
	if err != nil {
		return nil, fmt.Errorf("make the dropped counter: %w", err)
	}
	return &Refusals{tx: d.Tx, writer: d.Writer, limiter: d.Limiter, notify: d.NotifyAudit, log: d.Log, now: d.Now, dropped: dropped}, nil
}

// Refused describes a refused request.
type Refused struct {
	Action string
	Result audit.Result
	// TargetType and TargetID give the target. An empty TargetID means that the
	// entry has no target.
	TargetType string
	TargetID   string
	// Code is the code of the refusal. It goes in the details.
	Code string
	// Summary is the text of the entry. It has no personal data.
	Summary string
}

// Write writes the audit entry of a refused request in a short transaction of
// its own. The write does not depend on the cancel of the request. A request
// over the limit of its principal writes no entry, but the first one in a
// window gives a warn log record with the principal ID. A failed write gives an
// error log record, and the response of the request does not change. The actor
// of the entry is the principal in the context.
func (r *Refusals) Write(ctx context.Context, p auth.Principal, f Refused) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), RefusedWriteTimeout)
	defer cancel()
	if allowed, first := r.limiter.Admit(p.ID); !allowed {
		r.dropped.Add(ctx, 1)
		if first {
			// One record for each principal in each window keeps a trace of
			// the principal and does not flood the log.
			r.log.WarnContext(ctx, "the audit entries of refused requests are over the limit and are dropped",
				"principal_id", p.ID, "action", f.Action, "result", string(f.Result))
		}
		return
	}
	entry := audit.Entry{
		Action:  f.Action,
		Result:  f.Result,
		Summary: f.Summary,
		Details: withChannel(ctx, map[string]any{"code": f.Code}),
		Time:    r.now(),
	}
	if f.TargetID != "" {
		entry.Target = &audit.Target{Type: f.TargetType, ID: f.TargetID}
	}
	err := r.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := r.writer.Write(ctx, entry); err != nil {
			return err
		}
		r.tx.AfterCommit(ctx, func(context.Context) { r.notify() })
		return nil
	}, transaction.Name("audit_refused_request"))
	if err != nil {
		name, rule := ruleError(err)
		if !rule {
			name = "database"
		}
		r.log.ErrorContext(ctx, "the audit entry of a refused request is not written", "error_type", name, "result", string(f.Result))
	}
}

// ruleError tells whether err is a rule error of the audit writer or of the
// event writer. It returns the name of the rule error. It never returns the
// text of err, because the text can have data of the entry.
func ruleError(err error) (string, bool) {
	for _, r := range []struct {
		err  error
		name string
	}{
		{audit.ErrInvalidDetails, "audit.ErrInvalidDetails"},
		{audit.ErrInvalidTarget, "audit.ErrInvalidTarget"},
		{audit.ErrEntryTooLarge, "audit.ErrEntryTooLarge"},
		{audit.ErrInvalidText, "audit.ErrInvalidText"},
		{audit.ErrNoTransaction, "audit.ErrNoTransaction"},
		{audit.ErrInvalidAction, "audit.ErrInvalidAction"},
		{audit.ErrInvalidResult, "audit.ErrInvalidResult"},
		{audit.ErrInvalidSummary, "audit.ErrInvalidSummary"},
		{audit.ErrInvalidActor, "audit.ErrInvalidActor"},
		{outbox.ErrNoTransaction, "outbox.ErrNoTransaction"},
		{outbox.ErrUnknownEventType, "outbox.ErrUnknownEventType"},
		{outbox.ErrInvalidActor, "outbox.ErrInvalidActor"},
		{outbox.ErrInvalidSubject, "outbox.ErrInvalidSubject"},
		{outbox.ErrInvalidData, "outbox.ErrInvalidData"},
		{outbox.ErrEventTooLarge, "outbox.ErrEventTooLarge"},
	} {
		if errors.Is(err, r.err) {
			return r.name, true
		}
	}
	return "", false
}

// writeError marks an error of the event writer or of the audit writer in the
// transaction of a change.
type writeError struct {
	what string
	err  error
}

func (e *writeError) Error() string { return "write the " + e.what + ": " + e.err.Error() }
func (e *writeError) Unwrap() error { return e.err }

// writeFailure maps an error of a writer in the transaction of a change. A rule
// error of a writer gives a plain error that the server maps to 500
// internal_error. The text has the name of the rule only. Another error from a
// writer is a database error and gives 503. It returns nil if err is not an
// error of a writer.
func writeFailure(ctx context.Context, log *slog.Logger, err error) error {
	var we *writeError
	if !errors.As(err, &we) {
		return nil
	}
	if name, rule := ruleError(we.err); rule {
		log.ErrorContext(ctx, "an event or an audit entry is not valid", "writer", we.what, "error_type", name)
		return fmt.Errorf("write the %s: %s", we.what, name)
	}
	log.ErrorContext(ctx, "an event or an audit entry is not stored", "writer", we.what, "error_type", "database")
	return apperrors.NewUnavailable()
}

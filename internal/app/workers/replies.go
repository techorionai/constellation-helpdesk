// Package workers holds the background jobs of the helpdesk service.
package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/mailer"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
)

// Limits of the worker.
const (
	// KeyCleanupInterval is the time between two deletes of old idempotency keys.
	KeyCleanupInterval = time.Minute
	// KeyLifetime is the age after which the worker deletes a key row.
	KeyLifetime = 24 * time.Hour

	finishTimeout = 15 * time.Second
)

// RepliesDeps are the dependencies of the reply worker.
type RepliesDeps struct {
	Messages messages.Repository
	Mailer   mailer.Mailer
	// From and FromName are the sender of each reply.
	From     string
	FromName string
	// PollInterval is the time between two claims when no reply wakes the worker.
	PollInterval time.Duration
	// MaxAge is the age of a pending reply after which it fails with expired.
	MaxAge time.Duration
	// Lease is the time that a claimed reply stays hidden from other workers.
	Lease time.Duration
	// BatchSize is the largest number of replies of one claim.
	BatchSize int
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
	// Rand returns a value in [0, 1) for the jitter. A nil value uses math/rand.
	Rand func() float64
}

// RepliesWorker sends the pending replies through the email service and reads the
// Message-ID header of the sent emails (plan 009 D3, D5, and D6).
type RepliesWorker struct {
	d         RepliesDeps
	wake      chan struct{}
	delivery  metric.Int64Counter
	failed    metric.Int64Counter
	lastClean time.Time
}

// NewRepliesWorker makes the worker.
func NewRepliesWorker(d RepliesDeps) (*RepliesWorker, error) {
	if d.Messages == nil || d.Mailer == nil {
		return nil, errors.New("make the reply worker: the store and the mailer are required")
	}
	if d.From == "" || d.PollInterval <= 0 || d.MaxAge <= 0 || d.Lease <= 0 || d.BatchSize < 1 {
		return nil, errors.New("make the reply worker: the sender, the poll interval, the maximum age, the lease, and the batch size are required")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Rand == nil {
		d.Rand = rand.Float64
	}
	m := otel.Meter("helpdesk")
	delivery, err := m.Int64Counter("constellation.helpdesk.replies.delivery",
		metric.WithUnit("{reply}"), metric.WithDescription("Delivery state changes of replies."))
	if err != nil {
		return nil, fmt.Errorf("make the delivery counter: %w", err)
	}
	failed, err := m.Int64Counter("constellation.helpdesk.replies.failed",
		metric.WithUnit("{reply}"), metric.WithDescription("Replies that failed, by failure code."))
	if err != nil {
		return nil, fmt.Errorf("make the failed counter: %w", err)
	}
	return &RepliesWorker{d: d, wake: make(chan struct{}, 1), delivery: delivery, failed: failed}, nil
}

// Notify tells the worker that a new reply exists. It does not block.
func (w *RepliesWorker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *RepliesWorker) now() time.Time { return w.d.Now().UTC().Truncate(time.Microsecond) }

// Run claims and processes the due replies until ctx ends. It returns ctx.Err().
func (w *RepliesWorker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.d.PollInterval)
	defer ticker.Stop()
	for {
		n, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.d.Log.ErrorContext(ctx, "the reply worker cannot claim replies", "error_type", errorType(err))
		}
		w.cleanKeys(ctx)
		if n >= w.d.BatchSize {
			// More replies can be due: claim again at once.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.wake:
		case <-ticker.C:
		}
	}
}

// errorType returns a short name of an error, without the text. The text of a
// database error can have data.
func errorType(err error) string {
	switch {
	case errors.Is(err, messages.ErrUnavailable), errors.Is(err, sla.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "error"
	}
}

func (w *RepliesWorker) cleanKeys(ctx context.Context) {
	now := w.now()
	if now.Sub(w.lastClean) < KeyCleanupInterval {
		return
	}
	w.lastClean = now
	if _, err := w.d.Messages.DeleteKeysBefore(ctx, now.Add(-KeyLifetime)); err != nil && ctx.Err() == nil {
		w.d.Log.ErrorContext(ctx, "the reply worker cannot delete the old idempotency keys", "error_type", errorType(err))
	}
}

// RunOnce claims the due replies and processes them in parallel. It returns the
// number of claimed replies, after all are processed.
func (w *RepliesWorker) RunOnce(ctx context.Context) (int, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	claimed, err := w.d.Messages.Claim(ctx, w.now(), w.d.BatchSize, w.d.Lease)
	if err != nil {
		return 0, err
	}
	var wg sync.WaitGroup
	for _, m := range claimed {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Process(ctx, m)
		}()
	}
	wg.Wait()
	return len(claimed), nil
}

// Process handles one claimed reply: it sends a pending reply, or it checks an
// accepted reply. A stop of ctx during a call gives the reply back with no
// attempt counted.
func (w *RepliesWorker) Process(ctx context.Context, m domain.TicketMessage) {
	switch m.DeliveryStatus {
	case domain.DeliveryPending:
		w.send(ctx, m)
	case domain.DeliveryAccepted:
		w.check(ctx, m)
	}
}

func (w *RepliesWorker) send(ctx context.Context, m domain.TicketMessage) {
	now := w.now()
	if domain.ExpiredPending(m, now, w.d.MaxAge) {
		w.finish(ctx, m, domain.Decision{Status: domain.DeliveryFailed, FailureCode: domain.FailExpired}, nil, now)
		return
	}
	if m.EmailRequest == nil {
		w.finish(ctx, m, domain.Decision{Status: domain.DeliveryFailed, FailureCode: domain.FailRejected, LogError: true}, nil, now)
		return
	}
	req := mailer.Request{
		IdempotencyKey: m.ID, From: w.d.From, FromName: w.d.FromName,
		To: m.EmailRequest.To, Subject: m.EmailRequest.Subject, Text: m.Body,
		InReplyTo: m.EmailRequest.InReplyTo, References: m.EmailRequest.References,
	}
	msg, err := w.d.Mailer.Send(ctx, req)
	if err != nil {
		w.afterError(ctx, m, domain.OpSend, err)
		return
	}
	w.finish(ctx, m, domain.DecideMessage(msg), &msg, w.now())
}

func (w *RepliesWorker) check(ctx context.Context, m domain.TicketMessage) {
	now := w.now()
	if domain.ExpiredAccepted(m, now) {
		w.finish(ctx, m, domain.Decision{Status: domain.DeliveryFailed, FailureCode: domain.FailExpired}, nil, now)
		return
	}
	if m.EmailMessageID == nil {
		// The row has no ID of the email message. Send it again. The email
		// service returns the first message for the same key. MAX_AGE limits
		// the loop.
		w.d.Log.WarnContext(ctx, "an accepted reply has no email message ID, so the worker sends it again",
			"reply_id", m.ID)
		w.finish(ctx, m, domain.Decision{Status: domain.DeliveryPending, Retry: true}, nil, now)
		return
	}
	msg, err := w.d.Mailer.Get(ctx, *m.EmailMessageID)
	if err != nil {
		w.afterError(ctx, m, domain.OpGet, err)
		return
	}
	w.finish(ctx, m, domain.DecideMessage(msg), &msg, w.now())
}

// afterError handles the error of a call to the email service.
func (w *RepliesWorker) afterError(ctx context.Context, m domain.TicketMessage, op domain.MailOp, err error) {
	if ctx.Err() != nil {
		w.release(m)
		return
	}
	var f *mailer.Failure
	if !errors.As(err, &f) {
		f = &mailer.Failure{Kind: domain.MailRetry, Detail: "unknown error"}
	}
	d := domain.DecideFailure(op, f.Kind, f.RetryAfter)
	if d.LogError {
		w.d.Log.ErrorContext(ctx, "the email service refused a reply",
			"reply_id", m.ID, "operation", opName(op), "failure", f.Detail, "code", string(d.FailureCode))
	}
	w.finish(ctx, m, d, nil, w.now())
}

func opName(op domain.MailOp) string {
	if op == domain.OpGet {
		return "get"
	}
	return "send"
}

// release gives the claimed reply back after a stop of the worker.
func (w *RepliesWorker) release(m domain.TicketMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), finishTimeout)
	defer cancel()
	if err := w.d.Messages.Release(ctx, m.ID, w.now()); err != nil {
		w.d.Log.Error("the reply worker cannot give a reply back", "reply_id", m.ID, "error_type", errorType(err))
	}
}

// finish writes the new state of a reply after a call, and the log and the
// metrics. msg is the message of the email service, or nil.
func (w *RepliesWorker) finish(ctx context.Context, m domain.TicketMessage, d domain.Decision, msg *domain.EmailMessage, now time.Time) {
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()
	u := messages.Update{
		Status: m.DeliveryStatus, FailureCode: m.FailureCode, EmailMessageID: m.EmailMessageID,
		MessageIDHeader: m.MessageIDHeader, AcceptedAt: m.AcceptedAt, Attempts: m.Attempts, UpdatedAt: now,
	}
	var result string
	switch {
	case d.Retry && d.Status == domain.DeliveryPending:
		// Send again at once.
		due := now
		u.Status, u.NextAttemptAt = domain.DeliveryPending, &due
	case d.Retry:
		delay := w.retryDelay(m, d)
		next := now.Add(delay)
		u.NextAttemptAt = &next
	case d.Status == domain.DeliveryFailed:
		u.Status, u.FailureCode, u.NextAttemptAt = domain.DeliveryFailed, d.FailureCode, nil
		result = "failed"
	case d.Status == domain.DeliverySent:
		u.Status, u.NextAttemptAt = domain.DeliverySent, nil
		if msg != nil {
			id := msg.ID
			u.EmailMessageID = &id
		}
		if d.MessageIDHeader != "" {
			h := d.MessageIDHeader
			u.MessageIDHeader = &h
		}
		result = "sent"
	case d.Status == domain.DeliveryAccepted:
		u.Status = domain.DeliveryAccepted
		if msg != nil {
			id := msg.ID
			u.EmailMessageID = &id
		}
		if m.DeliveryStatus == domain.DeliveryPending {
			// The first accepted send. The check counts its attempts from 0.
			accepted := now
			u.AcceptedAt, u.Attempts = &accepted, 0
			next := now.Add(domain.AcceptedPollInitial)
			u.NextAttemptAt = &next
			result = "accepted"
		} else {
			next := now.Add(domain.RetryDelay(m.Attempts, domain.AcceptedPollInitial, domain.RetryMax, w.d.Rand))
			u.NextAttemptAt = &next
		}
	}
	if err := w.d.Messages.UpdateDelivery(fctx, m.ID, u); err != nil {
		w.d.Log.ErrorContext(ctx, "the reply worker cannot write the delivery state",
			"reply_id", m.ID, "error_type", errorType(err))
		return
	}
	attrs := func(kv ...attribute.KeyValue) metric.AddOption { return metric.WithAttributes(kv...) }
	if result != "" {
		w.delivery.Add(fctx, 1, attrs(attribute.String("result", result)))
	}
	switch {
	case d.Status == domain.DeliveryFailed:
		w.failed.Add(fctx, 1, attrs(attribute.String("code", string(d.FailureCode))))
		w.d.Log.InfoContext(ctx, "a reply failed", "reply_id", m.ID, "result", "failed", "code", string(d.FailureCode))
	case d.Status == domain.DeliverySent:
		if d.WarnNoHeader {
			w.d.Log.WarnContext(ctx, "a reply was sent but the email service gave no Message-ID header", "reply_id", m.ID)
		}
		w.d.Log.InfoContext(ctx, "a reply was sent", "reply_id", m.ID, "result", "sent")
	case d.Retry:
		w.d.Log.InfoContext(ctx, "a reply call failed and the worker tries again", "reply_id", m.ID, "attempt", m.Attempts)
	case result == "accepted":
		w.d.Log.InfoContext(ctx, "the email service accepted a reply", "reply_id", m.ID, "result", "accepted")
	}
}

// retryDelay returns the wait time of a retry: the Retry-After value of the
// email service (limited to 5 minutes), or the backoff.
func (w *RepliesWorker) retryDelay(m domain.TicketMessage, d domain.Decision) time.Duration {
	if d.RetryAfter > 0 {
		return domain.ClampRetryAfter(d.RetryAfter)
	}
	initial := domain.RetryInitial
	if m.DeliveryStatus == domain.DeliveryAccepted {
		initial = domain.AcceptedPollInitial
	}
	return domain.RetryDelay(m.Attempts, initial, domain.RetryMax, w.d.Rand)
}

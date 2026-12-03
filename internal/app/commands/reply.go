package commands

import (
	"bytes"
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
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// ReplyLockTimeout is the lock timeout of the transaction of a reply (plan 009
// D14).
const ReplyLockTimeout = 5 * time.Second

// replyRetryAfter is the Retry-After value of the 409 and 503 answers that a
// lock timeout gives.
const replyRetryAfter = time.Second

// ChannelAPI is the channel value of a reply that the REST API made. The
// details of the audit entry and the metric attribute use it.
const ChannelAPI = "api"

// ReplyDeps are the dependencies of the reply command.
type ReplyDeps struct {
	Tickets   tickets.Repository
	Customers customers.Repository
	Messages  messages.Repository
	// Tx runs a change in a transaction.
	Tx transaction.Transactor
	// Events writes the events in the transaction of the context.
	Events outbox.Writer
	// Audit writes the audit entries in the transaction of the context.
	Audit audit.Writer
	// Refusals writes the audit entries of refused requests. It is required.
	Refusals *Refusals
	// ClientID is the client ID of the service. It is the actor of the event
	// helpdesk.sla.breached. It is required.
	ClientID string
	// NotifyEvents, NotifyAudit, and NotifyReply tell the event relay, the audit
	// relay, and the reply worker that new data exists. They run after the
	// commit. They can be nil.
	NotifyEvents func()
	NotifyAudit  func()
	NotifyReply  func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
	// NewID makes the ID of a reply. A nil value makes a UUIDv7.
	NewID func() (string, error)
}

func (d *ReplyDeps) check() error {
	if d.Tickets == nil || d.Customers == nil || d.Messages == nil || d.Tx == nil || d.Events == nil || d.Audit == nil || d.Refusals == nil || d.ClientID == "" {
		return errors.New("make the reply command: the stores, the transactor, the event writer, the audit writer, the refusals writer, and the client ID are required")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	for _, f := range []*func(){&d.NotifyEvents, &d.NotifyAudit, &d.NotifyReply} {
		if *f == nil {
			*f = func() {}
		}
	}
	if d.NewID == nil {
		d.NewID = newID
	}
	return nil
}

// ReplyToTicket is the command that makes a reply to the customer of a ticket.
type ReplyToTicket struct {
	// TicketID is the ID of the ticket, in lower case text form.
	TicketID string
	Input    domain.ReplyInput
	// IdempotencyKey is the optional key of the request.
	IdempotencyKey *string
	// Principal is the caller.
	Principal auth.Principal
}

// ReplyToTicketHandler runs ReplyToTicket.
type ReplyToTicketHandler struct {
	d       ReplyDeps
	created metric.Int64Counter
	sla     *SlaMetrics
}

// NewReplyToTicket makes the handler.
func NewReplyToTicket(d ReplyDeps) (*ReplyToTicketHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	created, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.replies.created",
		metric.WithUnit("{reply}"),
		metric.WithDescription("Replies that the service accepted for delivery."))
	if err != nil {
		return nil, fmt.Errorf("make the reply counter: %w", err)
	}
	slaMetrics, err := NewSlaMetrics()
	if err != nil {
		return nil, err
	}
	return &ReplyToTicketHandler{d: d, created: created, sla: slaMetrics}, nil
}

// Steps of the transaction. They tell the error handling which step failed.
type replyStep int

const (
	stepKey replyStep = iota
	stepTicket
	stepWrite
)

// Errors of the transaction.
var (
	errKeyReused    = errors.New("the idempotency key has another request")
	errTicketClosed = errors.New("the ticket is closed")
)

// Execute checks the input, then stores the reply, the event, and the audit
// entry in one transaction. The delivery runs later in the reply worker. The
// steps of the transaction are the steps of D14.
func (h *ReplyToTicketHandler) Execute(ctx context.Context, cmd ReplyToTicket) (domain.TicketMessage, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionTicketReply, Result: audit.Invalid, TargetType: TargetTicket, TargetID: cmd.TicketID,
			Code: code, Summary: "Ticket reply refused",
		})
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.TicketMessage{}, validationError(errs)
	}
	if cmd.IdempotencyKey != nil && !domain.ValidIdempotencyKey(*cmd.IdempotencyKey) {
		refuse(CodeInvalidIdempotencyKey)
		return domain.TicketMessage{}, apperrors.NewBadRequest(CodeInvalidIdempotencyKey, "The Idempotency-Key is not valid.")
	}
	id, err := h.d.NewID()
	if err != nil {
		return domain.TicketMessage{}, fmt.Errorf("make the reply ID: %w", err)
	}
	now := timestamp(h.d.Now)
	var (
		result   domain.TicketMessage
		replay   bool
		step     replyStep
		ticket   domain.Ticket
		breaches []domain.SlaBreach
		// first is true when this reply is the first response of a ticket with
		// timers.
		first bool
	)
	authorType, actID := replyAuthor(cmd.Principal)
	err = h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		// A retry of the function starts clean.
		result, replay, step, ticket, breaches, first = domain.TicketMessage{}, false, stepKey, domain.Ticket{}, nil, false
		if err := h.d.Messages.SetLockTimeout(ctx, ReplyLockTimeout); err != nil {
			return err
		}
		hash := domain.ReplyRequestHash(cmd.TicketID, cmd.Input.Text)
		if cmd.IdempotencyKey != nil {
			reserved, err := h.d.Messages.ReserveKey(ctx, cmd.Principal.ID, *cmd.IdempotencyKey, hash, id, now)
			if err != nil {
				return err
			}
			if !reserved {
				row, err := h.d.Messages.GetKey(ctx, cmd.Principal.ID, *cmd.IdempotencyKey)
				if err != nil {
					return err
				}
				if !bytes.Equal(row.RequestHash, hash) {
					return errKeyReused
				}
				previous, err := h.d.Messages.Get(ctx, row.ReplyID)
				if err != nil {
					return err
				}
				result, replay = previous, true
				return nil
			}
		}
		step = stepTicket
		t, err := h.d.Tickets.GetForUpdate(ctx, cmd.TicketID)
		if err != nil {
			return err
		}
		step = stepWrite
		if t.Status == domain.StatusClosed {
			return errTicketClosed
		}
		c, err := h.d.Customers.Get(ctx, t.CustomerID)
		if err != nil {
			return fmt.Errorf("read the customer of the ticket: %w", err)
		}
		headers, err := h.d.Messages.ThreadHeaders(ctx, t.ID)
		if err != nil {
			return err
		}
		req := domain.NewEmailRequest(c.Email, t.ReplyBaseSubject(), t.Number, headers)
		reply := domain.NewReply(id, t.ID, cmd.Principal.ID, authorType, actID, cmd.Input.Text, req, now)
		if err := h.d.Messages.Insert(ctx, reply); err != nil {
			return err
		}
		// The first reply completes the first response timer (D4). A reply after the
		// due time also marks the breach (D9).
		first = t.Sla.Tracked && t.Sla.FirstRespondedAt == nil && t.Sla.ResolvedAt == nil
		breaches = t.CompleteFirstResponse(now)
		if first {
			if err := h.d.Tickets.UpdateSla(ctx, t); err != nil {
				return err
			}
		}
		ticket = t
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventReplyCreated,
			Subject: domain.TicketSubject(t.ID),
			Data:    domain.ReplyCreatedData{TicketID: t.ID, Number: t.Number, MessageID: reply.ID},
			Actor:   outbox.ActorFromPrincipal(cmd.Principal),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionTicketReply,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetTicket, ID: t.ID},
			Summary: "Ticket reply created",
			Details: map[string]any{"messageId": reply.ID, "channel": channelValue(ctx)},
			Time:    now,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		if err := writeSlaBreaches(ctx, h.d.Events, h.d.ClientID, t, breaches); err != nil {
			return err
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
			h.d.NotifyReply()
		})
		result = reply
		return nil
	}, transaction.Name("reply_to_ticket"))
	switch {
	case errors.Is(err, errKeyReused):
		refuse(CodeIdempotencyKeyReused)
		return domain.TicketMessage{}, &apperrors.ValidationError{Code: CodeIdempotencyKeyReused}
	case errors.Is(err, errTicketClosed):
		refuse(CodeTicketClosed)
		return domain.TicketMessage{}, apperrors.NewConflict(CodeTicketClosed, "The ticket is closed.")
	case errors.Is(err, tickets.ErrNotFound):
		refuse(CodeTicketNotFound)
		return domain.TicketMessage{}, ticketNotFound()
	case err != nil && h.d.Messages.LockTimeout(err) && step == stepKey:
		p := apperrors.NewConflict(CodeIdempotencyInProgress, "A request with this Idempotency-Key is in progress.")
		p.RetryAfter = replyRetryAfter
		return domain.TicketMessage{}, p
	case err != nil && h.d.Messages.LockTimeout(err):
		p := apperrors.NewUnavailable()
		p.RetryAfter = replyRetryAfter
		return domain.TicketMessage{}, p
	case err != nil:
		return domain.TicketMessage{}, h.failure(ctx, err)
	}
	if !replay {
		author := string(result.AuthorType)
		if author == "" {
			author = "unknown"
		}
		h.created.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(
			attribute.String("channel", channelValue(ctx)), attribute.String("author_type", author)))
		h.sla.Breaches(ctx, h.d.Log, ticket, breaches)
		if first {
			h.sla.FirstResponse(ctx, ticket, *ticket.Sla.FirstRespondedAt, result.AuthorType)
		}
	}
	return result, nil
}

// failure maps the error of the transaction. A database error gives 503. A rule
// error of a writer gives a plain error that the server maps to 500.
func (h *ReplyToTicketHandler) failure(ctx context.Context, err error) error {
	if mapped := writeFailure(ctx, h.d.Log, err); mapped != nil {
		return mapped
	}
	if errors.Is(err, tickets.ErrUnavailable) || errors.Is(err, messages.ErrUnavailable) || errors.Is(err, customers.ErrUnavailable) ||
		h.d.Tickets.Unavailable(err) {
		return apperrors.NewUnavailable()
	}
	return fmt.Errorf("reply to ticket: %w", err)
}

// replyAuthor returns the author type and the act ID of a reply (plan 012 D12).
func replyAuthor(p auth.Principal) (domain.AuthorType, *string) {
	var actType string
	var actID *string
	if p.Act != nil {
		actType = string(p.Act.Type)
		id := p.Act.ID
		actID = &id
	}
	return domain.ReplyAuthorType(string(p.Type), actType), actID
}

// channelValue returns the channel of the call: mcp for a tool call, api for a
// REST call.
func channelValue(ctx context.Context) string {
	if c := ChannelOf(ctx); c != "" {
		return c
	}
	return ChannelAPI
}

package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/outbox"
	"github.com/techorionai/constellation-platform-go/transaction"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inbound"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inboundmail"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// ChannelEmail is the channel value of a change that an inbound email makes. It
// is in the details of the audit entries and in the metric attribute channel.
const ChannelEmail = "email"

// OutcomeAlreadyProcessed is the result of a message that an earlier call
// processed. The call changes nothing and counts nothing.
const OutcomeAlreadyProcessed = "already_processed"

// InboundDeps are the dependencies of the inbound email command.
type InboundDeps struct {
	// Reader reads an inbound message of the email service.
	Reader inboundmail.Reader
	// Store is the store of the processed log, the thread lookups, and the
	// counts of the limits.
	Store     inbound.Store
	Customers customers.Repository
	Tickets   tickets.Repository
	Messages  messages.Repository
	// SLA reads the SLA policies for a new ticket.
	SLA sla.Store
	// Tx runs a change in a transaction.
	Tx transaction.Transactor
	// Events writes the events in the transaction of the context.
	Events outbox.Writer
	// Audit writes the audit entries. Its actor is system.
	Audit audit.Writer
	// ClientID is the client ID of the service. It is the actor of the events.
	ClientID string
	// Policy has the support addresses and the address of the replies.
	Policy domain.InboundPolicy
	// MaxNewTicketsPerSender and MaxNewUnverifiedTickets are the limits of D11.
	MaxNewTicketsPerSender  int
	MaxNewUnverifiedTickets int
	// NotifyEvents and NotifyAudit tell the relays that new rows exist. They run
	// after the commit. They can be nil.
	NotifyEvents func()
	NotifyAudit  func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
	// NewID makes an ID. A nil value makes a UUIDv7.
	NewID func() (string, error)
}

func (d *InboundDeps) check() error {
	if d.Reader == nil || d.Store == nil || d.Customers == nil || d.Tickets == nil || d.Messages == nil || d.SLA == nil ||
		d.Tx == nil || d.Events == nil || d.Audit == nil || d.ClientID == "" {
		return errors.New("make the inbound email command: the reader, the stores, the SLA store, the transactor, the event writer, the audit writer, and the client ID are required")
	}
	if d.MaxNewTicketsPerSender < 1 || d.MaxNewUnverifiedTickets < 1 {
		return errors.New("make the inbound email command: the limits must be 1 or more")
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

// ReceiveInboundEmail is the command that handles one event email.inbound.received.
type ReceiveInboundEmail struct {
	// InboundMessageID is the ID of the inbound message, in lower case text form.
	InboundMessageID string
	// EventID is the ID of the CloudEvent.
	EventID string
}

// ReceiveInboundEmailHandler runs ReceiveInboundEmail.
type ReceiveInboundEmailHandler struct {
	d                InboundDeps
	messages         metric.Int64Counter
	customersCreated metric.Int64Counter
	ticketsCreated   metric.Int64Counter
	statusChanged    metric.Int64Counter
}

// NewReceiveInboundEmail makes the handler.
func NewReceiveInboundEmail(d InboundDeps) (*ReceiveInboundEmailHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	m := otel.Meter("helpdesk")
	msgs, err := m.Int64Counter("constellation.helpdesk.inbound.messages",
		metric.WithUnit("{message}"),
		metric.WithDescription("Inbound email messages that the service handled, by outcome."))
	if err != nil {
		return nil, fmt.Errorf("make the inbound message counter: %w", err)
	}
	cust, err := m.Int64Counter("constellation.helpdesk.customers.created",
		metric.WithUnit("{customer}"),
		metric.WithDescription("Customers that the service created."))
	if err != nil {
		return nil, fmt.Errorf("make the customer counter: %w", err)
	}
	created, err := m.Int64Counter("constellation.helpdesk.tickets.created",
		metric.WithUnit("{ticket}"),
		metric.WithDescription("Tickets that the service created."))
	if err != nil {
		return nil, fmt.Errorf("make the ticket counter: %w", err)
	}
	changed, err := m.Int64Counter("constellation.helpdesk.tickets.status_changed",
		metric.WithUnit("{change}"),
		metric.WithDescription("Changes of the status of a ticket."))
	if err != nil {
		return nil, fmt.Errorf("make the status counter: %w", err)
	}
	return &ReceiveInboundEmailHandler{
		d: d, messages: msgs, customersCreated: cust, ticketsCreated: created, statusChanged: changed,
	}, nil
}

// inboundResult is the state of one run of the transaction.
type inboundResult struct {
	outcome       string
	ticketID      string
	messageID     string
	newCustomer   bool
	ticketCreated bool
	statusChanged bool
	from, to      domain.TicketStatus
	limit         string
	customerID    string
}

// Execute handles one inbound message. It returns the outcome. An error means
// that the event must stay pending for a retry. An error of the read wraps an
// error of the inboundmail package.
//
// The call reads the message of the email service, applies the checks, and then
// writes the customer, the ticket, the message, the events, the audit entries,
// and the row of the processed log in one transaction (plan 033 D3, D7, D8,
// D18). A message that has a row in the log changes nothing.
func (h *ReceiveInboundEmailHandler) Execute(ctx context.Context, cmd ReceiveInboundEmail) (string, error) {
	done, err := h.d.Store.Processed(ctx, cmd.InboundMessageID)
	if err != nil {
		return "", h.failure(ctx, err)
	}
	if done {
		return OutcomeAlreadyProcessed, nil
	}
	m, err := h.d.Reader.Get(ctx, cmd.InboundMessageID)
	switch {
	case errors.Is(err, inboundmail.ErrNotFound):
		return h.recordOnly(ctx, cmd, domain.OutcomeExpired)
	case err != nil:
		return "", fmt.Errorf("read the inbound message: %w", err)
	}
	if outcome := h.d.Policy.Screen(m); outcome != "" {
		return h.recordOnly(ctx, cmd, outcome)
	}
	var res inboundResult
	err = h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		res = inboundResult{}
		return h.process(ctx, cmd, m, &res)
	}, transaction.Name("receive_inbound_email"))
	if errors.Is(err, errInboundProcessed) {
		return OutcomeAlreadyProcessed, nil
	}
	if err != nil {
		return "", h.failure(ctx, err)
	}
	h.afterCommit(ctx, res)
	return res.outcome, nil
}

// recordOnly writes the row of the log for an outcome that has no change.
func (h *ReceiveInboundEmailHandler) recordOnly(ctx context.Context, cmd ReceiveInboundEmail, outcome string) (string, error) {
	var inserted bool
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		inserted, err = h.d.Store.Record(ctx, inbound.Entry{
			InboundMessageID: cmd.InboundMessageID, EventID: cmd.EventID, Outcome: outcome, ProcessedAt: timestamp(h.d.Now),
		})
		return err
	}, transaction.Name("receive_inbound_email_outcome"))
	if err != nil {
		return "", h.failure(ctx, err)
	}
	if !inserted {
		return OutcomeAlreadyProcessed, nil
	}
	h.count(ctx, outcome)
	return outcome, nil
}

func (h *ReceiveInboundEmailHandler) count(ctx context.Context, outcome string) {
	h.messages.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// failure maps an error of the store or of a writer. It gives a plain error. The
// consumer leaves the event pending for each error.
func (h *ReceiveInboundEmailHandler) failure(ctx context.Context, err error) error {
	if mapped := writeFailure(ctx, h.d.Log, err); mapped != nil {
		return mapped
	}
	return fmt.Errorf("receive inbound email: %w", err)
}

// afterCommit counts the outcome and the changes, and logs a limit.
func (h *ReceiveInboundEmailHandler) afterCommit(ctx context.Context, res inboundResult) {
	bg := context.WithoutCancel(ctx)
	h.count(ctx, res.outcome)
	if res.newCustomer {
		h.customersCreated.Add(bg, 1)
	}
	if res.ticketCreated {
		h.ticketsCreated.Add(bg, 1, metric.WithAttributes(
			attribute.String("priority", string(domain.PriorityNormal)), attribute.String("channel", ChannelEmail)))
	}
	if res.statusChanged {
		h.statusChanged.Add(bg, 1, metric.WithAttributes(
			attribute.String("from", string(res.from)), attribute.String("to", string(res.to))))
	}
	if res.limit != "" {
		attrs := []any{"limit", res.limit}
		if res.customerID != "" {
			attrs = append(attrs, "customer_id", res.customerID)
		}
		h.d.Log.WarnContext(ctx, "an inbound email is over a limit for new tickets", attrs...)
	}
}

// process is the transaction of one message. The steps are the steps of D18.
func (h *ReceiveInboundEmailHandler) process(ctx context.Context, cmd ReceiveInboundEmail, m domain.InboundEmail, res *inboundResult) error {
	now := timestamp(h.d.Now)
	verified := m.SenderVerified()
	sender, _ := domain.Sender(m.From)
	since := now.Add(-domain.LimitWindow)

	// 0. An unverified sender: take the lock of the unverified limit before any
	// customer row lock, so each transaction takes the locks in the same order.
	// The lock stays until the commit, so one count is enough for the whole call.
	overUnverified := false
	if !verified {
		var err error
		if overUnverified, err = h.overUnverified(ctx, since); err != nil {
			return err
		}
	}

	// 1. Find the customer by the email key.
	cust, err := h.d.Customers.FindByEmail(ctx, domain.EmailKey(sender.Address))
	known := err == nil
	if err != nil && !errors.Is(err, customers.ErrNotFound) {
		return err
	}
	// 2. A sender with no customer row: an auto reply makes no customer, and an
	// unverified sender over the limit makes no customer.
	if !known {
		if m.AutoSubmitted {
			return h.finish(ctx, cmd, res, now, domain.OutcomeIgnoredAutoSubmitted)
		}
		if overUnverified {
			res.limit = domain.LimitUnverified
			return h.finish(ctx, cmd, res, now, domain.OutcomeLimited)
		}
		id, err := h.d.NewID()
		if err != nil {
			return fmt.Errorf("make the customer ID: %w", err)
		}
		c := domain.Customer{
			ID: id, Name: domain.InboundCustomerName(sender), Email: sender.Address, CreatedAt: now, UpdatedAt: now,
		}
		inserted, err := h.d.Store.InsertCustomerIfAbsent(ctx, c)
		if err != nil {
			return err
		}
		if inserted {
			if err := h.writeCustomerCreated(ctx, cmd, c.ID, now); err != nil {
				return err
			}
			res.newCustomer = true
		}
		if cust, err = h.d.Customers.FindByEmail(ctx, domain.EmailKey(sender.Address)); err != nil {
			return fmt.Errorf("read the customer: %w", err)
		}
	}
	res.customerID = cust.ID
	// 3. Lock the customer row. The checks of the duplicate and of the limits
	// then run one after the other for one sender.
	if cust, err = h.d.Customers.GetForUpdate(ctx, cust.ID); err != nil {
		return fmt.Errorf("lock the customer: %w", err)
	}
	// 4. A second copy of one email, for example from 2 support addresses.
	if m.MessageIDHeader != "" {
		exists, err := h.d.Store.HeaderKnown(ctx, cust.ID, m.MessageIDHeader)
		if err != nil {
			return err
		}
		if domain.DuplicateOf(m.MessageIDHeader, exists) {
			return h.finish(ctx, cmd, res, now, domain.OutcomeDuplicate)
		}
	}
	// 5. The thread. Only a verified sender can continue a ticket. A customer
	// that this call made has no ticket.
	var candidate *domain.Ticket
	if verified && !res.newCustomer {
		if candidate, err = h.findCandidate(ctx, m, cust.ID); err != nil {
			return err
		}
	}
	if candidate != nil {
		return h.addToTicket(ctx, cmd, m, res, now, *candidate, verified)
	}
	// 6. A new ticket: the auto reply rule, then the limits.
	if m.AutoSubmitted {
		return h.finish(ctx, cmd, res, now, domain.OutcomeIgnoredAutoSubmitted)
	}
	count, err := h.d.Store.CountEmailTickets(ctx, cust.ID, since, verified)
	if err != nil {
		return err
	}
	if domain.OverSenderLimit(count, h.d.MaxNewTicketsPerSender) {
		res.limit = domain.LimitSender
		return h.finish(ctx, cmd, res, now, domain.OutcomeLimited)
	}
	if overUnverified {
		res.limit = domain.LimitUnverified
		return h.finish(ctx, cmd, res, now, domain.OutcomeLimited)
	}
	return h.createTicket(ctx, cmd, m, res, now, cust, verified)
}

// overUnverified takes the lock of the unverified limit and tells whether the
// unverified tickets of the last hour are at the limit.
func (h *ReceiveInboundEmailHandler) overUnverified(ctx context.Context, since time.Time) (bool, error) {
	if err := h.d.Store.LockUnverified(ctx); err != nil {
		return false, err
	}
	n, err := h.d.Store.CountUnverifiedTickets(ctx, since)
	if err != nil {
		return false, err
	}
	return domain.OverUnverifiedLimit(false, n, h.d.MaxNewUnverifiedTickets), nil
}

// findCandidate finds the ticket that the message continues, and locks it. It
// returns nil if no ticket matches, or if the ticket is closed or has another
// customer after the lock (plan 033 D6 and D7).
func (h *ReceiveInboundEmailHandler) findCandidate(ctx context.Context, m domain.InboundEmail, customerID string) (*domain.Ticket, error) {
	keys := domain.ThreadKeys(m.InReplyTo, m.References)
	number, hasNumber := domain.SubjectTicketNumber(m.Subject)
	id, found, err := domain.FindThread(keys, number, hasNumber,
		func(v string) (string, bool, error) { return h.d.Store.TicketByHeader(ctx, customerID, v) },
		func(n int64) (string, bool, error) { return h.d.Store.TicketByNumber(ctx, customerID, n) })
	if err != nil || !found {
		return nil, err
	}
	t, err := h.d.Tickets.GetForUpdate(ctx, id)
	switch {
	case errors.Is(err, tickets.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("lock the ticket: %w", err)
	}
	if !domain.CandidateUsable(t, customerID) {
		return nil, nil
	}
	return &t, nil
}

// finish writes the row of the log for an outcome with no ticket.
func (h *ReceiveInboundEmailHandler) finish(ctx context.Context, cmd ReceiveInboundEmail, res *inboundResult, now time.Time, outcome string) error {
	res.outcome = outcome
	return h.record(ctx, cmd, *res, now)
}

// record writes the row of the log. A conflict means that another call
// processed the message, so the transaction rolls back.
func (h *ReceiveInboundEmailHandler) record(ctx context.Context, cmd ReceiveInboundEmail, res inboundResult, now time.Time) error {
	inserted, err := h.d.Store.Record(ctx, inbound.Entry{
		InboundMessageID: cmd.InboundMessageID, EventID: cmd.EventID, Outcome: res.outcome,
		TicketID: res.ticketID, MessageID: res.messageID, ProcessedAt: now,
	})
	if err != nil {
		return err
	}
	if !inserted {
		return errInboundProcessed
	}
	h.d.Tx.AfterCommit(ctx, func(context.Context) {
		h.d.NotifyEvents()
		h.d.NotifyAudit()
	})
	return nil
}

func (h *ReceiveInboundEmailHandler) actor() outbox.Actor { return outbox.ServiceActor(h.d.ClientID) }

func (h *ReceiveInboundEmailHandler) writeCustomerCreated(ctx context.Context, cmd ReceiveInboundEmail, customerID string, now time.Time) error {
	if err := h.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventCustomerCreated,
		Subject: domain.CustomerSubject(customerID),
		Data:    domain.CustomerCreatedData{CustomerID: customerID},
		Actor:   h.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	if err := h.d.Audit.Write(ctx, audit.Entry{
		Action:  ActionCustomerCreate,
		Result:  audit.Success,
		Target:  &audit.Target{Type: TargetCustomer, ID: customerID},
		Summary: "Customer created",
		Details: map[string]any{"channel": ChannelEmail, "inboundMessageId": cmd.InboundMessageID},
		Time:    now,
	}); err != nil {
		return &writeError{what: "audit entry", err: err}
	}
	return nil
}

// newMessage makes the ticket message of an inbound email.
func (h *ReceiveInboundEmailHandler) newMessage(m domain.InboundEmail, ticketID, customerID string, verified bool, now time.Time) (domain.TicketMessage, error) {
	id, err := h.d.NewID()
	if err != nil {
		return domain.TicketMessage{}, fmt.Errorf("make the message ID: %w", err)
	}
	body, truncated := domain.InboundBody(m)
	msg := domain.TicketMessage{
		ID: id, TicketID: ticketID, Kind: domain.KindCustomerEmail, CustomerID: &customerID, Body: body,
		BodyTruncated: truncated, SenderVerified: &verified, Attachments: domain.InboundAttachments(m),
		CreatedAt: now, UpdatedAt: now,
	}
	if m.MessageIDHeader != "" {
		header := m.MessageIDHeader
		msg.MessageIDHeader = &header
	}
	return msg, nil
}

// addToTicket adds the message to a ticket that the thread rules found. A
// pending or resolved ticket opens again, unless the email is an auto reply.
func (h *ReceiveInboundEmailHandler) addToTicket(ctx context.Context, cmd ReceiveInboundEmail, m domain.InboundEmail,
	res *inboundResult, now time.Time, t domain.Ticket, verified bool) error {
	msg, err := h.newMessage(m, t.ID, t.CustomerID, verified, now)
	if err != nil {
		return err
	}
	if err := h.d.Messages.Insert(ctx, msg); err != nil {
		return err
	}
	changed := []string{}
	if !m.AutoSubmitted && (t.Status == domain.StatusPending || t.Status == domain.StatusResolved) {
		updated := t
		updated.Status, updated.UpdatedAt = domain.StatusOpen, now
		// A ticket that opens again ends a pause of the resolution timer (D6). A
		// ticket that was resolved keeps its resolution time (D5).
		updated.ApplyStatusChange(t.Status, domain.StatusOpen, now)
		if err := h.d.Tickets.Update(ctx, updated); err != nil {
			return err
		}
		res.statusChanged, res.from, res.to = true, t.Status, domain.StatusOpen
		changed = append(changed, domain.FieldStatus)
	}
	if err := h.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventMessageReceived,
		Subject: domain.TicketSubject(t.ID),
		Data: domain.MessageReceivedData{
			TicketID: t.ID, Number: t.Number, MessageID: msg.ID, Channel: ChannelEmail, TicketCreated: false,
		},
		Actor: h.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	details := map[string]any{
		"channel": ChannelEmail, "messageId": msg.ID, "inboundMessageId": cmd.InboundMessageID, "changedFields": changed,
	}
	if res.statusChanged {
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventTicketStatusChanged,
			Subject: domain.TicketSubject(t.ID),
			Data: domain.TicketStatusChangedData{
				TicketID: t.ID, Number: t.Number, From: res.from, To: res.to,
			},
			Actor: h.actor(),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		details["from"], details["to"] = string(res.from), string(res.to)
	}
	if err := h.d.Audit.Write(ctx, audit.Entry{
		Action:  ActionTicketUpdate,
		Result:  audit.Success,
		Target:  &audit.Target{Type: TargetTicket, ID: t.ID},
		Summary: "Ticket updated",
		Details: details,
		Time:    now,
	}); err != nil {
		return &writeError{what: "audit entry", err: err}
	}
	res.outcome, res.ticketID, res.messageID = domain.OutcomeMessageAdded, t.ID, msg.ID
	return h.record(ctx, cmd, *res, now)
}

// createTicket makes a ticket with the channel email, and adds the message.
func (h *ReceiveInboundEmailHandler) createTicket(ctx context.Context, cmd ReceiveInboundEmail, m domain.InboundEmail,
	res *inboundResult, now time.Time, cust domain.Customer, verified bool) error {
	id, err := h.d.NewID()
	if err != nil {
		return fmt.Errorf("make the ticket ID: %w", err)
	}
	t := domain.Ticket{
		ID: id, Subject: domain.InboundTicketSubject(m.Subject), Status: domain.StatusOpen, Priority: domain.PriorityNormal,
		Channel: domain.ChannelEmail, CustomerID: cust.ID, CreatedAt: now, UpdatedAt: now,
	}
	policy, err := policyOf(ctx, h.d.SLA, t.Priority)
	if err != nil {
		return err
	}
	t.StartSla(policy)
	if t.Number, err = h.d.Tickets.Insert(ctx, t); err != nil {
		return err
	}
	msg, err := h.newMessage(m, t.ID, cust.ID, verified, now)
	if err != nil {
		return err
	}
	if err := h.d.Messages.Insert(ctx, msg); err != nil {
		return err
	}
	if err := h.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventTicketCreated,
		Subject: domain.TicketSubject(t.ID),
		Data: domain.TicketCreatedData{
			TicketID: t.ID, Number: t.Number, Status: t.Status, Priority: t.Priority, CustomerID: t.CustomerID,
		},
		Actor: h.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	if err := h.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventMessageReceived,
		Subject: domain.TicketSubject(t.ID),
		Data: domain.MessageReceivedData{
			TicketID: t.ID, Number: t.Number, MessageID: msg.ID, Channel: ChannelEmail, TicketCreated: true,
		},
		Actor: h.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	if err := h.d.Audit.Write(ctx, audit.Entry{
		Action:  ActionTicketCreate,
		Result:  audit.Success,
		Target:  &audit.Target{Type: TargetTicket, ID: t.ID},
		Summary: "Ticket created",
		Details: map[string]any{"channel": ChannelEmail, "messageId": msg.ID, "inboundMessageId": cmd.InboundMessageID},
		Time:    now,
	}); err != nil {
		return &writeError{what: "audit entry", err: err}
	}
	res.outcome, res.ticketID, res.messageID, res.ticketCreated = domain.OutcomeTicketCreated, t.ID, msg.ID, true
	return h.record(ctx, cmd, *res, now)
}

// errInboundProcessed means that another call wrote the row of the log first.
// The transaction rolls back and the call changes nothing.
var errInboundProcessed = errors.New("the inbound message was processed before")

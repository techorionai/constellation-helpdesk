package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/outbox"
	"github.com/techorionai/constellation-platform-go/transaction"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/challenges"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/ratelimit"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/internal/ports/webform"
)

// ChannelWeb is the channel value of a change that a web form request makes. It
// is in the details of the audit entries and in the metric attribute channel.
const ChannelWeb = "web"

// CodeRateLimited is the code of the 429 Problem of a limit.
const CodeRateLimited = "rate_limited"

// Window of the limits of the web form.
const (
	challengeWindow = time.Minute
	submitWindow    = time.Hour
)

// Outcomes of a challenge, of a submission, and of a limit. They are the values
// of the attribute outcome of the metrics, and of the attribute limit of a log
// record.
const (
	OutcomeChallengeIssued  = "issued"
	OutcomeChallengeLimited = "limited"

	OutcomeSubmitCreated       = "created"
	OutcomeSubmitHoneypot      = "honeypot"
	OutcomeSubmitInvalidProof  = "invalid_proof"
	OutcomeSubmitInvalid       = "invalid"
	OutcomeSubmitLimitedIP     = "limited_ip"
	OutcomeSubmitLimitedSender = "limited_sender"
	OutcomeSubmitLimitedGlobal = "limited_global"

	limitSender = "sender"
	limitGlobal = "global"
)

// WebFormDeps are the dependencies of the web form commands.
type WebFormDeps struct {
	// Key is the key of the HMAC of the challenges. It has 32 bytes or more.
	Key []byte
	// MaxNumber is the highest number of a challenge.
	MaxNumber int
	// TTL is the life of a challenge.
	TTL time.Duration
	// ChallengeIPLimit and SubmitIPLimit are the limits for each client IP.
	ChallengeIPLimit int
	SubmitIPLimit    int
	// MaxNewTicketsPerSender and MaxNewTickets are the limits of the web tickets
	// in one hour (D5).
	MaxNewTicketsPerSender int
	MaxNewTickets          int

	Limiter    ratelimit.Limiter
	Challenges challenges.Store
	Store      webform.Store
	Customers  customers.Repository
	Tickets    tickets.Repository
	Messages   messages.Repository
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

func (d *WebFormDeps) check() error {
	if d.Limiter == nil || d.Challenges == nil || d.Store == nil || d.Customers == nil || d.Tickets == nil || d.Messages == nil ||
		d.SLA == nil || d.Tx == nil || d.Events == nil || d.Audit == nil || d.ClientID == "" {
		return errors.New("make the web form command: the limiter, the stores, the SLA store, the transactor, the event writer, the audit writer, and the client ID are required")
	}
	if len(d.Key) < domain.MinChallengeKeyLength {
		return errors.New("make the web form command: the challenge key is too short")
	}
	if d.MaxNumber < 1 || d.TTL <= 0 || d.ChallengeIPLimit < 1 || d.SubmitIPLimit < 1 || d.MaxNewTicketsPerSender < 1 || d.MaxNewTickets < 1 {
		return errors.New("make the web form command: the numbers and the limits must be 1 or more")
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

// WebForm holds the use cases of the two public operations of the web form.
type WebForm struct {
	d                WebFormDeps
	challenges       metric.Int64Counter
	submissions      metric.Int64Counter
	customersCreated metric.Int64Counter
	ticketsCreated   metric.Int64Counter
}

// NewWebForm makes the use cases.
func NewWebForm(d WebFormDeps) (*WebForm, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	m := otel.Meter("helpdesk")
	ch, err := m.Int64Counter("constellation.helpdesk.webform.challenges",
		metric.WithUnit("{challenge}"), metric.WithDescription("Web form challenge requests, by outcome."))
	if err != nil {
		return nil, fmt.Errorf("make the web form challenge counter: %w", err)
	}
	sub, err := m.Int64Counter("constellation.helpdesk.webform.submissions",
		metric.WithUnit("{submission}"), metric.WithDescription("Web form submissions, by outcome."))
	if err != nil {
		return nil, fmt.Errorf("make the web form submission counter: %w", err)
	}
	cust, err := m.Int64Counter("constellation.helpdesk.customers.created",
		metric.WithUnit("{customer}"), metric.WithDescription("Customers that the service created."))
	if err != nil {
		return nil, fmt.Errorf("make the customer counter: %w", err)
	}
	created, err := m.Int64Counter("constellation.helpdesk.tickets.created",
		metric.WithUnit("{ticket}"), metric.WithDescription("Tickets that the service created."))
	if err != nil {
		return nil, fmt.Errorf("make the ticket counter: %w", err)
	}
	return &WebForm{d: d, challenges: ch, submissions: sub, customersCreated: cust, ticketsCreated: created}, nil
}

func (w *WebForm) countChallenge(ctx context.Context, outcome string) {
	w.challenges.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

func (w *WebForm) countSubmission(ctx context.Context, outcome string) {
	w.submissions.Add(context.WithoutCancel(ctx), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// CountInvalid counts a submission that the handler refused: the body was not
// valid.
func (w *WebForm) CountInvalid(ctx context.Context) { w.countSubmission(ctx, OutcomeSubmitInvalid) }

// rateLimited makes the 429 error. The problem does not give the limit or the
// key.
func rateLimited(retryAfter time.Duration) error {
	p := apperrors.NewProblem(429, CodeRateLimited, "Too many requests.")
	p.RetryAfter = retryAfter
	return p
}

// allow counts one request. It returns a 429 error if the request is over the
// limit, and a 503 error if the counter does not answer (fail closed).
func (w *WebForm) allow(ctx context.Context, bucket string, ip netip.Addr, limit int, window time.Duration) (limited bool, err error) {
	dec, err := w.d.Limiter.Allow(ctx, bucket, domain.ClientKey(ip), limit, window)
	if err != nil {
		w.d.Log.ErrorContext(ctx, "the web form rate limit store does not answer", "bucket", bucket)
		return false, apperrors.NewUnavailable()
	}
	if !dec.Allowed {
		return true, rateLimited(dec.RetryAfter)
	}
	return false, nil
}

// LimitChallenge counts one challenge request for the client IP address.
func (w *WebForm) LimitChallenge(ctx context.Context, ip netip.Addr) error {
	limited, err := w.allow(ctx, "webform_challenge", ip, w.d.ChallengeIPLimit, challengeWindow)
	if limited {
		w.countChallenge(ctx, OutcomeChallengeLimited)
	}
	return err
}

// LimitSubmit counts one submission for the client IP address.
func (w *WebForm) LimitSubmit(ctx context.Context, ip netip.Addr) error {
	limited, err := w.allow(ctx, "webform_submit", ip, w.d.SubmitIPLimit, submitWindow)
	if limited {
		w.countSubmission(ctx, OutcomeSubmitLimitedIP)
	}
	return err
}

// NewChallenge makes a challenge.
func (w *WebForm) NewChallenge(ctx context.Context) (domain.WebFormChallenge, error) {
	c, err := domain.NewWebFormChallenge(w.d.Key, w.d.MaxNumber, w.d.Now().Add(w.d.TTL))
	if err != nil {
		return domain.WebFormChallenge{}, err
	}
	w.countChallenge(ctx, OutcomeChallengeIssued)
	return c, nil
}

func invalidProof() error {
	return &apperrors.ValidationError{Code: domain.CodeInvalidProof}
}

// webFormResult is the state of one run of the transaction.
type webFormResult struct {
	newCustomer bool
	ticketID    string
	limit       string
}

// errWebLimited is the error inside the transaction of a request that is over a
// limit of PostgreSQL. It rolls back the transaction.
var errWebLimited = errors.New("the web form request is over a limit")

// Submit does the steps 6 to 8 of D16 and then makes the ticket. The input is
// valid. A nil result means 202.
func (w *WebForm) Submit(ctx context.Context, in domain.WebFormInput) error {
	now := timestamp(w.d.Now)
	// 6. The proof. A challenge works one time.
	challenge, left, err := domain.CheckWebFormProof(w.d.Key, w.d.MaxNumber, w.d.TTL, now, in.Proof)
	if err != nil {
		w.countSubmission(ctx, OutcomeSubmitInvalidProof)
		return invalidProof()
	}
	first, err := w.d.Challenges.Use(ctx, challenge, left)
	if err != nil {
		w.d.Log.ErrorContext(ctx, "the web form challenge store does not answer")
		return apperrors.NewUnavailable()
	}
	if !first {
		w.countSubmission(ctx, OutcomeSubmitInvalidProof)
		return invalidProof()
	}
	// 7. The hidden field. The response is the same as for a valid request.
	if in.HoneypotFilled() {
		w.countSubmission(ctx, OutcomeSubmitHoneypot)
		return nil
	}
	// 8. The limits of PostgreSQL, then the ticket.
	var res webFormResult
	err = w.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		res = webFormResult{}
		return w.process(ctx, in, now, &res)
	}, transaction.Name("submit_web_form"))
	switch {
	case errors.Is(err, errWebLimited):
		outcome := OutcomeSubmitLimitedSender
		if res.limit == limitGlobal {
			outcome = OutcomeSubmitLimitedGlobal
		}
		w.countSubmission(ctx, outcome)
		w.d.Log.WarnContext(ctx, "a web form request is over a limit for new tickets", "limit", res.limit)
		return rateLimited(time.Hour)
	case err != nil:
		return w.failure(ctx, err)
	}
	bg := context.WithoutCancel(ctx)
	w.countSubmission(ctx, OutcomeSubmitCreated)
	if res.newCustomer {
		w.customersCreated.Add(bg, 1)
	}
	w.ticketsCreated.Add(bg, 1, metric.WithAttributes(
		attribute.String("priority", string(domain.PriorityNormal)), attribute.String("channel", ChannelWeb)))
	return nil
}

// failure maps an error of the store or of a writer. A database error gives 503.
func (w *WebForm) failure(ctx context.Context, err error) error {
	if mapped := writeFailure(ctx, w.d.Log, err); mapped != nil {
		return mapped
	}
	if errors.Is(err, webform.ErrUnavailable) || errors.Is(err, tickets.ErrUnavailable) || errors.Is(err, sla.ErrUnavailable) ||
		errors.Is(err, customers.ErrUnavailable) || errors.Is(err, messages.ErrUnavailable) || w.d.Store.Unavailable(err) {
		return apperrors.NewUnavailable()
	}
	return fmt.Errorf("submit web form: %w", err)
}

func (w *WebForm) actor() outbox.Actor { return outbox.ServiceActor(w.d.ClientID) }

// process is the transaction of one request.
func (w *WebForm) process(ctx context.Context, in domain.WebFormInput, now time.Time, res *webFormResult) error {
	key := domain.EmailKey(in.Email)
	cust, err := w.d.Customers.FindByEmail(ctx, key)
	if err != nil && !errors.Is(err, customers.ErrNotFound) {
		return err
	}
	if errors.Is(err, customers.ErrNotFound) {
		id, err := w.d.NewID()
		if err != nil {
			return fmt.Errorf("make the customer ID: %w", err)
		}
		c := domain.Customer{ID: id, Name: in.Name, Email: in.Email, CreatedAt: now, UpdatedAt: now}
		inserted, err := w.d.Store.InsertCustomerIfAbsent(ctx, c)
		if err != nil {
			return err
		}
		if inserted {
			if err := w.writeCustomerCreated(ctx, c.ID, now); err != nil {
				return err
			}
			res.newCustomer = true
		}
		if cust, err = w.d.Customers.FindByEmail(ctx, key); err != nil {
			return fmt.Errorf("read the customer: %w", err)
		}
	}
	// Lock the customer row. The count of the limit then runs one after the
	// other for one address. Then take the lock of the global limit.
	if cust, err = w.d.Customers.GetForUpdate(ctx, cust.ID); err != nil {
		return fmt.Errorf("lock the customer: %w", err)
	}
	since := now.Add(-time.Hour)
	n, err := w.d.Store.CountCustomerTickets(ctx, cust.ID, since)
	if err != nil {
		return err
	}
	if n >= w.d.MaxNewTicketsPerSender {
		res.limit = limitSender
		return errWebLimited
	}
	if err := w.d.Store.LockGlobal(ctx); err != nil {
		return err
	}
	total, err := w.d.Store.CountTickets(ctx, since)
	if err != nil {
		return err
	}
	if total >= w.d.MaxNewTickets {
		res.limit = limitGlobal
		return errWebLimited
	}
	return w.createTicket(ctx, in, now, cust, res)
}

func (w *WebForm) writeCustomerCreated(ctx context.Context, customerID string, now time.Time) error {
	if err := w.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventCustomerCreated,
		Subject: domain.CustomerSubject(customerID),
		Data:    domain.CustomerCreatedData{CustomerID: customerID},
		Actor:   w.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	if err := w.d.Audit.Write(ctx, audit.Entry{
		Action:  ActionCustomerCreate,
		Result:  audit.Success,
		Target:  &audit.Target{Type: TargetCustomer, ID: customerID},
		Summary: "Customer created",
		Details: map[string]any{"channel": ChannelWeb},
		Time:    now,
	}); err != nil {
		return &writeError{what: "audit entry", err: err}
	}
	return nil
}

// createTicket makes a ticket with the channel web and its first message.
func (w *WebForm) createTicket(ctx context.Context, in domain.WebFormInput, now time.Time, cust domain.Customer, res *webFormResult) error {
	id, err := w.d.NewID()
	if err != nil {
		return fmt.Errorf("make the ticket ID: %w", err)
	}
	t := domain.Ticket{
		ID: id, Subject: in.Subject, Status: domain.StatusOpen, Priority: domain.PriorityNormal,
		Channel: domain.ChannelWeb, CustomerID: cust.ID, CreatedAt: now, UpdatedAt: now,
	}
	policy, err := policyOf(ctx, w.d.SLA, t.Priority)
	if err != nil {
		return err
	}
	t.StartSla(policy)
	if t.Number, err = w.d.Tickets.Insert(ctx, t); err != nil {
		return err
	}
	msgID, err := w.d.NewID()
	if err != nil {
		return fmt.Errorf("make the message ID: %w", err)
	}
	verified := false
	customerID := cust.ID
	msg := domain.TicketMessage{
		ID: msgID, TicketID: t.ID, Kind: domain.KindCustomerWeb, CustomerID: &customerID, Body: in.Text,
		SenderVerified: &verified, Attachments: []domain.Attachment{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.d.Messages.Insert(ctx, msg); err != nil {
		return err
	}
	if err := w.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventTicketCreated,
		Subject: domain.TicketSubject(t.ID),
		Data: domain.TicketCreatedData{
			TicketID: t.ID, Number: t.Number, Status: t.Status, Priority: t.Priority, CustomerID: t.CustomerID,
		},
		Actor: w.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	if err := w.d.Events.Write(ctx, outbox.Event{
		Type:    domain.EventMessageReceived,
		Subject: domain.TicketSubject(t.ID),
		Data: domain.MessageReceivedData{
			TicketID: t.ID, Number: t.Number, MessageID: msg.ID, Channel: ChannelWeb, TicketCreated: true,
		},
		Actor: w.actor(),
	}); err != nil {
		return &writeError{what: "event", err: err}
	}
	if err := w.d.Audit.Write(ctx, audit.Entry{
		Action:  ActionTicketCreate,
		Result:  audit.Success,
		Target:  &audit.Target{Type: TargetTicket, ID: t.ID},
		Summary: "Ticket created",
		Details: map[string]any{"channel": ChannelWeb, "messageId": msg.ID},
		Time:    now,
	}); err != nil {
		return &writeError{what: "audit entry", err: err}
	}
	res.ticketID = t.ID
	w.d.Tx.AfterCommit(ctx, func(context.Context) {
		w.d.NotifyEvents()
		w.d.NotifyAudit()
	})
	return nil
}

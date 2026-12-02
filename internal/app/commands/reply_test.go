package commands_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/techorionai/constellation-platform-go/audit"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

// metricReader reads the metrics of the tests of this package. The provider is
// set before the first command makes its instruments.
var metricReader = sdkmetric.NewManualReader()

func init() {
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(metricReader)))
}

const replyID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e20"

type replyFixture struct {
	tickets   *mock.Tickets
	customers *mock.Customers
	messages  *mock.Messages
	tx        *platformmock.Transactor
	events    *platformmock.OutboxWriter
	audit     *platformmock.AuditWriter
	notified  int
	reply     *commands.ReplyToTicketHandler
}

func openTicket() domain.Ticket {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	return domain.Ticket{
		ID: ticketID, Number: 42, Subject: "Printer", Status: domain.StatusOpen, Priority: domain.PriorityNormal,
		Channel: domain.ChannelAPI, CustomerID: customerID, CreatedAt: now, UpdatedAt: now,
	}
}

func newReplyFixture(t *testing.T) *replyFixture {
	t.Helper()
	f := &replyFixture{
		tickets: &mock.Tickets{}, customers: &mock.Customers{}, messages: &mock.Messages{},
		tx: &platformmock.Transactor{}, events: &platformmock.OutboxWriter{}, audit: &platformmock.AuditWriter{},
	}
	f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) { return openTicket(), nil }
	f.customers.GetFunc = func(context.Context, string) (domain.Customer, error) {
		return domain.Customer{ID: customerID, Name: "Ada", Email: "ada@example.com"}, nil
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 123456789, time.UTC) }
	refusals, err := commands.NewRefusals(commands.RefusalsDeps{
		Tx: f.tx, Writer: f.audit, Limiter: commands.NewRefusedLimiter(60, nil), Log: log, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.reply, err = commands.NewReplyToTicket(commands.ReplyDeps{
		Tickets: f.tickets, Customers: f.customers, Messages: f.messages, Tx: f.tx, Events: f.events, Audit: f.audit,
		Refusals: refusals, NotifyReply: func() { f.notified++ }, Log: log, Now: now,
		NewID: func() (string, error) { return replyID, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func doReply(f *replyFixture, ctx context.Context, text string, key *string) (domain.TicketMessage, error) {
	return f.reply.Execute(ctx, commands.ReplyToTicket{
		TicketID: ticketID, Input: domain.ReplyInput{Text: text}, IdempotencyKey: key, Principal: agent,
	})
}

// U9: the reply with a text of 0, 1, 65536, and 65537 characters.
func TestU9_ReplyText(t *testing.T) {
	for _, tc := range []struct {
		n  int
		ok bool
	}{{0, false}, {1, true}, {65536, true}, {65537, false}} {
		f := newReplyFixture(t)
		m, err := doReply(f, context.Background(), strings.Repeat("a", tc.n), nil)
		if tc.ok {
			if err != nil || m.ID != replyID || m.DeliveryStatus != domain.DeliveryPending || m.Kind != domain.KindAgentReply {
				t.Fatalf("%d characters: message = %+v, error = %v", tc.n, m, err)
			}
			if len(f.events.Events()) != 1 || len(f.audit.Entries()) != 1 || f.notified != 1 {
				t.Fatalf("%d characters: events = %d, entries = %d, notified = %d", tc.n, len(f.events.Events()), len(f.audit.Entries()), f.notified)
			}
			continue
		}
		ve, isValidation := apperrors.AsValidationError(err)
		if !isValidation || ve.Code != "validation_failed" {
			t.Fatalf("%d characters: error = %v", tc.n, err)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Action != commands.ActionTicketReply ||
			entries[0].Details["code"] != "validation_failed" {
			t.Fatalf("%d characters: entries = %+v", tc.n, entries)
		}
		if len(f.messages.Inserted()) != 0 || len(f.events.Events()) != 0 {
			t.Fatalf("%d characters: an invalid request must not change data", tc.n)
		}
	}
}

// U10: a reply on a closed ticket gives 409 ticket_closed and an invalid entry.
func TestU10_ReplyOnClosedTicket(t *testing.T) {
	f := newReplyFixture(t)
	f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
		tk := openTicket()
		tk.Status = domain.StatusClosed
		return tk, nil
	}
	_, err := doReply(f, context.Background(), "Hello", nil)
	pe := problem(t, err)
	if pe.Status != http.StatusConflict || pe.Code != "ticket_closed" || pe.RetryAfter != 0 {
		t.Fatalf("problem = %+v", pe)
	}
	entries := f.audit.Entries()
	if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Details["code"] != "ticket_closed" ||
		entries[0].Target == nil || entries[0].Target.ID != ticketID {
		t.Fatalf("entries = %+v", entries)
	}
	if len(f.messages.Inserted()) != 0 || len(f.events.Events()) != 0 {
		t.Fatal("a reply on a closed ticket must not change data")
	}
}

func TestReplyUnknownTicket(t *testing.T) {
	f := newReplyFixture(t)
	f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) { return domain.Ticket{}, tickets.ErrNotFound }
	_, err := doReply(f, context.Background(), "Hello", nil)
	if pe := problem(t, err); pe.Status != http.StatusNotFound || pe.Code != "ticket_not_found" {
		t.Fatalf("problem = %+v", pe)
	}
	if entries := f.audit.Entries(); len(entries) != 1 || entries[0].Result != audit.Invalid {
		t.Fatalf("entries = %+v", entries)
	}
}

// U17: the command keeps the data of the email request. A later change of the
// ticket or of the customer does not change it.
func TestU17_EmailRequestIsFixed(t *testing.T) {
	f := newReplyFixture(t)
	f.messages.ThreadHeadersFunc = func(context.Context, string) ([]domain.ThreadHeader, error) {
		return []domain.ThreadHeader{{Kind: domain.KindCustomerEmail, Value: "<c1@customer.test>"}}, nil
	}
	if _, err := doReply(f, context.Background(), "Hello", nil); err != nil {
		t.Fatal(err)
	}
	stored := f.messages.Inserted()[0]
	if stored.EmailRequest == nil {
		t.Fatal("the reply has no email request")
	}
	req := stored.EmailRequest
	if req.To != "ada@example.com" || req.Subject != "Re: Printer [#42]" || req.InReplyTo != "<c1@customer.test>" ||
		len(req.References) != 1 || req.References[0] != "<c1@customer.test>" {
		t.Fatalf("email request = %+v", req)
	}
	if stored.NextAttemptAt == nil || !stored.NextAttemptAt.Equal(stored.CreatedAt) || stored.DeliveryStatus != domain.DeliveryPending {
		t.Fatalf("stored = %+v", stored)
	}
	if stored.AuthorID == nil || *stored.AuthorID != agent.ID || stored.Body != "Hello" {
		t.Fatalf("stored = %+v", stored)
	}
}

// The key of the request: a new key reserves a row, a known key with the same
// hash returns the first reply, and a known key with another hash gives 422.
func TestReplyIdempotencyKey(t *testing.T) {
	key := "key-1"
	first := domain.TicketMessage{ID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e99", TicketID: ticketID, Kind: domain.KindAgentReply, Body: "Hello"}
	known := func(f *replyFixture, hash []byte) {
		f.messages.ReserveKeyFunc = func(context.Context, string, string, []byte, string, time.Time) (bool, error) { return false, nil }
		f.messages.GetKeyFunc = func(context.Context, string, string) (messages.KeyRow, error) {
			return messages.KeyRow{RequestHash: hash, ReplyID: first.ID}, nil
		}
		f.messages.GetFunc = func(context.Context, string) (domain.TicketMessage, error) { return first, nil }
	}
	t.Run("same request", func(t *testing.T) {
		f := newReplyFixture(t)
		known(f, domain.ReplyRequestHash(ticketID, "Hello"))
		// The ticket is closed now. The key still returns the first reply.
		f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
			tk := openTicket()
			tk.Status = domain.StatusClosed
			return tk, nil
		}
		m, err := doReply(f, context.Background(), "Hello", &key)
		if err != nil || m.ID != first.ID {
			t.Fatalf("message = %+v, error = %v", m, err)
		}
		if len(f.messages.Inserted()) != 0 || len(f.events.Events()) != 0 || len(f.audit.Entries()) != 0 {
			t.Fatal("a repeat of a request must not change data")
		}
	})
	t.Run("other body", func(t *testing.T) {
		f := newReplyFixture(t)
		known(f, domain.ReplyRequestHash(ticketID, "Hello"))
		_, err := doReply(f, context.Background(), "Other", &key)
		ve, ok := apperrors.AsValidationError(err)
		if !ok || ve.Code != "idempotency_key_reused" {
			t.Fatalf("error = %v", err)
		}
		if entries := f.audit.Entries(); len(entries) != 1 || entries[0].Result != audit.Invalid ||
			entries[0].Details["code"] != "idempotency_key_reused" {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("key that is not valid", func(t *testing.T) {
		f := newReplyFixture(t)
		bad := "a\nb"
		_, err := doReply(f, context.Background(), "Hello", &bad)
		if pe := problem(t, err); pe.Status != http.StatusBadRequest {
			t.Fatalf("problem = %+v", pe)
		}
	})
	t.Run("lock timeout at the key row", func(t *testing.T) {
		f := newReplyFixture(t)
		lockErr := &pgconn.PgError{Code: "55P03"}
		f.messages.LockTimeoutMatches = func(err error) bool { return errors.Is(err, lockErr) }
		f.messages.ReserveKeyFunc = func(context.Context, string, string, []byte, string, time.Time) (bool, error) { return false, lockErr }
		_, err := doReply(f, context.Background(), "Hello", &key)
		pe := problem(t, err)
		if pe.Status != http.StatusConflict || pe.Code != "idempotency_request_in_progress" || pe.RetryAfter != time.Second {
			t.Fatalf("problem = %+v", pe)
		}
	})
	t.Run("lock timeout at the ticket row", func(t *testing.T) {
		f := newReplyFixture(t)
		lockErr := &pgconn.PgError{Code: "55P03"}
		f.messages.LockTimeoutMatches = func(err error) bool { return errors.Is(err, lockErr) }
		f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) { return domain.Ticket{}, lockErr }
		_, err := doReply(f, context.Background(), "Hello", nil)
		pe := problem(t, err)
		if pe.Status != http.StatusServiceUnavailable || pe.RetryAfter != time.Second {
			t.Fatalf("problem = %+v", pe)
		}
	})
}

func replyCreated(t *testing.T, channel string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	want := attribute.NewSet(attribute.String("channel", channel))
	var total int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if m.Name != "constellation.helpdesk.replies.created" || !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				if dp.Attributes.Equals(&want) {
					total += dp.Value
				}
			}
		}
	}
	return total
}

// U18: the metric constellation.helpdesk.replies.created has the attribute
// channel: api for a REST reply and mcp for a tool call. The audit entry has the
// same value.
func TestU18_ReplyMetricChannel(t *testing.T) {
	api, mcp := replyCreated(t, "api"), replyCreated(t, "mcp")
	f := newReplyFixture(t)
	if _, err := doReply(f, context.Background(), "Hello", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := doReply(f, commands.WithChannel(context.Background(), commands.ChannelMCP), "Hello", nil); err != nil {
		t.Fatal(err)
	}
	if got := replyCreated(t, "api") - api; got != 1 {
		t.Errorf("api replies = %d, want 1", got)
	}
	if got := replyCreated(t, "mcp") - mcp; got != 1 {
		t.Errorf("mcp replies = %d, want 1", got)
	}
	entries := f.audit.Entries()
	if len(entries) != 2 || entries[0].Details["channel"] != "api" || entries[1].Details["channel"] != "mcp" ||
		entries[0].Details["messageId"] != replyID || entries[0].Action != commands.ActionTicketReply {
		t.Fatalf("entries = %+v", entries)
	}
	if strings.Contains(entries[0].Summary, "Hello") {
		t.Fatal("the audit entry has the text of the reply")
	}
}

//go:build integration

package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/clients/email"
	"go.opentelemetry.io/otel/attribute"

	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// inboundAddr is the support address of the inbound tests. A message goes to the
// service only if this address is an envelope recipient.
const inboundAddr = "inbound@helpdesk.test"

// Names of the metrics of the inbound path.
const (
	metricInboundMessages = "constellation.helpdesk.inbound.messages"
	metricReadErrors      = "constellation.helpdesk.inbound.read_errors"
	metricCustomers       = "constellation.helpdesk.customers.created"
	metricTickets         = "constellation.helpdesk.tickets.created"
	metricStatus          = "constellation.helpdesk.tickets.status_changed"
)

// Event types and audit actions of the inbound path.
const (
	eventCustomerCreated = "helpdesk.customer.created"
	eventTicketCreated   = "helpdesk.ticket.created"
	eventMessageReceived = "helpdesk.message.received"
	eventStatusChanged   = "helpdesk.ticket.status_changed"
	actionCustomerCreate = "helpdesk:customer:create"
)

// inboundFixture is a service with the inbound path on, a local email server,
// and the readers of the two streams of the service.
type inboundFixture struct {
	srv    *testserver.Server
	in     *testserver.InboundServer
	token  string
	events *testserver.StreamReader
	audits *testserver.StreamReader
	logs   *testserver.LogCapture
}

// newInboundFixture starts a service that reads inbound messages from a local
// server. The readers start before the service, so that they see its entries.
func newInboundFixture(t *testing.T, opts ...testserver.Option) inboundFixture {
	t.Helper()
	events, audits := readers(t)
	in := env.NewInboundServer(t)
	logger, capture := testserver.NewLogCapture()
	all := append([]testserver.Option{testserver.WithInbound(in, inboundAddr), testserver.WithLogger(logger)}, opts...)
	srv := started(t, all...)
	return inboundFixture{srv: srv, in: in, token: agentToken(t), events: events, audits: audits, logs: capture}
}

// sender returns a new address of a customer.
func sender() string { return fmt.Sprintf("cust-%s@customer.test", uuid.NewString()[:8]) }

// mail makes a message from the sender to the support address.
func (f inboundFixture) mail(from, subject, text string) testserver.InboundMessage {
	return testserver.NewInboundMessage(from, inboundAddr, subject, text)
}

// withHeader gives the message a Message-ID header value.
func withHeader(m testserver.InboundMessage) testserver.InboundMessage {
	h := fmt.Sprintf("<%s@customer.test>", uuid.NewString())
	m.MessageIdHeader = &h
	return m
}

// deliver makes the message available on the local server, and writes its event
// to the stream of the email service. It returns the ID of the message.
func (f inboundFixture) deliver(t *testing.T, m testserver.InboundMessage) string {
	t.Helper()
	id := f.in.Add(m)
	env.PublishInbound(t, m)
	return id
}

// outcome waits for the row of the processed log of a message, and returns the
// outcome.
func (f inboundFixture) outcome(t *testing.T, id string) string {
	t.Helper()
	return waitOutcome(t, f.srv, id, 90*time.Second)
}

func waitOutcome(t *testing.T, srv *testserver.Server, id string, limit time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		var outcome string
		err := srv.Pool(t).QueryRow(context.Background(),
			`SELECT outcome FROM inbound_emails WHERE inbound_message_id = $1`, id).Scan(&outcome)
		if err == nil {
			return outcome
		}
		if time.Now().After(deadline) {
			t.Fatalf("the inbound message %s has no row in the log after %s", id, limit)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// wantOutcome waits for the outcome of a message and checks it.
func (f inboundFixture) wantOutcome(t *testing.T, id, want string) {
	t.Helper()
	if got := f.outcome(t, id); got != want {
		t.Fatalf("outcome of %s = %q, want %q", id, got, want)
	}
}

// ticketOf returns the ticket that the log row of a message names.
func (f inboundFixture) ticketOf(t *testing.T, id string) ticket {
	t.Helper()
	var ticketID string
	if err := f.srv.Pool(t).QueryRow(context.Background(),
		`SELECT ticket_id::text FROM inbound_emails WHERE inbound_message_id = $1`, id).Scan(&ticketID); err != nil {
		t.Fatalf("the log row of %s has no ticket: %v", id, err)
	}
	return f.getTicket(t, ticketID)
}

func (f inboundFixture) getTicket(t *testing.T, id string) ticket {
	t.Helper()
	resp := f.srv.Do(t, http.MethodGet, "/v1/tickets/"+id, f.token, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("get ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

func (f inboundFixture) messages(t *testing.T, ticketID string) []message {
	t.Helper()
	resp := listMessages(t, f.srv, f.token, ticketID, "")
	if resp.Status != http.StatusOK {
		t.Fatalf("list messages: status = %d, body = %s", resp.Status, resp.Body)
	}
	var page messagePage
	resp.JSON(t, &page)
	return page.Items
}

// numberOf counts the tickets in the database of the service.
func (f inboundFixture) tickets(t *testing.T) int {
	t.Helper()
	return count(t, f.srv, `SELECT count(*) FROM tickets`)
}

func (f inboundFixture) customers(t *testing.T) int {
	t.Helper()
	return count(t, f.srv, `SELECT count(*) FROM customers`)
}

// eventsOf returns the events of a type.
func eventsOf(evs []testserver.CloudEvent, typ string) []testserver.CloudEvent {
	var out []testserver.CloudEvent
	for _, ev := range evs {
		if ev.Type == typ {
			out = append(out, ev)
		}
	}
	return out
}

// waitEventsOf waits until the stream has n events of a type for a subject, and
// returns them. An empty subject matches each subject.
func waitEventsOf(t *testing.T, r *testserver.StreamReader, typ, subject string, n int) []testserver.CloudEvent {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var out []testserver.CloudEvent
		for _, ev := range eventsOf(r.Events(), typ) {
			if subject == "" || ev.Subject == subject {
				out = append(out, ev)
			}
		}
		if len(out) >= n {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stream has %d events of the type %s for %q after 30 seconds, want %d", len(out), typ, subject, n)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// waitAudits waits until the audit stream has n entries of an action for a
// target, and returns them.
func waitAudits(t *testing.T, r *testserver.StreamReader, action, targetID string, n int) []testserver.AuditEntry {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var out []testserver.AuditEntry
		for _, e := range testserver.Audit(t, r.Events()) {
			if e.Entry.Action == action && e.Entry.Target != nil && (targetID == "" || e.Entry.Target.ID == targetID) {
				out = append(out, e)
			}
		}
		if len(out) >= n {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("the audit stream has %d entries of %s for %q after 30 seconds, want %d", len(out), action, targetID, n)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// inboundCount reads the counter of the inbound messages for an outcome.
func inboundCount(t *testing.T, outcome string) int64 {
	t.Helper()
	return counterValue(t, metricInboundMessages, attribute.String("outcome", outcome))
}

// pending returns the number of pending messages of a group of the stream of the
// email service.
func pending(t *testing.T, group string) int64 {
	t.Helper()
	c := env.ValkeyAdmin(t)
	arr, err := c.Do(context.Background(), c.B().Xpending().Key(testserver.EmailStream).Group(group).Build()).ToArray()
	if err != nil || len(arr) == 0 {
		t.Fatalf("XPENDING of %s: %v", group, err)
	}
	n, err := arr[0].AsInt64()
	if err != nil {
		t.Fatalf("XPENDING of %s: %v", group, err)
	}
	return n
}

// waitPending waits until the group has n pending messages.
func waitPending(t *testing.T, group string, n int64, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		if got := pending(t, group); got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the group %s has %d pending messages after %s, want %d", group, pending(t, group), limit, n)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// emailClient makes a client of the email API with the scopes. The base URL is
// the local server.
func emailClient(t *testing.T, in *testserver.InboundServer, scopes ...string) *email.ClientWithResponses {
	t.Helper()
	c, err := email.New(email.Config{URL: in.URL, Timeout: 10 * time.Second, AllowInsecureHTTP: true},
		env.Source(t, "helpdesk"), scopes)
	if err != nil {
		t.Fatalf("make the email client: %v", err)
	}
	return c
}

// assertNoText checks that none of the markers is in the text. The events and the
// audit entries of the inbound path have no address, no subject, and no text.
func assertNoText(t *testing.T, what, text string, markers ...string) {
	t.Helper()
	for _, m := range markers {
		if m != "" && strings.Contains(text, m) {
			t.Errorf("%s has the text %q", what, m)
		}
	}
}

// assertJSONFields checks that the JSON object has the fields with the values.
func assertJSONFields(t *testing.T, raw []byte, want map[string]any) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%s is not a JSON object: %v", raw, err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %s of %s = %v, want %v", k, raw, got[k], v)
		}
	}
}

//go:build integration

package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/techorionai/constellation-platform-go/clients/email"
	valkeygo "github.com/valkey-io/valkey-go"
	"go.opentelemetry.io/otel/attribute"

	"github.com/techorionai/constellation-helpdesk/internal/adapters/emailservice"
	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/internal/ports/inboundmail"
	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// I1: the migration 0004 on a database of v0.7.0. The table exists, the tables
// of v0.7.0 keep their rows, and the code of v0.7.0 still writes to them.
func TestInbound_I1_Migration(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada-inbound-i1@example.com")
	pool := srv.Pool(t)
	run := func(name string) {
		sql, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// Go back to the schema of v0.7.0.
	run("0004_inbound_emails.down.sql")
	var table *string
	if err := pool.QueryRow(context.Background(), `SELECT to_regclass('inbound_emails')::text`).Scan(&table); err != nil || table != nil {
		t.Fatalf("the table inbound_emails exists after the down migration: %v, %v", table, err)
	}
	tk := mustTicket(t, srv, token, c.ID, "Old ticket", nil)
	run("0004_inbound_emails.up.sql")
	if n := count(t, srv, `SELECT count(*) FROM inbound_emails`); n != 0 {
		t.Fatalf("rows in inbound_emails = %d, want 0", n)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets WHERE id = $1`, tk.ID); n != 1 {
		t.Fatalf("the ticket of v0.7.0 is gone")
	}
	// The code of v0.7.0 does not know the table, and its inserts still work.
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO tickets (id, subject, status, priority, customer_id, created_at, updated_at)
		VALUES ($1, 'Old again', 'open', 'normal', $2, now(), now())`, uuid.NewString(), c.ID); err != nil {
		t.Fatalf("insert as v0.7.0: %v", err)
	}
	// The key of the log is the inbound message ID.
	id := uuid.NewString()
	for i := range 2 {
		_, err := pool.Exec(context.Background(), `
			INSERT INTO inbound_emails (inbound_message_id, event_id, outcome, processed_at) VALUES ($1, 'e', 'duplicate', now())`, id)
		if (i == 0) != (err == nil) {
			t.Fatalf("insert %d into inbound_emails: %v", i, err)
		}
	}
}

// I2: the adapter reads a message from the local server with a token that has
// the scope email:inbound:read. A token with another scope is denied.
func TestInbound_I2_Adapter(t *testing.T) {
	in := env.NewInboundServer(t)
	text := "Hello"
	m := testserver.NewInboundMessage("ada@customer.test", inboundAddr, "Subject two", text)
	h, refs := "<m1@customer.test>", []string{"<r1@customer.test>", "<r2@customer.test>"}
	m.MessageIdHeader, m.References = &h, &refs
	id := in.Add(m)

	reader := emailservice.NewInboundReader(emailClient(t, in, emailservice.ScopeInboundRead))
	got, err := reader.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != id || got.Subject != "Subject two" || got.MessageIDHeader != h || len(got.References) != 2 ||
		got.Text == nil || *got.Text != text || got.From[0].Address != "ada@customer.test" || !got.Verdicts.Verified() {
		t.Fatalf("message = %+v", got)
	}
	if _, err := reader.Get(context.Background(), uuid.NewString()); !errors.Is(err, inboundmail.ErrNotFound) {
		t.Fatalf("a message that does not exist: error = %v, want ErrNotFound", err)
	}
	denied := emailservice.NewInboundReader(emailClient(t, in, emailservice.ScopeSend))
	if _, err := denied.Get(context.Background(), id); !errors.Is(err, inboundmail.ErrDenied) {
		t.Fatalf("a token with another scope: error = %v, want ErrDenied", err)
	}
	if in.Denied(id) != 1 {
		t.Fatalf("denied reads = %d, want 1", in.Denied(id))
	}
}

// I3: an event of a new sender with the DMARC verdict pass makes a customer, a
// ticket with the channel email, and a message with senderVerified true.
func TestInbound_I3_NewSender(t *testing.T) {
	f := newInboundFixture(t)
	from, subject, body := sender(), "Printer-SUBJECT-Quokka", "Body-TEXT-Quokka"
	customersBefore := counterValue(t, metricCustomers)
	ticketsBefore := counterValue(t, metricTickets, attribute.String("priority", "normal"), attribute.String("channel", "email"))
	createdBefore := inboundCount(t, "ticket_created")

	m := withHeader(f.mail(from, subject, body))
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")

	tk := f.ticketOf(t, id)
	if tk.Channel != "email" || tk.Subject != subject || tk.Status != "open" || tk.Priority != "normal" {
		t.Fatalf("ticket = %+v", tk)
	}
	if n := f.customers(t); n != 1 {
		t.Fatalf("customers = %d, want 1", n)
	}
	var name, mail string
	if err := f.srv.Pool(t).QueryRow(context.Background(),
		`SELECT name, email FROM customers WHERE id = $1`, tk.CustomerID).Scan(&name, &mail); err != nil || name != "Customer" || mail != from {
		t.Fatalf("customer = %q, %q, %v", name, mail, err)
	}
	msgs := f.messages(t, tk.ID)
	if len(msgs) != 1 || msgs[0].Kind != "customer_email" || msgs[0].Text != body || msgs[0].SenderVerified == nil ||
		!*msgs[0].SenderVerified || msgs[0].CustomerID == nil || *msgs[0].CustomerID != tk.CustomerID {
		t.Fatalf("messages = %+v", msgs)
	}

	// The events: the customer, the ticket, and the message. They have the actor
	// of the service and no address, subject, or text.
	custEvents := waitEventsOf(t, f.events, eventCustomerCreated, "customers/"+tk.CustomerID, 1)
	tkEvents := waitEventsOf(t, f.events, eventTicketCreated, "tickets/"+tk.ID, 1)
	msgEvents := waitEventsOf(t, f.events, eventMessageReceived, "tickets/"+tk.ID, 1)
	var data struct {
		TicketID      string `json:"ticketId"`
		Number        int64  `json:"number"`
		MessageID     string `json:"messageId"`
		Channel       string `json:"channel"`
		TicketCreated bool   `json:"ticketCreated"`
	}
	if err := json.Unmarshal(msgEvents[0].Data, &data); err != nil || data.TicketID != tk.ID || data.Number != tk.Number ||
		data.MessageID != msgs[0].ID || data.Channel != "email" || !data.TicketCreated {
		t.Fatalf("message event data = %s, %v", msgEvents[0].Data, err)
	}
	for _, ev := range []testserver.CloudEvent{custEvents[0], tkEvents[0], msgEvents[0]} {
		if ev.Actor != "helpdesk" || ev.ActorType != "service" {
			t.Errorf("event %s has the actor %q (%s)", ev.Type, ev.Actor, ev.ActorType)
		}
		assertNoText(t, "event "+ev.Type, string(ev.Data), from, subject, body)
	}
	// The audit entries have the channel email and no address.
	audits := append(waitAudits(t, f.audits, actionCustomerCreate, tk.CustomerID, 1), waitAudits(t, f.audits, actionTicketCreate, tk.ID, 1)...)
	for _, e := range audits {
		if e.Entry.Details["channel"] != "email" || e.Entry.Details["inboundMessageId"] != id {
			t.Errorf("audit details of %s = %v", e.Entry.Action, e.Entry.Details)
		}
		if e.Actor != "system" {
			t.Errorf("audit actor of %s = %q, want system", e.Entry.Action, e.Actor)
		}
		raw, _ := json.Marshal(e.Entry)
		assertNoText(t, "audit entry "+e.Entry.Action, string(raw), from, subject, body)
	}
	if got := counterValue(t, metricCustomers) - customersBefore; got != 1 {
		t.Errorf("customers.created changed by %d, want 1", got)
	}
	if got := counterValue(t, metricTickets, attribute.String("priority", "normal"), attribute.String("channel", "email")) - ticketsBefore; got != 1 {
		t.Errorf("tickets.created with the channel email changed by %d, want 1", got)
	}
	if got := inboundCount(t, "ticket_created") - createdBefore; got != 1 {
		t.Errorf("inbound.messages with the outcome ticket_created changed by %d, want 1", got)
	}
	// The log has the event ID, no address, and no text.
	if text := f.logs.Text(); strings.Contains(text, from) || strings.Contains(text, subject) || strings.Contains(text, body) {
		t.Errorf("the log has the text of the message")
	}
}

// I4: the same event two times gives one ticket and one row in the log.
func TestInbound_I4_SameEventTwice(t *testing.T) {
	f := newInboundFixture(t)
	m := withHeader(f.mail(sender(), "Twice", "Twice text"))
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	env.PublishInbound(t, m)
	// The events are in order, so the marker is done when the second event is.
	marker := f.mail(sender(), "Marker", "Marker text")
	f.wantOutcome(t, f.deliver(t, marker), "ticket_created")
	if n := f.tickets(t); n != 2 {
		t.Fatalf("tickets = %d, want 2 (the message and the marker)", n)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM inbound_emails WHERE inbound_message_id = $1`, id); n != 1 {
		t.Fatalf("rows for the message = %d, want 1", n)
	}
	if got := f.in.Reads(id); got != 1 {
		t.Fatalf("reads of the message = %d, want 1: the second event must not read it", got)
	}
}

// startTwo starts a second service on the database of the first. Each service
// has its own consumer group, so both get each event, as 2 instances that claim
// the same event.
func startTwo(t *testing.T, f inboundFixture, opts ...testserver.Option) *testserver.Server {
	t.Helper()
	all := append([]testserver.Option{testserver.WithDB(f.srv.DB), testserver.WithInbound(f.in, inboundAddr)}, opts...)
	return started(t, all...)
}

// I5: 2 events of the same new sender at the same time, with 2 services on one
// database: one customer, 2 tickets.
func TestInbound_I5_ParallelNewSender(t *testing.T) {
	f := newInboundFixture(t)
	startTwo(t, f)
	from := sender()
	a := withHeader(f.mail(from, "First", "First text"))
	b := withHeader(f.mail(from, "Second", "Second text"))
	ida, idb := f.in.Add(a), f.in.Add(b)
	env.PublishInbound(t, a)
	env.PublishInbound(t, b)
	f.wantOutcome(t, ida, "ticket_created")
	f.wantOutcome(t, idb, "ticket_created")
	// Each service got each event. A second service must not make more rows.
	time.Sleep(settle)
	if n := f.customers(t); n != 1 {
		t.Fatalf("customers = %d, want 1", n)
	}
	if n := f.tickets(t); n != 2 {
		t.Fatalf("tickets = %d, want 2", n)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM inbound_emails`); n != 2 {
		t.Fatalf("rows in the log = %d, want 2", n)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages`); n != 2 {
		t.Fatalf("messages = %d, want 2", n)
	}
}

// replyFixtureOf makes a customer and a ticket with a known customer message
// header, on the service of an inbound fixture.
func (f inboundFixture) replyFixtureOf(t *testing.T) (replyFixture, string) {
	t.Helper()
	rf := fixtureOn(t, f.srv)
	header := "<orig-" + uuid.NewString() + "@customer.test>"
	insertCustomerMessage(t, f.srv, rf, header, "first text", time.Now().Add(-time.Hour))
	return rf, header
}

// I6: a reply with In-Reply-To of a known customer message, on a resolved
// ticket, goes to the ticket and opens it again.
func TestInbound_I6_ReplyReopens(t *testing.T) {
	f := newInboundFixture(t)
	rf, header := f.replyFixtureOf(t)
	mustPatchTicket(t, f.srv, f.token, rf.ticket.ID, map[string]any{"status": "resolved"})
	statusBefore := counterValue(t, metricStatus, attribute.String("from", "resolved"), attribute.String("to", "open"))
	addedBefore := inboundCount(t, "message_added")

	m := withHeader(f.mail(rf.email, "Unrelated subject", "Reply-TEXT-Quokka"))
	m.InReplyTo = &header
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "message_added")

	tk := f.getTicket(t, rf.ticket.ID)
	if tk.Status != "open" {
		t.Fatalf("status = %q, want open", tk.Status)
	}
	msgs := f.messages(t, rf.ticket.ID)
	if len(msgs) != 2 || msgs[1].Text != "Reply-TEXT-Quokka" || msgs[1].SenderVerified == nil || !*msgs[1].SenderVerified {
		t.Fatalf("messages = %+v", msgs)
	}
	received := waitEventsOf(t, f.events, eventMessageReceived, "tickets/"+rf.ticket.ID, 1)
	assertJSONFields(t, received[0].Data, map[string]any{"ticketCreated": false, "channel": "email", "messageId": msgs[1].ID})
	changed := waitEventsOf(t, f.events, eventStatusChanged, "tickets/"+rf.ticket.ID, 2)
	last := changed[len(changed)-1]
	assertJSONFields(t, last.Data, map[string]any{"from": "resolved", "to": "open"})
	// The audit entry has the old and the new status.
	var found bool
	for _, e := range waitAudits(t, f.audits, actionTicketUpdate, rf.ticket.ID, 2) {
		if e.Entry.Details["from"] == "resolved" && e.Entry.Details["to"] == "open" {
			found = true
			if e.Entry.Details["channel"] != "email" || e.Entry.Details["messageId"] != msgs[1].ID {
				t.Errorf("audit details = %v", e.Entry.Details)
			}
			fields, _ := e.Entry.Details["changedFields"].([]any)
			if len(fields) != 1 || fields[0] != "status" {
				t.Errorf("changedFields = %v", e.Entry.Details["changedFields"])
			}
		}
	}
	if !found {
		t.Fatal("no audit entry with from resolved and to open")
	}
	if got := counterValue(t, metricStatus, attribute.String("from", "resolved"), attribute.String("to", "open")) - statusBefore; got != 1 {
		t.Errorf("tickets.status_changed changed by %d, want 1", got)
	}
	if got := inboundCount(t, "message_added") - addedBefore; got != 1 {
		t.Errorf("inbound.messages with the outcome message_added changed by %d, want 1", got)
	}
}

// I7: a reply with the subject token of a ticket of another customer makes a
// new ticket. The other ticket does not change.
func TestInbound_I7_TokenOfOtherCustomer(t *testing.T) {
	f := newInboundFixture(t)
	owner := fixtureOn(t, f.srv)
	other := sender()
	m := f.mail(other, "Re: Help ["+"#"+itoa(owner.ticket.Number)+"]", "I guess the number")
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	tk := f.ticketOf(t, id)
	if tk.ID == owner.ticket.ID || tk.CustomerID == owner.customer.ID {
		t.Fatalf("the message went to the ticket of the other customer: %+v", tk)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1`, owner.ticket.ID); n != 0 {
		t.Fatalf("the other ticket has %d messages, want 0", n)
	}
	if got := f.getTicket(t, owner.ticket.ID); got.Status != "open" || !got.UpdatedAt.Equal(owner.ticket.UpdatedAt) {
		t.Fatalf("the other ticket changed: %+v", got)
	}
	// The owner with the token goes to the ticket.
	m2 := f.mail(owner.email, "Re: Help [#"+itoa(owner.ticket.Number)+"]", "Owner text")
	id2 := f.deliver(t, m2)
	f.wantOutcome(t, id2, "message_added")
	if got := f.ticketOf(t, id2); got.ID != owner.ticket.ID {
		t.Fatalf("the owner message went to %s, want %s", got.ID, owner.ticket.ID)
	}
}

// I8: a reply to a closed ticket makes a new ticket.
func TestInbound_I8_ClosedTicket(t *testing.T) {
	f := newInboundFixture(t)
	rf, header := f.replyFixtureOf(t)
	mustPatchTicket(t, f.srv, f.token, rf.ticket.ID, map[string]any{"status": "closed"})
	m := withHeader(f.mail(rf.email, "Re: "+rf.subject, "After the close"))
	m.InReplyTo = &header
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	tk := f.ticketOf(t, id)
	if tk.ID == rf.ticket.ID || tk.CustomerID != rf.customer.ID || tk.Channel != "email" {
		t.Fatalf("ticket = %+v", tk)
	}
	if got := f.getTicket(t, rf.ticket.ID); got.Status != "closed" {
		t.Fatalf("status = %q, want closed", got.Status)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1 AND kind = 'customer_email'`, rf.ticket.ID); n != 1 {
		t.Fatalf("customer messages of the closed ticket = %d, want 1", n)
	}
	if n := f.customers(t); n != 1 {
		t.Fatalf("customers = %d, want 1: the sender is the known customer", n)
	}
}

// I9: 21 new emails from one sender in one hour with a limit of 20: 20 tickets.
// The 21st gives the outcome limited, the metric, and a warn record.
func TestInbound_I9_SenderLimit(t *testing.T) {
	f := newInboundFixture(t)
	from := sender()
	limitedBefore := inboundCount(t, "limited")
	var last string
	for i := range 21 {
		m := withHeader(f.mail(from, "Mail "+itoa(int64(i)), "text"))
		last = f.deliver(t, m)
		if i < 20 {
			f.wantOutcome(t, last, "ticket_created")
		}
	}
	f.wantOutcome(t, last, "limited")
	if n := f.tickets(t); n != 20 {
		t.Fatalf("tickets = %d, want 20", n)
	}
	if got := inboundCount(t, "limited") - limitedBefore; got != 1 {
		t.Errorf("inbound.messages with the outcome limited changed by %d, want 1", got)
	}
	text := f.logs.Text()
	if !strings.Contains(text, `"limit":"sender"`) || !strings.Contains(text, `"level":"WARN"`) || !strings.Contains(text, `"customer_id"`) {
		t.Errorf("the log has no warn record with the limit sender: %s", text)
	}
	assertNoText(t, "the log", text, from)
}

// I10: the local server gives 404. The outcome is expired and the event is
// acknowledged.
func TestInbound_I10_Expired(t *testing.T) {
	f := newInboundFixture(t)
	m := f.mail(sender(), "Gone", "Gone text")
	// The message is not on the server, but its event is on the stream.
	env.PublishInbound(t, m)
	id := m.Id.String()
	f.wantOutcome(t, id, "expired")
	waitPending(t, f.srv.InboundGroup, 0, 30*time.Second)
	if n := f.tickets(t); n != 0 {
		t.Fatalf("tickets = %d, want 0", n)
	}
}

// I11: the local server gives 503, then 200. The event stays pending and the
// next delivery makes one ticket.
func TestInbound_I11_ServiceUnavailable(t *testing.T) {
	f := newInboundFixture(t)
	m := f.mail(sender(), "Retry", "Retry text")
	id := f.in.Add(m)
	f.in.FailNext(id, http.StatusServiceUnavailable)
	env.PublishInbound(t, m)
	deadline := time.Now().Add(30 * time.Second)
	for f.in.Reads(id) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("the service did not read the message")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := pending(t, f.srv.InboundGroup); got != 1 {
		t.Fatalf("pending messages = %d, want 1", got)
	}
	f.wantOutcome(t, id, "ticket_created")
	if got := f.in.Reads(id); got != 2 {
		t.Fatalf("reads = %d, want 2", got)
	}
	if n := f.tickets(t); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
	waitPending(t, f.srv.InboundGroup, 0, 30*time.Second)
}

// I12: PostgreSQL stops during a message and starts again. The event stays
// pending. After the start, one ticket.
func TestInbound_I12_DatabaseDown(t *testing.T) {
	in := env.NewInboundServer(t)
	db := env.NewDB(t)
	proxy, proxied := env.NewProxy(t, db)
	srv := started(t, testserver.WithDB(proxied), testserver.WithInbound(in, inboundAddr))
	proxy.Stop()
	m := testserver.NewInboundMessage(sender(), inboundAddr, "Database down", "text")
	id := in.Add(m)
	env.PublishInbound(t, m)
	waitPending(t, srv.InboundGroup, 1, 30*time.Second)
	time.Sleep(2 * time.Second)
	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	if got := waitOutcome(t, srv, id, 120*time.Second); got != "ticket_created" {
		t.Fatalf("outcome = %q, want ticket_created", got)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets`); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
	waitPending(t, srv.InboundGroup, 0, 30*time.Second)
}

// I13: end to end. An inbound email makes a ticket. An agent replies, and the
// email service sends the reply to Mailpit. The customer answers with
// In-Reply-To of that email: the answer goes to the first ticket.
func TestInbound_I13_EndToEnd(t *testing.T) {
	f := newInboundFixture(t)
	from := "e2e-" + uuid.NewString()[:8] + "@customer.test"
	subject := "E2E printer " + uuid.NewString()[:8]
	first := withHeader(f.mail(from, subject, "My printer is broken"))
	id := f.deliver(t, first)
	f.wantOutcome(t, id, "ticket_created")
	tk := f.ticketOf(t, id)

	reply := mustReply(t, f.srv, f.token, tk.ID, "Try to restart it.", "")
	row := waitRow(t, f.srv, reply.ID, 60*time.Second, isStatus("sent"))
	if row.Header == nil {
		t.Fatal("the reply has no Message-ID header")
	}
	mailSubject := "Re: " + subject + " [#" + itoa(tk.Number) + "]"
	mails := env.WaitMail(t, mailSubject, 1, 60*time.Second)
	messageID := mails[0].Header("Message-ID")
	if messageID == "" {
		t.Fatal("the email in Mailpit has no Message-ID")
	}

	answer := withHeader(f.mail(from, "Re: whatever the client writes", "It works now."))
	answer.InReplyTo = &messageID
	aid := f.deliver(t, answer)
	f.wantOutcome(t, aid, "message_added")
	if got := f.ticketOf(t, aid); got.ID != tk.ID {
		t.Fatalf("the answer went to %s, want %s", got.ID, tk.ID)
	}
	msgs := f.messages(t, tk.ID)
	if len(msgs) != 3 || msgs[0].Kind != "customer_email" || msgs[1].Kind != "agent_reply" || msgs[2].Kind != "customer_email" ||
		msgs[2].Text != "It works now." {
		t.Fatalf("messages = %+v", msgs)
	}
	if n := f.tickets(t); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
}

// I14: the Valkey user of the service has only the selectors of
// docs/configuration.md with ConsumeStreams("email"). The group reads the email
// stream. A group command on the stream of identity is refused.
func TestInbound_I14_ACL(t *testing.T) {
	f := newInboundFixture(t, testserver.WithDefaultInboundGroup())
	m := withHeader(f.mail(sender(), "ACL", "acl text"))
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	if !contains(env.ConsumerGroups(t), "helpdesk") {
		t.Fatalf("groups = %v, want helpdesk", env.ConsumerGroups(t))
	}
	if f.srv.ValkeyUser == "" {
		t.Fatal("the service has no ACL user")
	}
	c, err := valkeygo.NewClient(valkeygo.ClientOption{
		InitAddress: []string{env.ValkeyAddress(t)}, Username: f.srv.ValkeyUser,
		Password: string(f.srv.Config.Valkey.Password), DisableCache: true,
	})
	if err != nil {
		t.Fatalf("connect with the ACL user: %v", err)
	}
	defer c.Close()
	ctx := context.Background()
	err = c.Do(ctx, c.B().XgroupCreate().Key("events.stream:identity").Group("helpdesk").Id("$").Mkstream().Build()).Error()
	if err == nil || !strings.Contains(err.Error(), "NOPERM") {
		t.Fatalf("XGROUP CREATE on the stream of identity: %v, want NOPERM", err)
	}
	err = c.Do(ctx, c.B().Xreadgroup().Group("helpdesk", "x").Streams().Key("events.stream:identity").Id(">").Build()).Error()
	if err == nil || !strings.Contains(err.Error(), "NOPERM") {
		t.Fatalf("XREADGROUP on the stream of identity: %v, want NOPERM", err)
	}
	err = c.Do(ctx, c.B().XgroupCreate().Key(testserver.EmailStream).Group("helpdesk.other").Id("$").Build()).Error()
	if err != nil {
		t.Fatalf("XGROUP CREATE on the stream of email: %v, want no error", err)
	}
	_ = c.Do(ctx, c.B().XgroupDestroy().Key(testserver.EmailStream).Group("helpdesk.other").Build()).Error()
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// I15: with no support address, the consumer does not start. The service makes
// no consumer group on the stream of the email service.
func TestInbound_I15_Off(t *testing.T) {
	before := env.ConsumerGroups(t)
	in := env.NewInboundServer(t)
	srv := started(t, testserver.WithConfigure(func(c *config.Config) { c.Email.URL = in.URL }))
	m := testserver.NewInboundMessage(sender(), inboundAddr, "Off", "text")
	id := in.Add(m)
	env.PublishInbound(t, m)
	time.Sleep(settle + 2*time.Second)
	after := env.ConsumerGroups(t)
	if len(after) != len(before) {
		t.Fatalf("groups before = %v, after = %v: the service made a group", before, after)
	}
	if n := count(t, srv, `SELECT count(*) FROM inbound_emails`); n != 0 || in.Reads(id) != 0 {
		t.Fatalf("rows = %d, reads = %d, want 0 and 0", n, in.Reads(id))
	}
	if srv.Config.Inbound.Enabled() {
		t.Fatal("the config has support addresses")
	}
}

// I16: the retention job inbound_log deletes the rows that are older than the
// period, and keeps the others.
func TestInbound_I16_Retention(t *testing.T) {
	first := started(t)
	first.Stop()
	pool := first.Pool(t)
	for _, row := range []struct {
		id  string
		age time.Duration
	}{{uuid.NewString(), 8 * 24 * time.Hour}, {uuid.NewString(), 24 * time.Hour}} {
		if _, err := pool.Exec(context.Background(), `
			INSERT INTO inbound_emails (inbound_message_id, event_id, outcome, processed_at) VALUES ($1, 'e', 'expired', $2)`,
			row.id, time.Now().Add(-row.age)); err != nil {
			t.Fatal(err)
		}
	}
	second := env.Start(t, testserver.WithDB(first.DB), testserver.WithConfigure(func(c *config.Config) {
		// The interval has the smallest value of 1 minute. The first tick runs
		// after a random wait of 1/10 of the interval. The period is the default
		// of 168 hours.
		c.Retention.InboundLog.Period, c.Retention.InboundLog.Interval = 0, time.Minute
	}))
	second.WaitReady(t)
	waitCount(t, second, 1, `SELECT count(*) FROM inbound_emails`)
	if n := count(t, second, `SELECT count(*) FROM inbound_emails WHERE processed_at > now() - interval '2 days'`); n != 1 {
		t.Fatalf("the row of 1 day was deleted")
	}
}

// I17: a reply with the DMARC verdict gray, the SPF verdict pass, and the
// subject token of an open ticket of the same customer makes a new ticket with
// senderVerified false. The first ticket does not change.
func TestInbound_I17_UnverifiedReply(t *testing.T) {
	f := newInboundFixture(t)
	rf := fixtureOn(t, f.srv)
	m := withHeader(f.mail(rf.email, "Re: Printer [#"+itoa(rf.ticket.Number)+"]", "Spoof-TEXT"))
	m.Verdicts.Dmarc, m.Verdicts.Spf = "gray", "pass"
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	tk := f.ticketOf(t, id)
	if tk.ID == rf.ticket.ID {
		t.Fatal("an unverified sender added a message to an existing ticket")
	}
	msgs := f.messages(t, tk.ID)
	if len(msgs) != 1 || msgs[0].SenderVerified == nil || *msgs[0].SenderVerified {
		t.Fatalf("messages = %+v, want senderVerified false", msgs)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1`, rf.ticket.ID); n != 0 {
		t.Fatalf("the first ticket has %d messages, want 0", n)
	}
	if got := f.getTicket(t, rf.ticket.ID); got.Status != "open" || !got.UpdatedAt.Equal(rf.ticket.UpdatedAt) {
		t.Fatalf("the first ticket changed: %+v", got)
	}
}

// I18: a change to closed and an inbound reply to the same ticket in parallel
// transactions. The ticket gets no customer message after it is closed. The
// reply goes to a new ticket.
func TestInbound_I18_CloseRace(t *testing.T) {
	f := newInboundFixture(t)
	rf, header := f.replyFixtureOf(t)
	pool := f.srv.Pool(t)
	ctx := context.Background()
	// A transaction holds the lock of the ticket, as a close does before it commits.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT id FROM tickets WHERE id = $1 FOR UPDATE`, rf.ticket.ID); err != nil {
		t.Fatal(err)
	}
	m := withHeader(f.mail(rf.email, "Re: "+rf.subject, "Race text"))
	m.InReplyTo = &header
	id := f.deliver(t, m)
	// The consumer finds the ticket and waits for its lock.
	deadline := time.Now().Add(30 * time.Second)
	for count(t, f.srv, `SELECT count(*) FROM pg_locks WHERE NOT granted`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the consumer did not wait for the lock of the ticket")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := tx.Exec(ctx, `UPDATE tickets SET status = 'closed', updated_at = now() WHERE id = $1`, rf.ticket.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	f.wantOutcome(t, id, "ticket_created")
	if got := f.getTicket(t, rf.ticket.ID); got.Status != "closed" {
		t.Fatalf("status = %q, want closed", got.Status)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1 AND kind = 'customer_email'`, rf.ticket.ID); n != 1 {
		t.Fatalf("customer messages of the closed ticket = %d, want 1 (the old one)", n)
	}
	if tk := f.ticketOf(t, id); tk.ID == rf.ticket.ID {
		t.Fatal("the reply went to the closed ticket")
	}
}

// I19: 2 events with different inboundMessageId and the same messageIdHeader of
// one sender at the same time: one ticket and one outcome duplicate.
func TestInbound_I19_Duplicate(t *testing.T) {
	f := newInboundFixture(t)
	startTwo(t, f)
	from := sender()
	a := withHeader(f.mail(from, "Same mail", "Same text"))
	b := f.mail(from, "Same mail", "Same text")
	b.MessageIdHeader = a.MessageIdHeader
	ida, idb := f.in.Add(a), f.in.Add(b)
	env.PublishInbound(t, a)
	env.PublishInbound(t, b)
	oa, ob := f.outcome(t, ida), f.outcome(t, idb)
	got := []string{oa, ob}
	one := (oa == "ticket_created" && ob == "duplicate") || (oa == "duplicate" && ob == "ticket_created")
	if !one {
		t.Fatalf("outcomes = %v, want one ticket_created and one duplicate", got)
	}
	time.Sleep(settle)
	if n := f.tickets(t); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages`); n != 1 {
		t.Fatalf("messages = %d, want 1", n)
	}
}

// I20: new emails from unverified senders with different addresses and an
// unverified limit of 3: 3 tickets. The 4th gives limited and a warn record with
// the limit unverified, and makes no customer. A verified sender still gets a
// ticket.
func TestInbound_I20_UnverifiedLimit(t *testing.T) {
	f := newInboundFixture(t, testserver.WithConfigure(func(c *config.Config) {
		c.Inbound.MaxNewUnverifiedTicketsPerHour = 3
	}))
	for i := range 3 {
		m := withHeader(f.mail(sender(), "Unverified "+itoa(int64(i)), "text"))
		m.Verdicts.Dmarc = "none"
		f.wantOutcome(t, f.deliver(t, m), "ticket_created")
	}
	fourth := sender()
	m := withHeader(f.mail(fourth, "Unverified 4", "text"))
	m.Verdicts.Dmarc = "none"
	f.wantOutcome(t, f.deliver(t, m), "limited")
	if n := count(t, f.srv, `SELECT count(*) FROM customers WHERE email_lower = $1`, fourth); n != 0 {
		t.Fatalf("the 4th sender has %d customer rows, want 0", n)
	}
	if text := f.logs.Text(); !strings.Contains(text, `"limit":"unverified"`) {
		t.Errorf("the log has no record with the limit unverified")
	}
	if n := f.tickets(t); n != 3 {
		t.Fatalf("tickets = %d, want 3", n)
	}
	f.wantOutcome(t, f.deliver(t, withHeader(f.mail(sender(), "Verified", "text"))), "ticket_created")
}

// I21: a new sender with a name of 300 characters and a subject of spaces only
// makes a ticket with a name of 200 characters and the subject (no subject). A
// sender address that the rule of the customer refuses gives ignored_invalid_sender.
func TestInbound_I21_Values(t *testing.T) {
	f := newInboundFixture(t)
	from := sender()
	m := withHeader(f.mail(from, "   ", "text"))
	name := strings.Repeat("ö", 300)
	m.From[0].Name = &name
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	tk := f.ticketOf(t, id)
	if tk.Subject != "(no subject)" {
		t.Fatalf("subject = %q", tk.Subject)
	}
	var got string
	if err := f.srv.Pool(t).QueryRow(context.Background(), `SELECT name FROM customers WHERE id = $1`, tk.CustomerID).Scan(&got); err != nil ||
		len([]rune(got)) != 200 {
		t.Fatalf("name length = %d, %v", len([]rune(got)), err)
	}

	bad := withHeader(f.mail("a..b@customer.test", "Bad sender", "text"))
	bid := f.deliver(t, bad)
	f.wantOutcome(t, bid, "ignored_invalid_sender")
	waitPending(t, f.srv.InboundGroup, 0, 30*time.Second)
	if n := f.tickets(t); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
}

// Other outcomes of the checks: the recipient, the own sender, an auto reply,
// spam, DMARC fail, and the virus verdict.
func TestInbound_Outcomes(t *testing.T) {
	f := newInboundFixture(t)
	other := f.mail(sender(), "Other address", "text")
	other.Recipients = []string{"someone-else@helpdesk.test"}
	f.wantOutcome(t, f.deliver(t, other), "ignored_recipient")

	own := f.mail(inboundAddr, "Loop", "text")
	f.wantOutcome(t, f.deliver(t, own), "ignored_own_sender")
	fromReply := f.mail(testserver.HelpdeskFrom, "Loop two", "text")
	f.wantOutcome(t, f.deliver(t, fromReply), "ignored_own_sender")

	nosender := f.mail(sender(), "No sender", "text")
	nosender.From = []email.InboundAddress{}
	f.wantOutcome(t, f.deliver(t, nosender), "ignored_no_sender")

	spam := f.mail(sender(), "Spam", "text")
	spam.Verdicts.Spam = "fail"
	f.wantOutcome(t, f.deliver(t, spam), "rejected_spam")

	dmarc := f.mail(sender(), "Dmarc", "text")
	dmarc.Verdicts.Dmarc = "fail"
	f.wantOutcome(t, f.deliver(t, dmarc), "rejected_dmarc")

	auto := f.mail(sender(), "Out of office", "text")
	auto.AutoSubmitted = true
	f.wantOutcome(t, f.deliver(t, auto), "ignored_auto_submitted")

	if n := f.tickets(t); n != 0 {
		t.Fatalf("tickets = %d, want 0", n)
	}
	if n := f.customers(t); n != 0 {
		t.Fatalf("customers = %d, want 0: an ignored message makes no customer", n)
	}

	// An auto reply that matches a ticket adds a message and does not reopen it.
	rf, header := f.replyFixtureOf(t)
	mustPatchTicket(t, f.srv, f.token, rf.ticket.ID, map[string]any{"status": "resolved"})
	reply := withHeader(f.mail(rf.email, "Automatic reply", "I am away"))
	reply.AutoSubmitted, reply.InReplyTo = true, &header
	f.wantOutcome(t, f.deliver(t, reply), "message_added")
	if got := f.getTicket(t, rf.ticket.ID); got.Status != "resolved" {
		t.Fatalf("status = %q, want resolved: an auto reply must not reopen", got.Status)
	}

	// The virus verdict gray keeps the text and drops the attachment metadata.
	name := "invoice.pdf"
	virus := withHeader(f.mail(sender(), "Attachment", "text"))
	virus.Attachments = []email.InboundAttachment{{ContentType: "application/pdf", Filename: &name, Index: 0, SizeBytes: 10}}
	virus.Verdicts.Virus = "gray"
	vid := f.deliver(t, virus)
	f.wantOutcome(t, vid, "ticket_created")
	if msgs := f.messages(t, f.ticketOf(t, vid).ID); len(msgs) != 1 || len(msgs[0].Attachments) != 0 {
		t.Fatalf("messages = %+v, want no attachment", msgs)
	}
	clean := withHeader(f.mail(sender(), "Attachment two", "text"))
	clean.Attachments = virus.Attachments
	cid := f.deliver(t, clean)
	f.wantOutcome(t, cid, "ticket_created")
	if msgs := f.messages(t, f.ticketOf(t, cid).ID); len(msgs) != 1 || len(msgs[0].Attachments) != 1 {
		t.Fatalf("messages = %+v, want one attachment", msgs)
	}
}

// The read errors that an operator fixes: a token with no role is denied, and
// the event stays pending. The metric read_errors counts them.
func TestInbound_ReadDenied(t *testing.T) {
	deniedBefore := counterValue(t, metricReadErrors, attribute.String("kind", "denied"))
	f := newInboundFixture(t)
	m := f.mail(sender(), "Denied", "text")
	id := f.in.Add(m)
	// The local server answers 403 for the next reads.
	f.in.FailNext(id, http.StatusForbidden)
	env.PublishInbound(t, m)
	deadline := time.Now().Add(30 * time.Second)
	for f.in.Reads(id) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("the service did not read the message")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// FailNext gives a status of the server, not a denial of the token check, so
	// the service sees a 403 problem.
	waitFor(t, 30*time.Second, func() bool {
		return counterValue(t, metricReadErrors, attribute.String("kind", "denied"))-deniedBefore >= 1
	})
	if !strings.Contains(f.logs.Text(), `"level":"ERROR"`) {
		t.Fatal("the log has no error record for the read error")
	}
	if pending(t, f.srv.InboundGroup) != 1 {
		t.Fatalf("pending = %d, want 1", pending(t, f.srv.InboundGroup))
	}
	// After the fix, the next delivery makes the ticket.
	f.wantOutcome(t, id, "ticket_created")
}

func waitFor(t *testing.T, limit time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("the condition is false after %s", limit)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// I22 (R5): a From header with a second domain and DMARC pass does not verify
// the sender. The message does not go to the ticket of the first sender.
func TestInbound_I22_TwoFromDomains(t *testing.T) {
	f := newInboundFixture(t)
	rf := fixtureOn(t, f.srv)
	m := withHeader(f.mail(rf.email, "Re: Printer [#"+itoa(rf.ticket.Number)+"]", "Spoof-TEXT"))
	name := "Attacker"
	m.From = append(m.From, email.InboundAddress{Address: "attacker@attacker.test", Name: &name})
	id := f.deliver(t, m)
	f.wantOutcome(t, id, "ticket_created")
	tk := f.ticketOf(t, id)
	if tk.ID == rf.ticket.ID {
		t.Fatal("a message with 2 From domains added a message to an existing ticket")
	}
	msgs := f.messages(t, tk.ID)
	if len(msgs) != 1 || msgs[0].SenderVerified == nil || *msgs[0].SenderVerified {
		t.Fatalf("messages = %+v, want senderVerified false", msgs)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1`, rf.ticket.ID); n != 0 {
		t.Fatalf("the first ticket has %d messages, want 0", n)
	}
}

// I23 (R6): unverified tickets do not use the sender limit of a verified email
// of the same customer.
func TestInbound_I23_UnverifiedNotInSenderLimit(t *testing.T) {
	f := newInboundFixture(t, testserver.WithConfigure(func(c *config.Config) {
		c.Inbound.MaxNewTicketsPerSenderPerHour = 2
	}))
	from := sender()
	for i := range 2 {
		m := withHeader(f.mail(from, "Spoof "+itoa(int64(i)), "text"))
		m.Verdicts.Dmarc = "none"
		f.wantOutcome(t, f.deliver(t, m), "ticket_created")
	}
	f.wantOutcome(t, f.deliver(t, withHeader(f.mail(from, "Real 1", "text"))), "ticket_created")
	f.wantOutcome(t, f.deliver(t, withHeader(f.mail(from, "Real 2", "text"))), "ticket_created")
	f.wantOutcome(t, f.deliver(t, withHeader(f.mail(from, "Real 3", "text"))), "limited")
}

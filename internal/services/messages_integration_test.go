//go:build integration

package services_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/techorionai/constellation-helpdesk/internal/adapters/postgres"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

//nolint:gosec // The text is a marker of the tests, not a credential.
const replySecret = "Reply-TEXT-Zebra"

// I1: the migration 0003 on a database with tickets of v0.5.0.
func TestReplies_I1_Migration(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada-i1@example.com")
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
	// Go back to the schema of v0.5.0, and write 2 tickets as that version does.
	run("0003_ticket_messages.down.sql")
	for i := range 2 {
		if _, err := pool.Exec(context.Background(), `
			INSERT INTO tickets (id, subject, status, priority, customer_id, created_at, updated_at)
			VALUES ($1, 'Old', 'open', 'normal', $2, now(), now())`, uuid.NewString(), c.ID); err != nil {
			t.Fatalf("insert old ticket %d: %v", i, err)
		}
	}
	run("0003_ticket_messages.up.sql")
	if n := count(t, srv, `SELECT count(*) FROM tickets WHERE channel = 'api'`); n != 2 {
		t.Fatalf("tickets with the channel api = %d, want 2", n)
	}
	// The previous version runs with the new schema: its insert has no channel.
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO tickets (id, subject, status, priority, customer_id, created_at, updated_at)
		VALUES ($1, 'Old again', 'open', 'normal', $2, now(), now())`, uuid.NewString(), c.ID); err != nil {
		t.Fatalf("insert as v0.5.0: %v", err)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets WHERE channel = 'api'`); n != 3 {
		t.Fatalf("tickets with the channel api = %d, want 3", n)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE tickets SET channel = 'phone' WHERE subject = 'Old'`); err == nil {
		t.Fatal("the check constraint of channel must refuse the value phone")
	}
}

// I2: the check constraints of the table ticket_messages.
func TestReplies_I2_Constraints(t *testing.T) {
	f := newFixture(t)
	pool := f.srv.Pool(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO ticket_messages (id, ticket_id, kind, body, created_at, updated_at)
		VALUES ($1, $2, 'customer_email', 'x', now(), now())`, uuid.NewString(), f.ticket.ID)
	if err == nil {
		t.Fatal("a customer_email row with no customer_id must be refused")
	}
	_, err = pool.Exec(context.Background(), `
		INSERT INTO ticket_messages (id, ticket_id, kind, author_id, body, email_request, created_at, updated_at)
		VALUES ($1, $2, 'agent_reply', 'a', 'x', '{}', now(), now())`, uuid.NewString(), f.ticket.ID)
	if err == nil {
		t.Fatal("an agent_reply row with no delivery_status must be refused")
	}
	_, err = pool.Exec(context.Background(), `
		INSERT INTO ticket_messages (id, ticket_id, kind, customer_id, body, delivery_status, created_at, updated_at)
		VALUES ($1, $2, 'customer_email', $3, 'x', 'pending', now(), now())`, uuid.NewString(), f.ticket.ID, f.customer.ID)
	if err == nil {
		t.Fatal("a customer_email row with a delivery_status must be refused")
	}
}

// I3: a list with 3 pages, the order, and a page token of another ticket.
func TestReplies_I3_ListPages(t *testing.T) {
	f := newFixture(t)
	other := mustTicket(t, f.srv, f.token, f.customer.ID, "Other ticket", nil)
	base := time.Now().Add(-time.Hour)
	var want []string
	for i := range 5 {
		want = append(want, insertCustomerMessage(t, f.srv, f, "", "message "+strings.Repeat("x", i), base.Add(time.Duration(i)*time.Second)))
	}
	// Two messages with the same time are ordered by ID.
	var got []string
	query, pages := "?pageSize=2", 0
	var lastToken string
	for {
		resp := listMessages(t, f.srv, f.token, f.ticket.ID, query)
		if resp.Status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
		}
		assertNoStore(t, "list", resp)
		var page messagePage
		resp.JSON(t, &page)
		pages++
		for _, m := range page.Items {
			got = append(got, m.ID)
			if m.Kind != "customer_email" || m.CustomerID == nil || *m.CustomerID != f.customer.ID || m.SenderVerified == nil ||
				!*m.SenderVerified || m.AuthorID != nil || m.DeliveryStatus != nil || m.Attachments == nil {
				t.Fatalf("message = %+v", m)
			}
		}
		if page.NextPageToken == "" {
			break
		}
		lastToken = page.NextPageToken
		query = "?pageSize=2&pageToken=" + page.NextPageToken
	}
	if pages != 3 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("pages = %d, got %v, want %v", pages, got, want)
	}
	resp := listMessages(t, f.srv, f.token, other.ID, "?pageToken="+lastToken)
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_page_token" {
		t.Fatalf("token of another ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	for _, q := range []string{"?pageSize=51", "?pageSize=0", "?pageSize=abc"} {
		resp = listMessages(t, f.srv, f.token, f.ticket.ID, q)
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_parameter" {
			t.Errorf("%s: status = %d, body = %s", q, resp.Status, resp.Body)
		}
	}
	// The default page size is 20.
	for i := range 25 {
		insertCustomerMessage(t, f.srv, f, "", "more", base.Add(time.Minute+time.Duration(i)*time.Second))
	}
	var page messagePage
	listMessages(t, f.srv, f.token, f.ticket.ID, "").JSON(t, &page)
	if len(page.Items) != 20 || page.NextPageToken == "" {
		t.Fatalf("default page: %d items", len(page.Items))
	}
}

// A late worker cannot write over a final delivery state (R3 of the PR review).
func TestReplies_UpdateDeliveryKeepsFinalState(t *testing.T) {
	srv := started(t, offline)
	f := fixtureOn(t, srv)
	pool := srv.Pool(t)
	id := uuid.NewString()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO ticket_messages (id, ticket_id, kind, author_id, body, delivery_status, email_request, message_id_header, created_at, updated_at)
		VALUES ($1, $2, 'agent_reply', 'a', 'x', 'sent', '{"to":"a@b.test","subject":"S"}', '<h@x.test>', now(), now())`,
		id, f.ticket.ID); err != nil {
		t.Fatal(err)
	}
	next := time.Now().Add(time.Minute).UTC()
	err := postgres.NewMessages(pool).UpdateDelivery(context.Background(), id, messages.Update{
		Status: domain.DeliveryPending, Attempts: 1, NextAttemptAt: &next, UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, srv, `SELECT count(*) FROM ticket_messages WHERE id = '`+id+`' AND delivery_status = 'sent' AND message_id_header = '<h@x.test>'`); n != 1 {
		t.Fatalf("the sent row changed, matching rows = %d", n)
	}
}

// I4: 2 workers claim 10 due rows at the same time.
func TestReplies_I4_ClaimNoOverlap(t *testing.T) {
	// The worker of the service checks the table only every minute, so it does
	// not take the rows of this test.
	srv := started(t, offline)
	f := fixtureOn(t, srv)
	pool := srv.Pool(t)
	due := time.Now().Add(-time.Second).UTC()
	for range 10 {
		if _, err := pool.Exec(context.Background(), `
			INSERT INTO ticket_messages (id, ticket_id, kind, author_id, body, delivery_status, email_request, next_attempt_at, created_at, updated_at)
			VALUES ($1, $2, 'agent_reply', 'a', 'x', 'pending', '{"to":"a@b.test","subject":"S"}', $3, now(), now())`,
			uuid.NewString(), f.ticket.ID, due); err != nil {
			t.Fatal(err)
		}
	}
	repo := postgres.NewMessages(pool)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		claimed = map[string]int{}
		start   = make(chan struct{})
	)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			rows, err := repo.Claim(context.Background(), time.Now().UTC(), 10, time.Minute)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, r := range rows {
				claimed[r.ID]++
			}
		}()
	}
	close(start)
	wg.Wait()
	if len(claimed) != 10 {
		t.Fatalf("claimed rows = %d, want 10", len(claimed))
	}
	for id, n := range claimed {
		if n != 1 {
			t.Errorf("row %s was claimed %d times", id, n)
		}
	}
	if n := count(t, srv, `SELECT count(*) FROM ticket_messages WHERE attempts = 1 AND next_attempt_at > now()`); n != 10 {
		t.Fatalf("rows with a lease = %d, want 10", n)
	}
}

// I6: a reply with the reply scope gives 202, one event, and one audit entry.
// I27: the audit entry has the target and the details.
func TestReplies_I6_Create(t *testing.T) {
	events, audits := readers(t)
	f := newFixture(t, offline)
	resp := postReply(t, f.srv, f.token, f.ticket.ID, replySecret, "")
	if resp.Status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "reply", resp)
	assertSchema(t, "TicketMessage", resp.Body)
	var m message
	resp.JSON(t, &m)
	if m.Kind != "agent_reply" || m.DeliveryStatus == nil || m.AuthorID == nil || *m.AuthorID != "agent-svc" ||
		m.TicketID != f.ticket.ID || m.Text != replySecret || m.CustomerID != nil || m.SenderVerified != nil || m.FailureCode != nil {
		t.Fatalf("message = %+v", m)
	}
	evs := eventsOfType(t, events, eventReplyCreated, 1)
	assertJSON(t, evs[0].Data, `{"ticketId":"`+f.ticket.ID+`","number":`+itoa(f.ticket.Number)+`,"messageId":"`+m.ID+`"}`)
	if evs[0].Subject != "tickets/"+f.ticket.ID || evs[0].Actor != "agent-svc" {
		t.Fatalf("event = %+v", evs[0])
	}
	entries := replyAudits(t, audits, f.ticket.ID, 1)
	e := entries[0].Entry
	if e.Result != "success" || e.Target == nil || e.Target.Type != "ticket" || e.Target.ID != f.ticket.ID ||
		e.Details["messageId"] != m.ID || e.Details["channel"] != "api" {
		t.Fatalf("audit entry = %+v", e)
	}
	for _, text := range joinedText(evs, entries) {
		if strings.Contains(text, replySecret) || strings.Contains(text, f.email) || strings.Contains(text, f.subject) {
			t.Fatalf("an event or an audit entry has the text of the reply: %s", text)
		}
	}
	time.Sleep(settle)
	if n := replyEventCount(events, f.ticket.ID); n != 1 {
		t.Fatalf("events = %d, want 1", n)
	}
	if n := replyAuditCount(t, audits, f.ticket.ID); n != 1 {
		t.Fatalf("audit entries = %d, want 1", n)
	}
	var status string
	if err := f.srv.Pool(t).QueryRow(context.Background(), `SELECT delivery_status FROM ticket_messages WHERE id = $1`, m.ID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("delivery status = %q, error = %v", status, err)
	}
	if *m.DeliveryStatus != "pending" {
		t.Fatalf("the response has the delivery status %q", *m.DeliveryStatus)
	}
	// The row of the reply has the data of the email request. It has the number of the ticket.
	var subject string
	if err := f.srv.Pool(t).QueryRow(context.Background(), `SELECT email_request->>'subject' FROM ticket_messages WHERE id = $1`, m.ID).Scan(&subject); err != nil || subject != f.mailSubject() {
		t.Fatalf("subject = %q, error = %v", subject, err)
	}
}

// I7: a token with the write scope only gives 403 and one denied entry.
func TestReplies_I7_Denied(t *testing.T) {
	_, audits := readers(t)
	f := newFixture(t)
	token := scopedToken(t, ticketWrite, ticketRead)
	resp := postReply(t, f.srv, token, f.ticket.ID, replySecret, "")
	if resp.Status != http.StatusForbidden || problemOf(t, resp).Code != "insufficient_scope" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := replyAudits(t, audits, f.ticket.ID, 1)
	e := entries[0].Entry
	if e.Result != "denied" || e.Target == nil || e.Target.ID != f.ticket.ID {
		t.Fatalf("audit entry = %+v", e)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// I8: a list of an unknown ticket gives 404.
func TestReplies_I8_ListUnknownTicket(t *testing.T) {
	f := newFixture(t)
	resp := listMessages(t, f.srv, f.token, unknownID, "")
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "ticket_not_found" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "404", resp)
}

// I13: GET /v1/tickets/{id} has the channel.
func TestReplies_I13_TicketChannel(t *testing.T) {
	f := newFixture(t)
	resp := f.srv.Do(t, http.MethodGet, "/v1/tickets/"+f.ticket.ID, f.token, nil)
	var tk ticket
	resp.JSON(t, &tk)
	if resp.Status != http.StatusOK || tk.Channel != "api" || f.ticket.Channel != "api" {
		t.Fatalf("status = %d, channel = %q, created channel = %q", resp.Status, tk.Channel, f.ticket.Channel)
	}
	assertSchema(t, "Ticket", resp.Body)
}

// I14: each REST response of the new routes is valid against the contract.
func TestReplies_I14_ContractSchemas(t *testing.T) {
	f := newFixture(t, offline)
	insertCustomerMessage(t, f.srv, f, "<c1@customer.test>", "Hello", time.Now().Add(-time.Minute))
	reply := postReply(t, f.srv, f.token, f.ticket.ID, "Hello back", "")
	assertSchema(t, "TicketMessage", reply.Body)
	list := listMessages(t, f.srv, f.token, f.ticket.ID, "")
	assertSchema(t, "TicketMessagePage", list.Body)
	var page messagePage
	list.JSON(t, &page)
	if len(page.Items) != 2 || page.Items[0].Kind != "customer_email" || page.Items[1].Kind != "agent_reply" {
		t.Fatalf("page = %+v", page)
	}
	// The error bodies.
	for name, resp := range map[string]testserver.Response{
		"404 list":  listMessages(t, f.srv, f.token, unknownID, ""),
		"404 reply": postReply(t, f.srv, f.token, unknownID, "x", ""),
		"422":       postReply(t, f.srv, f.token, f.ticket.ID, "", ""),
		"400":       postReplyBody(t, f.srv, f.token, f.ticket.ID, []byte("{"), ""),
	} {
		var schema string
		switch name {
		case "404 list", "404 reply":
			schema = "HelpdeskNotFound"
		case "422":
			schema = "HelpdeskUnprocessableContent"
		case "400":
			schema = "HelpdeskBadRequest"
		}
		assertSchema(t, schema, resp.Body)
	}
	denied := postReply(t, f.srv, scopedToken(t, ticketRead), f.ticket.ID, "x", "")
	assertSchema(t, "HelpdeskForbidden", denied.Body)
	unauth := listMessages(t, f.srv, "", f.ticket.ID, "")
	assertSchema(t, "HelpdeskUnauthorized", unauth.Body)
}

// I23: a reply to an unknown ticket gives 404 and an invalid entry. A body that
// is not JSON gives 400 and an invalid entry.
func TestReplies_I23_Refused(t *testing.T) {
	_, audits := readers(t)
	f := newFixture(t)
	resp := postReply(t, f.srv, f.token, unknownID, "x", "")
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "ticket_not_found" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = postReplyBody(t, f.srv, f.token, f.ticket.ID, []byte("not json"), "")
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_request" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := auditOf(t, audits, actionTicketReply, 2)
	if entries[0].Entry.Result != "invalid" || entries[0].Entry.Details["code"] != "ticket_not_found" ||
		entries[1].Entry.Result != "invalid" || entries[1].Entry.Details["code"] != "invalid_request" ||
		entries[1].Entry.Target == nil || entries[1].Entry.Target.ID != f.ticket.ID {
		t.Fatalf("audit entries = %+v", entries)
	}
	// The text rules.
	for name, body := range map[string]string{"empty": "", "too long": strings.Repeat("a", 65537)} {
		resp = postReply(t, f.srv, f.token, f.ticket.ID, body, "")
		if resp.Status != http.StatusUnprocessableEntity || problemOf(t, resp).Code != "validation_failed" {
			t.Errorf("%s: status = %d, body = %s", name, resp.Status, resp.Body)
		}
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

// I24: the cache headers of each response of the new routes.
func TestReplies_I24_NoStore(t *testing.T) {
	f := newFixture(t, offline)
	closed := mustTicket(t, f.srv, f.token, f.customer.ID, "Closed one", nil)
	mustPatchTicket(t, f.srv, f.token, closed.ID, map[string]any{"status": "closed"})
	responses := map[string]testserver.Response{
		"202": postReply(t, f.srv, f.token, f.ticket.ID, "x", ""),
		"200": listMessages(t, f.srv, f.token, f.ticket.ID, ""),
		"400": listMessages(t, f.srv, f.token, f.ticket.ID, "?pageSize=99"),
		"403": postReply(t, f.srv, scopedToken(t, ticketRead), f.ticket.ID, "x", ""),
		"404": postReply(t, f.srv, f.token, unknownID, "x", ""),
		"409": postReply(t, f.srv, f.token, closed.ID, "x", ""),
		"422": postReply(t, f.srv, f.token, f.ticket.ID, "", ""),
	}
	want := map[string]int{"202": 202, "200": 200, "400": 400, "403": 403, "404": 404, "409": 409, "422": 422}
	for name, resp := range responses {
		if resp.Status != want[name] {
			t.Errorf("%s: status = %d, body = %s", name, resp.Status, resp.Body)
		}
		assertNoStore(t, name, resp)
	}
	if code := problemOf(t, responses["409"]).Code; code != "ticket_closed" {
		t.Errorf("409 code = %q", code)
	}
	if responses["409"].Header.Get("Retry-After") != "" {
		t.Error("the 409 ticket_closed has a Retry-After header")
	}
	// A reply on a closed ticket changes no row.
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1`, closed.ID); n != 0 {
		t.Fatalf("rows on the closed ticket = %d", n)
	}
}

// I25: a viewer lists the messages and cannot reply.
func TestReplies_I25_Viewer(t *testing.T) {
	_, audits := readers(t)
	f := newFixture(t)
	viewer := viewerToken(t)
	resp := listMessages(t, f.srv, viewer, f.ticket.ID, "")
	if resp.Status != http.StatusOK {
		t.Fatalf("list: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = postReply(t, f.srv, viewer, f.ticket.ID, "x", "")
	if resp.Status != http.StatusForbidden || problemOf(t, resp).Code != "insufficient_scope" {
		t.Fatalf("reply: status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := replyAudits(t, audits, f.ticket.ID, 1)
	if entries[0].Entry.Result != "denied" || entries[0].Entry.Target == nil || entries[0].Entry.Target.ID != f.ticket.ID {
		t.Fatalf("audit entry = %+v", entries[0].Entry)
	}
}

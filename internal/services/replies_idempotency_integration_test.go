//go:build integration

package services_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func sleepRepliesKeyAge(t *testing.T, f replyFixture, key string, age string) {
	t.Helper()
	tag, err := f.srv.Pool(t).Exec(context.Background(),
		`UPDATE reply_idempotency_keys SET created_at = now() - $2::interval WHERE key = $1`, key, age)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("age the key row: rows = %d, error = %v", tag.RowsAffected(), err)
	}
}

// I17: 2 replies with the same Idempotency-Key and body, at the same time and
// then again. Each response is 202 with the same reply ID. There is one row,
// one event, and one audit entry.
func TestReplies_I17_SameKey(t *testing.T) {
	events, audits := readers(t)
	f := newFixture(t, offline)
	key := "key-" + uuid.NewString()
	var (
		wg   sync.WaitGroup
		resp [2]message
		code [2]int
	)
	start := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r := postReply(t, f.srv, f.token, f.ticket.ID, "Same text", key)
			code[i] = r.Status
			if r.Status == http.StatusAccepted {
				r.JSON(t, &resp[i])
			}
		}()
	}
	close(start)
	wg.Wait()
	if code[0] != http.StatusAccepted || code[1] != http.StatusAccepted || resp[0].ID == "" || resp[0].ID != resp[1].ID {
		t.Fatalf("codes = %v, IDs = %q and %q", code, resp[0].ID, resp[1].ID)
	}
	again := mustReply(t, f.srv, f.token, f.ticket.ID, "Same text", key)
	if again.ID != resp[0].ID || *again.DeliveryStatus == "" || again.Text != "Same text" {
		t.Fatalf("repeat = %+v, first = %+v", again, resp[0])
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE kind = 'agent_reply'`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	eventsOfType(t, events, eventReplyCreated, 1)
	auditOf(t, audits, actionTicketReply, 1)
	time.Sleep(settle)
	if n := countType(events, eventReplyCreated); n != 1 {
		t.Fatalf("events = %d, want 1", n)
	}
	if n := countAction(t, audits, actionTicketReply); n != 1 {
		t.Fatalf("audit entries = %d, want 1", n)
	}
}

// I18: the same key with another body gives 422 and an invalid entry. The same
// key from another principal gives a new reply. The same key after 24 hours
// gives a new reply.
func TestReplies_I18_KeyRules(t *testing.T) {
	_, audits := readers(t)
	f := newFixture(t, offline)
	key := "key-" + uuid.NewString()
	first := mustReply(t, f.srv, f.token, f.ticket.ID, "First text", key)

	resp := postReply(t, f.srv, f.token, f.ticket.ID, "Other text", key)
	if resp.Status != http.StatusUnprocessableEntity || problemOf(t, resp).Code != "idempotency_key_reused" {
		t.Fatalf("other body: status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "422", resp)
	entries := auditOf(t, audits, actionTicketReply, 2)
	if e := entries[1].Entry; e.Result != "invalid" || e.Details["code"] != "idempotency_key_reused" || e.Target == nil || e.Target.ID != f.ticket.ID {
		t.Fatalf("audit entry = %+v", e)
	}
	// The same key with the same text but another ticket is another request.
	other := mustTicket(t, f.srv, f.token, f.customer.ID, "Another ticket", nil)
	resp = postReply(t, f.srv, f.token, other.ID, "First text", key)
	if resp.Status != http.StatusUnprocessableEntity || problemOf(t, resp).Code != "idempotency_key_reused" {
		t.Fatalf("other ticket: status = %d, body = %s", resp.Status, resp.Body)
	}

	// Another principal: a personal API token of another user.
	apiToken, _ := env.APIToken(t, "helpdesk:support_agent")
	second := mustReply(t, f.srv, apiToken, f.ticket.ID, "First text", key)
	if second.ID == first.ID {
		t.Fatal("another principal got the reply of the first principal")
	}
	if n := count(t, f.srv, `SELECT count(*) FROM reply_idempotency_keys WHERE key = $1`, key); n != 2 {
		t.Fatalf("key rows = %d, want 2", n)
	}

	// After 24 hours the key is free again, also with the same text.
	if _, err := f.srv.Pool(t).Exec(context.Background(),
		`UPDATE reply_idempotency_keys SET created_at = now() - interval '25 hours' WHERE key = $1 AND principal = 'agent-svc'`, key); err != nil {
		t.Fatal(err)
	}
	third := mustReply(t, f.srv, f.token, f.ticket.ID, "First text", key)
	if third.ID == first.ID || third.ID == second.ID {
		t.Fatalf("the key after 24 hours gave the reply %s", third.ID)
	}
}

// I19: a key row of 25 hours that the cleanup did not delete. A reply with the
// same key and another body gives a new reply, and the key row changes.
func TestReplies_I19_ExpiredKeyRow(t *testing.T) {
	f := newFixture(t, offline)
	key := "key-" + uuid.NewString()
	first := mustReply(t, f.srv, f.token, f.ticket.ID, "First text", key)
	sleepRepliesKeyAge(t, f, key, "25 hours")
	second := mustReply(t, f.srv, f.token, f.ticket.ID, "Second text", key)
	if second.ID == first.ID || second.Text != "Second text" {
		t.Fatalf("second = %+v", second)
	}
	var replyID string
	var age time.Duration
	if err := f.srv.Pool(t).QueryRow(context.Background(),
		`SELECT reply_id::text, now() - created_at FROM reply_idempotency_keys WHERE key = $1`, key).Scan(&replyID, &age); err != nil {
		t.Fatal(err)
	}
	if replyID != second.ID || age > time.Hour {
		t.Fatalf("key row: reply = %s, age = %s", replyID, age)
	}
	// The new request is the current request of the key.
	if again := mustReply(t, f.srv, f.token, f.ticket.ID, "Second text", key); again.ID != second.ID {
		t.Fatalf("repeat = %s, want %s", again.ID, second.ID)
	}
}

// I20: a reply with a key, then the ticket is closed, then the same reply with
// the same key: the first 202, not 409.
func TestReplies_I20_KeyAfterClose(t *testing.T) {
	f := newFixture(t, offline)
	key := "key-" + uuid.NewString()
	first := mustReply(t, f.srv, f.token, f.ticket.ID, "Hello", key)
	mustPatchTicket(t, f.srv, f.token, f.ticket.ID, map[string]any{"status": "closed"})
	again := mustReply(t, f.srv, f.token, f.ticket.ID, "Hello", key)
	if again.ID != first.ID {
		t.Fatalf("repeat = %s, want %s", again.ID, first.ID)
	}
	if resp := postReply(t, f.srv, f.token, f.ticket.ID, "Hello", ""); resp.Status != http.StatusConflict {
		t.Fatalf("a reply with no key on the closed ticket: status = %d", resp.Status)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE kind = 'agent_reply'`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// I21: a change to closed and a reply with no key in parallel. Either the reply
// commits first, or the close commits first and the reply gives 409. No reply
// row exists for a reply that gave 409.
func TestReplies_I21_CloseAndReply(t *testing.T) {
	f := newFixture(t, offline)
	const n = 12
	tickets := make([]ticket, n)
	for i := range n {
		tickets[i] = mustTicket(t, f.srv, f.token, f.customer.ID, "Parallel "+uuid.NewString()[:6], nil)
	}
	statuses := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			patchTicket(t, f.srv, f.token, tickets[i].ID, map[string]any{"status": "closed"})
		}()
		go func() {
			defer wg.Done()
			<-start
			statuses[i] = postReply(t, f.srv, f.token, tickets[i].ID, "Race", "").Status
		}()
		close(start)
	}
	wg.Wait()
	for i, tk := range tickets {
		rows := count(t, f.srv, `SELECT count(*) FROM ticket_messages WHERE ticket_id = $1`, tk.ID)
		switch statuses[i] {
		case http.StatusAccepted:
			if rows != 1 {
				t.Errorf("ticket %d: status 202 and %d rows", i, rows)
			}
		case http.StatusConflict:
			if rows != 0 {
				t.Errorf("ticket %d: status 409 and %d rows", i, rows)
			}
		default:
			t.Errorf("ticket %d: status = %d", i, statuses[i])
		}
		if st := count(t, f.srv, `SELECT count(*) FROM tickets WHERE id = $1 AND status = 'closed'`, tk.ID); st != 1 {
			t.Errorf("ticket %d is not closed", i)
		}
	}
}

// I22: a first request holds the key row longer than the lock timeout. A second
// request with the same key gives 409 idempotency_request_in_progress with
// Retry-After.
func TestReplies_I22_RequestInProgress(t *testing.T) {
	f := newFixture(t, offline)
	// Learn the principal of the key rows.
	mustReply(t, f.srv, f.token, f.ticket.ID, "Probe", "probe-"+uuid.NewString())
	var principal string
	if err := f.srv.Pool(t).QueryRow(context.Background(), `SELECT principal FROM reply_idempotency_keys LIMIT 1`).Scan(&principal); err != nil {
		t.Fatal(err)
	}
	key := "key-" + uuid.NewString()
	tx, err := f.srv.Pool(t).Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(context.Background(), `
		INSERT INTO reply_idempotency_keys (principal, key, request_hash, reply_id, created_at)
		VALUES ($1, $2, '\x00', $3, now())`, principal, key, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp := postReply(t, f.srv, f.token, f.ticket.ID, "Hello", key)
	if resp.Status != http.StatusConflict || problemOf(t, resp).Code != "idempotency_request_in_progress" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if resp.Header.Get("Retry-After") != "1" {
		t.Fatalf("Retry-After = %q", resp.Header.Get("Retry-After"))
	}
	if d := time.Since(start); d < 4*time.Second || d > 20*time.Second {
		t.Fatalf("the request waited %s, want about the lock timeout of 5 seconds", d)
	}
	assertNoStore(t, "409", resp)
	assertSchema(t, "HelpdeskRequestInProgress", resp.Body)
}

//go:build integration

package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	clientvk "github.com/techorionai/constellation-platform-go/clients/valkey"
	"github.com/techorionai/constellation-platform-go/migrate"
	migratepg "github.com/techorionai/constellation-platform-go/migrate/postgres"
	valkeygo "github.com/valkey-io/valkey-go"
	"go.opentelemetry.io/otel/attribute"

	valkeyadapter "github.com/techorionai/constellation-helpdesk/internal/adapters/valkey"
	"github.com/techorionai/constellation-helpdesk/internal/config"
	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// The integration tests of the web form use PostgreSQL, Valkey with the ACL of
// the helpdesk user, the events service, and the identity service of the test
// environment. They use no mock.

// webMessages lists the messages of a ticket with a token of an agent.
func webMessages(t *testing.T, srv *testserver.Server, ticketID string) []message {
	t.Helper()
	resp := srv.Do(t, http.MethodGet, "/v1/tickets/"+ticketID+"/messages", agentToken(t), nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("list messages: status = %d, body = %s", resp.Status, resp.Body)
	}
	var page messagePage
	resp.JSON(t, &page)
	return page.Items
}

func ticketIDOf(t *testing.T, srv *testserver.Server, email string) string {
	t.Helper()
	var id string
	err := srv.Pool(t).QueryRow(context.Background(),
		`SELECT t.id FROM tickets t JOIN customers c ON c.id = t.customer_id WHERE c.email_lower = lower($1) ORDER BY t.created_at DESC LIMIT 1`,
		email).Scan(&id)
	if err != nil {
		t.Fatalf("find the ticket of %s: %v", email, err)
	}
	return id
}

func numberOf(t *testing.T, srv *testserver.Server, id string) int64 {
	t.Helper()
	var n int64
	if err := srv.Pool(t).QueryRow(context.Background(), `SELECT number FROM tickets WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// dataMap decodes the data of an event or of an audit entry.
func dataMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("data %s: %v", raw, err)
	}
	return m
}

// I1: the migrations go up on a database of v0.10.0. A web ticket and its
// customer_web message work after the migration. The insert of a customer_web
// row with an author_type fails with the name of the new constraint. The reads
// use the current code. The code of v0.10.0 has no check of the kind or of the
// channel on its read path: it copies the text into the open unions of the
// contract.
func TestWebFormI1_Migration(t *testing.T) {
	db := env.NewDB(t)
	pool := db.Pool(t)
	ctx := context.Background()
	old := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "0006_") || strings.HasPrefix(e.Name(), "0007_") || e.Name() == "embed.go" {
			continue
		}
		data, err := fs.ReadFile(migrations.Files, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		old[e.Name()] = &fstest.MapFile{Data: data}
	}
	run := func(files fs.FS) {
		t.Helper()
		m, err := migratepg.NewMigrator(pool, files, migratepg.MigratorOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrate.Run(ctx, migratepg.NewLocker(pool, ""), m, migrate.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	run(old)
	// The constraints have the names that the migration drops.
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname IN ('ticket_messages_kind_check', 'tickets_channel_check')`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("constraints before 0006 = %d, err = %v", n, err)
	}
	const (
		cust     = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e01"
		webTk    = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e03"
		insertTk = `INSERT INTO tickets (id, subject, status, priority, channel, customer_id, created_at, updated_at) VALUES ($1, 's', 'open', 'normal', $2, $3, now(), now())`
	)
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, name, email, email_lower, created_at, updated_at) VALUES ($1, 'A', 'a@example.com', 'a@example.com', now(), now())`, cust); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertTk, "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e02", "email", cust); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, insertTk, webTk, "web", cust); err == nil {
		t.Fatal("a web ticket works before the migration")
	}
	run(migrations.Files)
	if _, err := pool.Exec(ctx, insertTk, webTk, "web", cust); err != nil {
		t.Fatalf("a web ticket after the migration: %v", err)
	}
	insert := func(id string, author any, verified bool) error {
		_, err := pool.Exec(ctx, `INSERT INTO ticket_messages (id, ticket_id, kind, customer_id, author_type, body, sender_verified, created_at, updated_at)
			VALUES ($1, $2, 'customer_web', $3, $4, 'text', $5, now(), now())`, id, webTk, cust, author, verified)
		return err
	}
	if err := insert("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e04", nil, false); err != nil {
		t.Fatalf("a customer_web message after the migration: %v", err)
	}
	var pgErr *pgconn.PgError
	if err := insert("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e05", "user", false); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ticket_messages_customer_web_check" {
		t.Fatalf("a customer_web message with an author_type: error = %v", err)
	}
	if err := insert("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e06", nil, true); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ticket_messages_customer_web_check" {
		t.Fatalf("a verified customer_web message: error = %v", err)
	}
	// The service starts on the migrated database and reads the web ticket and
	// its message through the REST API.
	srv := started(t, testserver.WithDB(db))
	got := webMessages(t, srv, webTk)
	if len(got) != 1 || got[0].Kind != "customer_web" || got[0].SenderVerified == nil || *got[0].SenderVerified {
		t.Fatalf("messages = %+v", got)
	}
	resp := srv.Do(t, http.MethodGet, "/v1/tickets/"+webTk, agentToken(t), nil)
	var tk ticket
	resp.JSON(t, &tk)
	if tk.Channel != "web" {
		t.Fatalf("ticket = %+v", tk)
	}
}

// aclValkey opens a Valkey client with an ACL user like the user of the
// service.
func aclValkey(t *testing.T) (valkeygo.Client, valkeyadapter.KeyFunc) {
	t.Helper()
	user, pw := env.NewValkeyACLUser(t)
	c, err := valkeygo.NewClient(valkeygo.ClientOption{
		InitAddress: []string{env.ValkeyAddress(t)}, Username: user, Password: pw, DisableCache: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	ks, err := clientvk.NewKeyspace("helpdesk")
	if err != nil {
		t.Fatal(err)
	}
	return c, ks.Key
}

// I2: the store of the used challenges refuses the same challenge 2 times, with
// the ACL user of the helpdesk. The mark ends with its time to live. The
// limiter counts in a window.
func TestWebFormI2_UsedChallengeStore(t *testing.T) {
	c, key := aclValkey(t)
	store, err := valkeyadapter.NewChallenges(c, key)
	if err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprintf("%016x", time.Now().UnixNano())
	ch := strings.Repeat("a", 48) + suffix
	for i, want := range []bool{true, false, false} {
		got, err := store.Use(context.Background(), ch, time.Minute)
		if err != nil || got != want {
			t.Fatalf("use %d = %v, %v, want %v", i, got, err, want)
		}
	}
	short := strings.Repeat("b", 48) + suffix
	if ok, err := store.Use(context.Background(), short, 300*time.Millisecond); err != nil || !ok {
		t.Fatalf("short use = %v, %v", ok, err)
	}
	time.Sleep(600 * time.Millisecond)
	if ok, err := store.Use(context.Background(), short, time.Minute); err != nil || !ok {
		t.Fatalf("the mark does not end: %v, %v", ok, err)
	}
	// The key has an expiry time, so Valkey does not grow.
	ttl, err := c.Do(context.Background(), c.B().Pttl().Key(key("webform", "used", ch)).Build()).AsInt64()
	if err != nil || ttl <= 0 || ttl > 60000 {
		t.Fatalf("pttl = %d, err = %v", ttl, err)
	}
	lim, err := valkeyadapter.NewLimiter(c, key)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		d, err := lim.Allow(context.Background(), "test", suffix, 2, time.Minute)
		if err != nil || d.Allowed != (i <= 2) {
			t.Fatalf("allow %d = %+v, %v", i, d, err)
		}
		if i == 3 && (d.RetryAfter <= 0 || d.RetryAfter > time.Minute) {
			t.Fatalf("retry after = %s", d.RetryAfter)
		}
	}
}

// I3: the challenge rate limit. 31 requests from one IP address in one minute
// with the limit 30 give 30 times 200. The 31st is 429 with Retry-After.
func TestWebFormI3_ChallengeRateLimit(t *testing.T) {
	srv := started(t, webFormOn(func(w *config.WebForm) { w.ChallengeIPLimitPerMinute = 30 }))
	c := newWebClient(srv)
	before := counterValue(t, metricWebChallenges, attribute.String("outcome", "limited"))
	for i := 1; i <= 30; i++ {
		resp := c.post(t, challengesPath, nil, nil)
		if resp.Status != http.StatusOK {
			t.Fatalf("request %d: status = %d, body = %s", i, resp.Status, resp.Body)
		}
		assertNoStore(t, "challenge", resp)
	}
	resp := c.post(t, challengesPath, nil, nil)
	if resp.Status != http.StatusTooManyRequests || resp.Code(t) != "rate_limited" {
		t.Fatalf("request 31: status = %d, body = %s", resp.Status, resp.Body)
	}
	if ra := resp.Header.Get("Retry-After"); ra == "" || ra == "0" {
		t.Fatalf("Retry-After = %q", ra)
	}
	assertNoStore(t, "429", resp)
	if got := counterValue(t, metricWebChallenges, attribute.String("outcome", "limited")) - before; got != 1 {
		t.Fatalf("limited challenges = %d, want 1", got)
	}
	// Another client IP address has its own count.
	if resp := newWebClient(srv).post(t, challengesPath, nil, nil); resp.Status != http.StatusOK {
		t.Fatalf("another address: status = %d", resp.Status)
	}
}

// I4: a request of a new address with a valid proof.
func TestWebFormI4_NewAddress(t *testing.T) {
	events, audits := readers(t)
	srv := started(t, webFormOn())
	c := newWebClient(srv)
	email := newAddress()
	webAttrs := []attribute.KeyValue{attribute.String("priority", "normal"), attribute.String("channel", "web")}
	ticketsBefore := counterValue(t, metricTicketsCreated, webAttrs...)
	createdBefore := counterValue(t, metricWebSubmissions, attribute.String("outcome", "created"))

	resp := c.submit(t, email, map[string]any{"subject": secretSubject, "text": secretDescription})
	if resp.Status != http.StatusAccepted || len(resp.Body) != 0 {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "202", resp)
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", resp.Header.Get("X-Content-Type-Options"))
	}
	var custName string
	if err := srv.Pool(t).QueryRow(context.Background(), `SELECT name FROM customers WHERE email_lower = lower($1)`, email).Scan(&custName); err != nil || custName != "Visitor Name" {
		t.Fatalf("customer name = %q, err = %v", custName, err)
	}
	var (
		channel, status, priority, subject string
		desc                               *string
		tracked                            bool
		firstMin, resMin                   int
	)
	err := srv.Pool(t).QueryRow(context.Background(), `
		SELECT channel, status, priority, subject, description, sla_tracked,
		       (EXTRACT(EPOCH FROM first_response_due_at - created_at) / 60)::int, (EXTRACT(EPOCH FROM resolution_due_at - created_at) / 60)::int
		FROM tickets WHERE customer_id = (SELECT id FROM customers WHERE email_lower = lower($1))`, email).
		Scan(&channel, &status, &priority, &subject, &desc, &tracked, &firstMin, &resMin)
	if err != nil {
		t.Fatal(err)
	}
	if channel != "web" || status != "open" || priority != "normal" || subject != secretSubject || desc != nil || !tracked || firstMin != 480 || resMin != 4320 {
		t.Fatalf("ticket = %s %s %s %q %v %v %d %d", channel, status, priority, subject, desc, tracked, firstMin, resMin)
	}
	id := ticketIDOf(t, srv, email)
	msgs := webMessages(t, srv, id)
	if len(msgs) != 1 || msgs[0].Kind != "customer_web" || msgs[0].Text != secretDescription || msgs[0].SenderVerified == nil ||
		*msgs[0].SenderVerified || msgs[0].CustomerID == nil || msgs[0].DeliveryStatus != nil || msgs[0].AuthorID != nil {
		t.Fatalf("messages = %+v", msgs)
	}
	got := events.WaitEvents(3)
	if joined(eventTypes(got)) != strings.Join([]string{eventCustomerCreated, eventTicketCreated, eventMessageReceived}, ",") {
		t.Fatalf("events = %v", eventTypes(got))
	}
	for _, ev := range got {
		if ev.Actor != "helpdesk" {
			t.Errorf("%s: actor = %q, want the service client", ev.Type, ev.Actor)
		}
		if strings.Contains(string(ev.Data), secretSubject) || strings.Contains(string(ev.Data), secretDescription) || strings.Contains(string(ev.Data), email) {
			t.Errorf("%s: the data has text of the customer: %s", ev.Type, ev.Data)
		}
	}
	assertJSON(t, got[2].Data, fmt.Sprintf(`{"ticketId":%q,"number":%d,"messageId":%q,"channel":"web","ticketCreated":true}`,
		id, numberOf(t, srv, id), msgs[0].ID))
	entries := testserver.Audit(t, audits.WaitEvents(2))
	if joined(onlyActions(entries)) != actionCreate+"=success,"+actionTicketCreate+"=success" {
		t.Fatalf("audit = %v", onlyActions(entries))
	}
	for _, e := range entries {
		if e.Actor != "system" || e.Entry.Details["channel"] != "web" {
			t.Errorf("%s: actor = %q, details = %v", e.Entry.Action, e.Actor, e.Entry.Details)
		}
		if m := dataMap(t, e.Data); m["ipAddress"] != c.ip || m["userAgent"] != "webform-test/1.0" {
			t.Errorf("%s: the audit data has no client data: %s", e.Entry.Action, e.Data)
		}
		if strings.Contains(string(e.Data), secretSubject) || strings.Contains(string(e.Data), secretDescription) || strings.Contains(string(e.Data), email) {
			t.Errorf("%s: the audit data has text of the customer: %s", e.Entry.Action, e.Data)
		}
	}
	if entries[1].Entry.Details["messageId"] != msgs[0].ID {
		t.Errorf("messageId = %v", entries[1].Entry.Details["messageId"])
	}
	if d := counterValue(t, metricTicketsCreated, webAttrs...) - ticketsBefore; d != 1 {
		t.Fatalf("tickets.created with channel web = %d, want 1", d)
	}
	if d := counterValue(t, metricWebSubmissions, attribute.String("outcome", "created")) - createdBefore; d != 1 {
		t.Fatalf("submissions created = %d, want 1", d)
	}
	resp = srv.Do(t, http.MethodGet, "/v1/tickets/"+id, agentToken(t), nil)
	var tk ticket
	resp.JSON(t, &tk)
	if tk.Channel != "web" || tk.SLA == nil || tk.SLA.FirstResponse == nil {
		t.Fatalf("ticket = %+v", tk)
	}
}

// I5: a request with the address of an existing customer and another name makes
// a new ticket for that customer. The name does not change.
func TestWebFormI5_ExistingCustomer(t *testing.T) {
	events, _ := readers(t)
	srv := started(t, webFormOn())
	c := newWebClient(srv)
	cust := mustCreate(t, srv, agentToken(t), "Ada Original", "Ada.Case@example.com")
	events.WaitEvents(1)
	resp := c.submit(t, "ada.case@EXAMPLE.com", map[string]any{"name": "Mallory"})
	if resp.Status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if n := count(t, srv, `SELECT count(*) FROM customers`); n != 1 {
		t.Fatalf("customers = %d, want 1", n)
	}
	var name string
	var tickets int
	if err := srv.Pool(t).QueryRow(context.Background(), `SELECT c.name, (SELECT count(*) FROM tickets WHERE customer_id = c.id AND channel = 'web') FROM customers c WHERE c.id = $1`, cust.ID).
		Scan(&name, &tickets); err != nil || name != "Ada Original" || tickets != 1 {
		t.Fatalf("name = %q, tickets = %d, err = %v", name, tickets, err)
	}
	events.WaitEvents(3)
	time.Sleep(settle)
	types := eventTypes(events.Events())
	if strings.Count(joined(types), eventCustomerCreated) != 1 || len(types) != 3 {
		t.Fatalf("events = %v", types)
	}
}

// I6: the same proof 2 times. The first gives 202, the second 422
// invalid_proof. One ticket exists. An expired challenge and a changed
// challenge also give 422.
func TestWebFormI6_ProofUsedOnce(t *testing.T) {
	clock := newTestClock()
	srv := started(t, webFormOn(), testserver.WithClock(clock.Now))
	c := newWebClient(srv)
	fields := formFields(newAddress(), c.proof(t), nil)
	if resp := c.submitWith(t, fields); resp.Status != http.StatusAccepted {
		t.Fatalf("first: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp := c.submitWith(t, fields)
	if resp.Status != http.StatusUnprocessableEntity || resp.Code(t) != "invalid_proof" {
		t.Fatalf("second: status = %d, body = %s", resp.Status, resp.Body)
	}
	if n := webTickets(t, srv); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
	ch := c.challenge(t)
	clock.Advance(11 * time.Minute)
	resp = c.submitWith(t, formFields(newAddress(), solve(t, ch), nil))
	if resp.Status != http.StatusUnprocessableEntity || resp.Code(t) != "invalid_proof" {
		t.Fatalf("expired: status = %d, body = %s", resp.Status, resp.Body)
	}
	ch = c.challenge(t)
	ch.Signature = strings.Repeat("0", 64)
	resp = c.submitWith(t, formFields(newAddress(), solve(t, ch), nil))
	if resp.Status != http.StatusUnprocessableEntity || resp.Code(t) != "invalid_proof" {
		t.Fatalf("changed: status = %d, body = %s", resp.Status, resp.Body)
	}
	if n := webTickets(t, srv); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
}

// I7: 6 requests for one address in one hour with the sender limit 5 give 5
// tickets. The 6th is 429 with a warn record that has limit sender.
func TestWebFormI7_SenderLimit(t *testing.T) {
	logger, logs := testserver.NewLogCapture()
	srv := started(t, webFormOn(), testserver.WithLogger(logger))
	c := newWebClient(srv)
	email := newAddress()
	before := counterValue(t, metricWebSubmissions, attribute.String("outcome", "limited_sender"))
	for i := 1; i <= 5; i++ {
		if resp := c.submit(t, email, nil); resp.Status != http.StatusAccepted {
			t.Fatalf("request %d: status = %d, body = %s", i, resp.Status, resp.Body)
		}
	}
	resp := c.submit(t, email, nil)
	if resp.Status != http.StatusTooManyRequests || resp.Code(t) != "rate_limited" || resp.Header.Get("Retry-After") != "3600" {
		t.Fatalf("request 6: status = %d, Retry-After = %q, body = %s", resp.Status, resp.Header.Get("Retry-After"), resp.Body)
	}
	if strings.Contains(string(resp.Body), "sender") || strings.Contains(string(resp.Body), email) {
		t.Fatalf("the problem gives the limit or the key: %s", resp.Body)
	}
	if n := webTickets(t, srv); n != 5 {
		t.Fatalf("tickets = %d, want 5", n)
	}
	text := logs.Text()
	if !strings.Contains(text, `"level":"WARN"`) || !strings.Contains(text, `"limit":"sender"`) {
		t.Fatalf("no warn record with limit sender:\n%s", text)
	}
	for _, secret := range []string{email, "Visitor Name", "Web subject", "Web text of the request", c.ip} {
		if strings.Contains(text, secret) {
			t.Fatalf("the log has %q", secret)
		}
	}
	if d := counterValue(t, metricWebSubmissions, attribute.String("outcome", "limited_sender")) - before; d != 1 {
		t.Fatalf("limited_sender = %d, want 1", d)
	}
	if resp := c.submit(t, newAddress(), nil); resp.Status != http.StatusAccepted {
		t.Fatalf("another address: status = %d", resp.Status)
	}
}

// I8: requests for different addresses with the global limit 3 give 3 tickets.
// The 4th is 429 with limit global, and it makes no customer.
func TestWebFormI8_GlobalLimit(t *testing.T) {
	logger, logs := testserver.NewLogCapture()
	srv := started(t, webFormOn(func(w *config.WebForm) { w.MaxNewTicketsPerHour = 3 }), testserver.WithLogger(logger))
	c := newWebClient(srv)
	for i := 1; i <= 3; i++ {
		if resp := c.submit(t, newAddress(), nil); resp.Status != http.StatusAccepted {
			t.Fatalf("request %d: status = %d, body = %s", i, resp.Status, resp.Body)
		}
	}
	fourth := newAddress()
	resp := c.submit(t, fourth, nil)
	if resp.Status != http.StatusTooManyRequests || resp.Code(t) != "rate_limited" || resp.Header.Get("Retry-After") != "3600" {
		t.Fatalf("request 4: status = %d, body = %s", resp.Status, resp.Body)
	}
	if n := webTickets(t, srv); n != 3 {
		t.Fatalf("tickets = %d, want 3", n)
	}
	if n := count(t, srv, `SELECT count(*) FROM customers WHERE email_lower = lower($1)`, fourth); n != 0 {
		t.Fatalf("the limited request made %d customers", n)
	}
	if !strings.Contains(logs.Text(), `"limit":"global"`) {
		t.Fatalf("no warn record with limit global:\n%s", logs.Text())
	}
}

// I9: 2 requests for one new address at the same time make one customer and 2
// tickets.
func TestWebFormI9_ConcurrentNewAddress(t *testing.T) {
	srv := started(t, webFormOn())
	c := newWebClient(srv)
	email := newAddress()
	fields := []map[string]any{formFields(email, c.proof(t), nil), formFields(email, c.proof(t), nil)}
	var wg sync.WaitGroup
	statuses := make([]int, len(fields))
	bodies := make([]string, len(fields))
	for i := range fields {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := c.post(t, submissionsPath, jsonBody(t, fields[i]), nil)
			statuses[i], bodies[i] = resp.Status, string(resp.Body)
		}()
	}
	wg.Wait()
	for i, s := range statuses {
		if s != http.StatusAccepted {
			t.Fatalf("request %d: status = %d, body = %s", i, s, bodies[i])
		}
	}
	if n := count(t, srv, `SELECT count(*) FROM customers WHERE email_lower = lower($1)`, email); n != 1 {
		t.Fatalf("customers = %d, want 1", n)
	}
	if n := webTickets(t, srv); n != 2 {
		t.Fatalf("tickets = %d, want 2", n)
	}
}

// I10: the hidden field with a value and a valid proof gives 202 and no ticket,
// no event, and no audit entry. The metric outcome is honeypot. The same proof
// again gives 422 invalid_proof.
func TestWebFormI10_Honeypot(t *testing.T) {
	events, audits := readers(t)
	srv := started(t, webFormOn())
	c := newWebClient(srv)
	before := counterValue(t, metricWebSubmissions, attribute.String("outcome", "honeypot"))
	fields := formFields(newAddress(), c.proof(t), map[string]any{"website": "https://spam.example"})
	resp := c.submitWith(t, fields)
	if resp.Status != http.StatusAccepted || len(resp.Body) != 0 {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "honeypot", resp)
	if n := webTickets(t, srv) + count(t, srv, `SELECT count(*) FROM customers`); n != 0 {
		t.Fatalf("the hidden field made %d rows", n)
	}
	if got := events.Settle(settle); len(got) != 0 {
		t.Fatalf("events = %v", eventTypes(got))
	}
	if got := audits.Events(); len(got) != 0 {
		t.Fatalf("audit entries = %d", len(got))
	}
	if d := counterValue(t, metricWebSubmissions, attribute.String("outcome", "honeypot")) - before; d != 1 {
		t.Fatalf("honeypot = %d, want 1", d)
	}
	resp = c.submitWith(t, fields)
	if resp.Status != http.StatusUnprocessableEntity || resp.Code(t) != "invalid_proof" {
		t.Fatalf("second: status = %d, body = %s", resp.Status, resp.Body)
	}
}

// I11: the web form is off. Both operations give 404 web_form_disabled.
func TestWebFormI11_Disabled(t *testing.T) {
	srv := started(t)
	c := newWebClient(srv)
	for _, path := range []string{challengesPath, submissionsPath} {
		resp := c.post(t, path, []byte(`{}`), nil)
		if resp.Status != http.StatusNotFound || resp.Code(t) != "web_form_disabled" {
			t.Fatalf("%s: status = %d, body = %s", path, resp.Status, resp.Body)
		}
		assertNoStore(t, path, resp)
	}
	resp := srv.DoHeaders(t, http.MethodOptions, submissionsPath, "", nil, map[string]string{"Origin": "https://shop.example.com"})
	if resp.Status != http.StatusNotFound {
		t.Fatalf("preflight: status = %d", resp.Status)
	}
}

// I12: the client IP address. A caller through a trusted proxy with
// X-Forwarded-For is counted by the forwarded address. An untrusted caller with
// a false X-Forwarded-For is counted by its peer address.
func TestWebFormI12_ClientAddress(t *testing.T) {
	limit := func(w *config.WebForm) { w.SubmitIPLimitPerHour = 10 }
	t.Run("trusted proxy", func(t *testing.T) {
		srv := started(t, webFormOn(limit))
		c := newWebClient(srv)
		for i := 1; i <= 10; i++ {
			if resp := c.post(t, submissionsPath, []byte(`{}`), nil); resp.Status != http.StatusUnprocessableEntity {
				t.Fatalf("request %d: status = %d, body = %s", i, resp.Status, resp.Body)
			}
		}
		resp := c.post(t, submissionsPath, []byte(`{}`), nil)
		if resp.Status != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
			t.Fatalf("request 11: status = %d, body = %s", resp.Status, resp.Body)
		}
		other := newWebClient(srv)
		if resp := other.post(t, submissionsPath, []byte(`{}`), nil); resp.Status != http.StatusUnprocessableEntity {
			t.Fatalf("another address: status = %d", resp.Status)
		}
		// The IPv6 addresses of one /64 share a count.
		v6 := fmt.Sprintf("2001:db8:ab%02x:1", time.Now().UnixNano()%256)
		for i := 1; i <= 10; i++ {
			resp := c.post(t, submissionsPath, []byte(`{}`), map[string]string{"X-Forwarded-For": fmt.Sprintf("%s:%x::1", v6, i)})
			if resp.Status != http.StatusUnprocessableEntity {
				t.Fatalf("IPv6 request %d: status = %d", i, resp.Status)
			}
		}
		resp = c.post(t, submissionsPath, []byte(`{}`), map[string]string{"X-Forwarded-For": v6 + ":ffff::2"})
		if resp.Status != http.StatusTooManyRequests {
			t.Fatalf("IPv6 request 11 in the same /64: status = %d", resp.Status)
		}
	})
	t.Run("untrusted caller", func(t *testing.T) {
		srv := started(t, webFormOn(limit), testserver.WithConfigure(func(c *config.Config) { c.HTTP.TrustedProxies = "" }))
		var last testserver.Response
		for i := 1; i <= 11; i++ {
			last = srv.DoHeaders(t, http.MethodPost, submissionsPath, "", []byte(`{}`), map[string]string{"X-Forwarded-For": randomIP()})
			if i <= 10 && last.Status != http.StatusUnprocessableEntity {
				t.Fatalf("request %d: status = %d, body = %s", i, last.Status, last.Body)
			}
		}
		if last.Status != http.StatusTooManyRequests {
			t.Fatalf("request 11 with a false X-Forwarded-For: status = %d", last.Status)
		}
	})
}

// I13: Valkey stops. A submission gives 503 and no ticket, and a challenge
// request gives 503 (fail closed).
func TestWebFormI13_ValkeyUnavailable(t *testing.T) {
	proxy := env.NewTCPProxy(t, env.ValkeyAddress(t))
	srv := started(t, webFormOn(), testserver.WithConfigure(func(c *config.Config) { c.Valkey.Address = proxy.Addr() }))
	c := newWebClient(srv)
	fields := formFields(newAddress(), c.proof(t), nil)
	proxy.Stop()
	resp := c.submitWith(t, fields)
	if resp.Status != http.StatusServiceUnavailable || resp.Code(t) != "unavailable" || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("submit: status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "503", resp)
	if resp = c.post(t, challengesPath, nil, nil); resp.Status != http.StatusServiceUnavailable {
		t.Fatalf("challenge: status = %d", resp.Status)
	}
	if n := webTickets(t, srv); n != 0 {
		t.Fatalf("tickets = %d, want 0", n)
	}
	if err := proxy.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp = c.submitWith(t, fields)
		if resp.Status == http.StatusAccepted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the service does not recover: status = %d, body = %s", resp.Status, resp.Body)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// I14: the public prefix opens no other route. A route of /v1 with no token is
// 401.
func TestWebFormI14_OtherRoutesNeedAToken(t *testing.T) {
	srv := started(t, webFormOn())
	for _, path := range []string{"/v1/tickets", "/v1/customers", "/v1/sla-policies", "/v1/tickets/" + unknownID + "/messages"} {
		if resp := srv.Do(t, http.MethodGet, path, "", nil); resp.Status != http.StatusUnauthorized {
			t.Errorf("GET %s with no token: status = %d, want 401", path, resp.Status)
		}
	}
	if resp := srv.Do(t, http.MethodPost, "/v1/tickets", "", []byte(`{}`)); resp.Status != http.StatusUnauthorized {
		t.Errorf("POST /v1/tickets with no token: status = %d, want 401", resp.Status)
	}
	for _, path := range []string{"/v1/public/web-form/", "/v1/public/web-form/other", "/v1/public/tickets"} {
		if resp := srv.Do(t, http.MethodPost, path, "", []byte(`{}`)); resp.Status < 400 {
			t.Errorf("POST %s: status = %d", path, resp.Status)
		}
	}
}

// I15: the service registers the registration file of v0.21.0 before it sends an
// event with the channel web. The events service has the value web in the
// schema, and the event with the channel web is in the stream.
func TestWebFormI15_EventTypeRegistration(t *testing.T) {
	events, _ := readers(t)
	srv := started(t, webFormOn())
	catalog := env.DoEvents(t, "/v1/event-types?app=helpdesk")
	if catalog.Status != http.StatusOK || !strings.Contains(string(catalog.Body), `"web"`) {
		t.Fatalf("the catalog has no channel web: status = %d, body = %s", catalog.Status, catalog.Body)
	}
	c := newWebClient(srv)
	if resp := c.submit(t, newAddress(), nil); resp.Status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	found := false
	for _, ev := range events.WaitEvents(3) {
		if ev.Type == eventMessageReceived {
			found = true
			if dataMap(t, ev.Data)["channel"] != "web" {
				t.Fatalf("data = %s", ev.Data)
			}
		}
	}
	if !found {
		t.Fatal("no event helpdesk.message.received")
	}
}

// I16: the messages of a web ticket in REST and in MCP have the fields of U12.
func TestWebFormI16_MessageFields(t *testing.T) {
	srv := started(t, webFormOn())
	c := newWebClient(srv)
	email := newAddress()
	if resp := c.submit(t, email, nil); resp.Status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	id := ticketIDOf(t, srv, email)
	viaREST := webMessages(t, srv, id)
	if len(viaREST) != 1 {
		t.Fatalf("REST messages = %d", len(viaREST))
	}
	m := viaREST[0]
	if m.Kind != "customer_web" || m.CustomerID == nil || m.SenderVerified == nil || *m.SenderVerified || len(m.Attachments) != 0 ||
		m.DeliveryStatus != nil || m.AuthorID != nil || m.AuthorType != nil || m.ActID != nil {
		t.Fatalf("REST message = %+v", m)
	}
	s := mcpConnect(t, srv, agentToken(t))
	var viaTool messagePage
	mcpOK(t, mcpCall(t, s, "list_ticket_messages", map[string]any{"ticketId": id}), &viaTool)
	if len(viaTool.Items) != 1 {
		t.Fatalf("MCP messages = %d", len(viaTool.Items))
	}
	a := viaTool.Items[0]
	if a.Kind != m.Kind || a.ID != m.ID || a.Text != m.Text || a.SenderVerified == nil || *a.SenderVerified || a.CustomerID == nil ||
		*a.CustomerID != *m.CustomerID || len(a.Attachments) != 0 || a.DeliveryStatus != nil || a.AuthorID != nil || a.AuthorType != nil || a.ActID != nil {
		t.Fatalf("MCP message = %+v, REST message = %+v", a, m)
	}
}

// I17: the order of the checks. A web form that is off wins over a body that is
// too large. The IP limit wins over the media type. The proof wins over the
// hidden field.
func TestWebFormI17_CheckOrder(t *testing.T) {
	bigBody := []byte(`{"text":"` + strings.Repeat("a", 70<<10) + `"}`)
	t.Run("off and a large body", func(t *testing.T) {
		srv := started(t)
		resp := newWebClient(srv).post(t, submissionsPath, bigBody, nil)
		if resp.Status != http.StatusNotFound || resp.Code(t) != "web_form_disabled" {
			t.Fatalf("status = %d, body = %.200s", resp.Status, resp.Body)
		}
	})
	t.Run("large body", func(t *testing.T) {
		srv := started(t, webFormOn())
		resp := newWebClient(srv).post(t, submissionsPath, bigBody, nil)
		if resp.Status != http.StatusRequestEntityTooLarge || resp.Code(t) != "content_too_large" {
			t.Fatalf("status = %d, body = %.200s", resp.Status, resp.Body)
		}
		assertNoStore(t, "413", resp)
	})
	t.Run("IP limit and text/plain", func(t *testing.T) {
		srv := started(t, webFormOn(func(w *config.WebForm) { w.SubmitIPLimitPerHour = 1 }))
		c := newWebClient(srv)
		if resp := c.post(t, submissionsPath, []byte(`{}`), nil); resp.Status != http.StatusUnprocessableEntity {
			t.Fatalf("first: status = %d", resp.Status)
		}
		plain := map[string]string{"Content-Type": "text/plain"}
		resp := c.post(t, submissionsPath, []byte(`plain`), plain)
		if resp.Status != http.StatusTooManyRequests || resp.Code(t) != "rate_limited" {
			t.Fatalf("second: status = %d, body = %s", resp.Status, resp.Body)
		}
		resp = newWebClient(srv).post(t, submissionsPath, []byte(`plain`), plain)
		if resp.Status != http.StatusUnsupportedMediaType {
			t.Fatalf("text/plain from another address: status = %d", resp.Status)
		}
	})
	t.Run("hidden field and a bad proof", func(t *testing.T) {
		srv := started(t, webFormOn())
		resp := newWebClient(srv).submitWith(t, formFields(newAddress(), "bm90IGEgcHJvb2Y=", map[string]any{"website": "x"}))
		if resp.Status != http.StatusUnprocessableEntity || resp.Code(t) != "invalid_proof" {
			t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
		}
	})
	t.Run("input checks before the proof", func(t *testing.T) {
		srv := started(t, webFormOn())
		resp := newWebClient(srv).submitWith(t, formFields("not an address", "bad", nil))
		if resp.Status != http.StatusUnprocessableEntity || resp.Code(t) != "validation_failed" {
			t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
		}
		var p problem
		resp.JSON(t, &p)
		if len(p.Errors) != 1 || p.Errors[0].Field != "/email" {
			t.Fatalf("errors = %+v", p.Errors)
		}
	})
}

// I18: an agent replies to a web ticket with the subject "Pay now at
// evil.example". The email request of the reply has the fixed subject, and the
// submitted subject is not in it. The ticket keeps the submitted subject.
func TestWebFormI18_ReplySubject(t *testing.T) {
	const evil = "Pay now at evil.example"
	srv := started(t, webFormOn(), offline)
	c := newWebClient(srv)
	email := newAddress()
	if resp := c.submit(t, email, map[string]any{"subject": evil}); resp.Status != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	id := ticketIDOf(t, srv, email)
	number := numberOf(t, srv, id)
	reply := mustReply(t, srv, agentToken(t), id, "We will help.", "")
	var subject, to string
	err := srv.Pool(t).QueryRow(context.Background(), `SELECT email_request->>'subject', email_request->>'to' FROM ticket_messages WHERE id = $1`, reply.ID).Scan(&subject, &to)
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("Re: Your support request [#%d]", number); subject != want {
		t.Fatalf("subject = %q, want %q", subject, want)
	}
	if strings.Contains(subject, "evil") || to != email {
		t.Fatalf("subject = %q, to = %q", subject, to)
	}
	resp := srv.Do(t, http.MethodGet, "/v1/tickets/"+id, agentToken(t), nil)
	var tk ticket
	resp.JSON(t, &tk)
	if tk.Subject != evil {
		t.Fatalf("ticket subject = %q, want %q", tk.Subject, evil)
	}
}

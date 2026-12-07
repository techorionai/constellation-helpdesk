//go:build integration

package services_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// Action keys of the audit entries of tickets.
const (
	actionTicketCreate = "helpdesk:ticket:create"
	actionTicketUpdate = "helpdesk:ticket:update"
)

// ticket is the Ticket model of the contract.
type ticket struct {
	ID          string    `json:"id"`
	Number      int64     `json:"number"`
	Subject     string    `json:"subject"`
	Description *string   `json:"description"`
	Status      string    `json:"status"`
	Priority    string    `json:"priority"`
	Channel     string    `json:"channel"`
	CustomerID  string    `json:"customerId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	SLA         *slaState `json:"sla"`
	// Assignment is nil when the ticket has no team and no assignee.
	Assignment *assignment `json:"assignment"`
}

type ticketPage struct {
	Items         []ticket `json:"items"`
	NextPageToken string   `json:"nextPageToken"`
}

func postTicket(t *testing.T, srv *testserver.Server, token string, body map[string]any) testserver.Response {
	t.Helper()
	return srv.Do(t, http.MethodPost, "/v1/tickets", token, jsonBody(t, body))
}

func patchTicket(t *testing.T, srv *testserver.Server, token, id string, body map[string]any) testserver.Response {
	t.Helper()
	return srv.Do(t, http.MethodPatch, "/v1/tickets/"+id, token, jsonBody(t, body))
}

// mustTicket creates a ticket and expects 201.
func mustTicket(t *testing.T, srv *testserver.Server, token, customerID, subject string, extra map[string]any) ticket {
	t.Helper()
	body := map[string]any{"customerId": customerID, "subject": subject}
	for k, v := range extra {
		body[k] = v
	}
	resp := postTicket(t, srv, token, body)
	if resp.Status != http.StatusCreated {
		t.Fatalf("create ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

func mustPatchTicket(t *testing.T, srv *testserver.Server, token, id string, body map[string]any) ticket {
	t.Helper()
	resp := patchTicket(t, srv, token, id, body)
	if resp.Status != http.StatusOK {
		t.Fatalf("update ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

func listTickets(t *testing.T, srv *testserver.Server, token, query string) ticketPage {
	t.Helper()
	resp := srv.Do(t, http.MethodGet, "/v1/tickets"+query, token, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("list tickets %q: status = %d, body = %s", query, resp.Status, resp.Body)
	}
	var page ticketPage
	resp.JSON(t, &page)
	return page
}

func ids(items []ticket) []string {
	out := make([]string, 0, len(items))
	for _, tk := range items {
		out = append(out, tk.ID)
	}
	return out
}

// eventsOfType waits until the reader has at least n events of the type, and
// returns the events of the type.
func eventsOfType(t *testing.T, r *testserver.StreamReader, typ string, n int) []testserver.CloudEvent {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var out []testserver.CloudEvent
		for _, ev := range r.Events() {
			if ev.Type == typ {
				out = append(out, ev)
			}
		}
		if len(out) >= n {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stream has %d events of the type %s after 30 seconds, want %d", len(out), typ, n)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// auditOf waits until the reader has at least n audit entries of the action,
// and returns the entries of the action.
func auditOf(t *testing.T, r *testserver.StreamReader, action string, n int) []testserver.AuditEntry {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var out []testserver.AuditEntry
		for _, e := range testserver.Audit(t, r.Events()) {
			if e.Entry.Action == action {
				out = append(out, e)
			}
		}
		if len(out) >= n {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("the audit stream has %d entries of the action %s after 30 seconds, want %d", len(out), action, n)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func countType(r *testserver.StreamReader, typ string) int {
	n := 0
	for _, ev := range r.Events() {
		if ev.Type == typ {
			n++
		}
	}
	return n
}

func countAction(t *testing.T, r *testserver.StreamReader, action string) int {
	t.Helper()
	n := 0
	for _, e := range testserver.Audit(t, r.Events()) {
		if e.Entry.Action == action {
			n++
		}
	}
	return n
}

// counterValue returns the value of an Int64 counter with the attributes, or 0.
func counterValue(t *testing.T, name string, attrs ...attribute.KeyValue) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	want := attribute.NewSet(attrs...)
	var total int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if m.Name != name || !ok {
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

// The texts of the customer in the tests of the tickets. They never go in an
// event or in an audit entry.
const (
	secretSubject     = "Printer-SUBJECT-Zebra"
	secretDescription = "Description-TEXT-Zebra"
)

// I1: agent-svc creates a customer and then 2 tickets.
func TestTickets_I1_Create(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")

	first := mustTicket(t, srv, token, c.ID, secretSubject, map[string]any{"description": secretDescription})
	second := mustTicket(t, srv, token, c.ID, "Second", map[string]any{"priority": "urgent"})
	if first.Status != "open" || first.Priority != "normal" || first.Number < 1 || first.CustomerID != c.ID ||
		first.Subject != secretSubject || first.Description == nil || *first.Description != secretDescription ||
		first.ID == "" || !first.CreatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("first = %+v", first)
	}
	if second.Number <= first.Number || second.Priority != "urgent" || second.Description != nil {
		t.Fatalf("second = %+v", second)
	}
	// The ticket is in the database.
	if n := count(t, srv, `SELECT count(*) FROM tickets WHERE id = $1 AND status = 'open'`, first.ID); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}

	evs := eventsOfType(t, events, "helpdesk.ticket.created", 2)
	if len(evs) != 2 {
		t.Fatalf("events = %+v", evs)
	}
	assertJSON(t, evs[0].Data, `{"ticketId":"`+first.ID+`","number":`+itoa(first.Number)+`,"status":"open","priority":"normal","customerId":"`+c.ID+`"}`)
	assertJSON(t, evs[1].Data, `{"ticketId":"`+second.ID+`","number":`+itoa(second.Number)+`,"status":"open","priority":"urgent","customerId":"`+c.ID+`"}`)
	if evs[0].Subject != "tickets/"+first.ID || evs[0].Actor != "agent-svc" || evs[0].Source != "/helpdesk" {
		t.Fatalf("event = %+v", evs[0])
	}
	entries := auditOf(t, audits, actionTicketCreate, 2)
	for i, e := range entries {
		want := []string{first.ID, second.ID}[i]
		if e.Entry.Result != "success" || e.Entry.Target == nil || e.Entry.Target.Type != "ticket" || e.Entry.Target.ID != want {
			t.Fatalf("audit entry %d = %+v", i, e.Entry)
		}
	}
	for _, text := range joinedText(evs, entries) {
		if strings.Contains(text, secretSubject) || strings.Contains(text, secretDescription) || strings.Contains(text, "Second") {
			t.Fatalf("an event or an audit entry has the text of the customer: %s", text)
		}
	}
}

func joinedText(evs []testserver.CloudEvent, entries []testserver.AuditEntry) []string {
	var out []string
	for _, ev := range evs {
		out = append(out, string(ev.Data)+ev.Subject)
	}
	for _, e := range entries {
		out = append(out, string(e.Data)+e.Entry.Summary)
	}
	return out
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// I2: a create with an unknown customer gives 422 and an invalid entry.
func TestTickets_I2_CustomerUnknown(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)

	resp := postTicket(t, srv, token, map[string]any{"customerId": "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", "subject": "S"})
	if resp.Status != http.StatusUnprocessableEntity || problemOf(t, resp).Code != "customer_unknown" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets`); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
	entries := auditOf(t, audits, actionTicketCreate, 1)
	if len(entries) != 1 || entries[0].Entry.Result != "invalid" || entries[0].Entry.Details["code"] != "customer_unknown" {
		t.Fatalf("audit = %+v", entries)
	}
	time.Sleep(settle)
	if n := countType(events, "helpdesk.ticket.created"); n != 0 {
		t.Fatalf("events = %d, want 0", n)
	}
	if n := countAction(t, audits, actionTicketCreate); n != 1 {
		t.Fatalf("audit entries = %d, want 1", n)
	}
}

// I3: an update of the status and the priority.
func TestTickets_I3_Update(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, token, c.ID, secretSubject, map[string]any{"description": secretDescription})

	updated := mustPatchTicket(t, srv, token, tk.ID, map[string]any{"status": "pending", "priority": "high"})
	if updated.Status != "pending" || updated.Priority != "high" || !updated.UpdatedAt.After(tk.UpdatedAt) ||
		updated.Subject != secretSubject || updated.Number != tk.Number {
		t.Fatalf("updated = %+v", updated)
	}
	changed := eventsOfType(t, events, "helpdesk.ticket.status_changed", 1)
	assertJSON(t, changed[0].Data, `{"ticketId":"`+tk.ID+`","number":`+itoa(tk.Number)+`,"from":"open","to":"pending"}`)
	upd := eventsOfType(t, events, "helpdesk.ticket.updated", 1)
	assertJSON(t, upd[0].Data, `{"ticketId":"`+tk.ID+`","number":`+itoa(tk.Number)+`,"changedFields":["priority"]}`)
	if changed[0].Subject != "tickets/"+tk.ID || upd[0].Subject != "tickets/"+tk.ID {
		t.Fatalf("subjects = %q and %q", changed[0].Subject, upd[0].Subject)
	}
	entries := auditOf(t, audits, actionTicketUpdate, 1)
	e := entries[0].Entry
	if e.Result != "success" || e.Target == nil || e.Target.ID != tk.ID || e.Details["from"] != "open" || e.Details["to"] != "pending" {
		t.Fatalf("audit entry = %+v", e)
	}
	fields, _ := e.Details["changedFields"].([]any)
	if len(fields) != 2 || fields[0] != "priority" || fields[1] != "status" {
		t.Fatalf("details = %v", e.Details)
	}
	time.Sleep(settle)
	if n := countAction(t, audits, actionTicketUpdate); n != 1 {
		t.Fatalf("update audit entries = %d, want 1", n)
	}
	for _, text := range joinedText(append(changed, upd...), entries) {
		if strings.Contains(text, secretSubject) || strings.Contains(text, secretDescription) {
			t.Fatalf("an event or an audit entry has the text of the customer: %s", text)
		}
	}
	// A new subject and description are changes.
	mustPatchTicket(t, srv, token, tk.ID, map[string]any{"subject": "New subject", "description": "New description"})
	upd = eventsOfType(t, events, "helpdesk.ticket.updated", 2)
	assertJSON(t, upd[1].Data, `{"ticketId":"`+tk.ID+`","number":`+itoa(tk.Number)+`,"changedFields":["subject","description"]}`)
	if n := countType(events, "helpdesk.ticket.status_changed"); n != 1 {
		t.Fatalf("status_changed events = %d, want 1", n)
	}
}

// I4: an update with the same values writes no event and no audit entry.
func TestTickets_I4_NoChange(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, token, c.ID, "Same", map[string]any{"description": "Same text"})
	eventsOfType(t, events, "helpdesk.ticket.created", 1)
	auditOf(t, audits, actionTicketCreate, 1)

	got := mustPatchTicket(t, srv, token, tk.ID, map[string]any{
		"subject": "Same", "description": "Same text", "status": "open", "priority": "normal",
	})
	if !got.UpdatedAt.Equal(tk.UpdatedAt) {
		t.Fatalf("an update with no change must not change updatedAt: %v and %v", got.UpdatedAt, tk.UpdatedAt)
	}
	time.Sleep(settle)
	if n := countType(events, "helpdesk.ticket.status_changed") + countType(events, "helpdesk.ticket.updated"); n != 0 {
		t.Fatalf("events = %d, want 0", n)
	}
	if n := countAction(t, audits, actionTicketUpdate); n != 0 {
		t.Fatalf("update audit entries = %d, want 0", n)
	}
}

// I5: the list with the filters and with pages.
func TestTickets_I5_List(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	a := mustCreate(t, srv, token, "A", "a@example.com")
	b := mustCreate(t, srv, token, "B", "b@example.com")
	t1 := mustTicket(t, srv, token, a.ID, "t1", nil)
	t2 := mustTicket(t, srv, token, a.ID, "t2", nil)
	t3 := mustTicket(t, srv, token, b.ID, "t3", map[string]any{"priority": "high"})
	t4 := mustTicket(t, srv, token, b.ID, "t4", nil)
	t5 := mustTicket(t, srv, token, a.ID, "t5", nil)
	mustPatchTicket(t, srv, token, t2.ID, map[string]any{"status": "pending"})
	mustPatchTicket(t, srv, token, t4.ID, map[string]any{"status": "pending"})

	check := func(label, query string, want ...ticket) {
		t.Helper()
		page := listTickets(t, srv, token, query)
		got, wantIDs := ids(page.Items), ids(want)
		if strings.Join(got, ",") != strings.Join(wantIDs, ",") || page.NextPageToken != "" {
			t.Errorf("%s: got %v, want %v (token %q)", label, got, wantIDs, page.NextPageToken)
		}
	}
	check("all", "", t5, t4, t3, t2, t1)
	check("status", "?status=pending", t4, t2)
	check("priority", "?priority=high", t3)
	check("customer", "?customerId="+a.ID, t5, t2, t1)
	check("status and customer", "?status=open&customerId="+a.ID, t5, t1)
	check("no match", "?status=closed")

	// Pages of 2.
	page1 := listTickets(t, srv, token, "?pageSize=2")
	if strings.Join(ids(page1.Items), ",") != strings.Join(ids([]ticket{t5, t4}), ",") || page1.NextPageToken == "" {
		t.Fatalf("page 1 = %+v", page1)
	}
	page2 := listTickets(t, srv, token, "?pageSize=2&pageToken="+page1.NextPageToken)
	page3 := listTickets(t, srv, token, "?pageSize=2&pageToken="+page2.NextPageToken)
	if strings.Join(ids(page2.Items), ",") != strings.Join(ids([]ticket{t3, t2}), ",") || page2.NextPageToken == "" ||
		strings.Join(ids(page3.Items), ",") != t1.ID || page3.NextPageToken != "" {
		t.Fatalf("page 2 = %+v, page 3 = %+v", page2, page3)
	}
	// A filter with pages.
	f1 := listTickets(t, srv, token, "?customerId="+a.ID+"&pageSize=2")
	f2 := listTickets(t, srv, token, "?customerId="+a.ID+"&pageSize=2&pageToken="+f1.NextPageToken)
	if strings.Join(ids(f1.Items), ",") != strings.Join(ids([]ticket{t5, t2}), ",") ||
		strings.Join(ids(f2.Items), ",") != t1.ID || f2.NextPageToken != "" {
		t.Fatalf("filter pages = %+v and %+v", f1, f2)
	}
	// A token with other filters gives 400.
	for name, query := range map[string]string{
		"other filter": "?status=open&pageSize=2&pageToken=" + f1.NextPageToken,
		"no filter":    "?pageSize=2&pageToken=" + f1.NextPageToken,
		"other value":  "?customerId=" + b.ID + "&pageSize=2&pageToken=" + f1.NextPageToken,
	} {
		resp := srv.Do(t, http.MethodGet, "/v1/tickets"+query, token, nil)
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_page_token" {
			t.Errorf("%s: status = %d, body = %s", name, resp.Status, resp.Body)
		}
	}
}

// I6: 20 parallel creates from 2 instances on one database.
func TestTickets_I6_ParallelCreates(t *testing.T) {
	events, audits := readers(t)
	first := started(t)
	second := env.Start(t, testserver.WithDB(first.DB))
	second.WaitReady(t)
	token := agentToken(t)
	c := mustCreate(t, first, token, "Ada", "ada@example.com")

	const n = 20
	var wg sync.WaitGroup
	results := make([]testserver.Response, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			srv := first
			if i%2 == 1 {
				srv = second
			}
			results[i] = postTicket(t, srv, token, map[string]any{"customerId": c.ID, "subject": "Parallel"})
		}()
	}
	wg.Wait()
	numbers := map[int64]bool{}
	for i, resp := range results {
		if resp.Status != http.StatusCreated {
			t.Fatalf("create %d: status = %d, body = %s", i, resp.Status, resp.Body)
		}
		var tk ticket
		resp.JSON(t, &tk)
		numbers[tk.Number] = true
	}
	if len(numbers) != n {
		t.Fatalf("numbers = %d, want %d different numbers", len(numbers), n)
	}
	if got := count(t, first, `SELECT count(DISTINCT number) FROM tickets`); got != n {
		t.Fatalf("rows with a different number = %d, want %d", got, n)
	}
	eventsOfType(t, events, "helpdesk.ticket.created", n)
	auditOf(t, audits, actionTicketCreate, n)
	time.Sleep(settle)
	if got := countType(events, "helpdesk.ticket.created"); got != n {
		t.Fatalf("events = %d, want %d", got, n)
	}
	if got := countAction(t, audits, actionTicketCreate); got != n {
		t.Fatalf("audit entries = %d, want %d", got, n)
	}
}

// I7: viewer-svc cannot create a ticket and can read a ticket.
func TestTickets_I7_Viewer(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	agent := agentToken(t)
	viewer := viewerToken(t)
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, agent, c.ID, "S", nil)

	resp := postTicket(t, srv, viewer, map[string]any{"customerId": c.ID, "subject": "S"})
	if resp.Status != http.StatusForbidden {
		t.Fatalf("create: status = %d, body = %s", resp.Status, resp.Body)
	}
	if resp = srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, viewer, nil); resp.Status != http.StatusOK {
		t.Fatalf("get: status = %d, body = %s", resp.Status, resp.Body)
	}
	if resp = patchTicket(t, srv, viewer, tk.ID, map[string]any{"status": "closed"}); resp.Status != http.StatusForbidden {
		t.Fatalf("update: status = %d", resp.Status)
	}
	denied := auditOf(t, audits, actionTicketCreate, 2)
	if denied[1].Entry.Result != "denied" || denied[1].Entry.Target != nil {
		t.Fatalf("create audit = %+v", denied)
	}
	upd := auditOf(t, audits, actionTicketUpdate, 1)
	if upd[0].Entry.Result != "denied" || upd[0].Entry.Target == nil || upd[0].Entry.Target.ID != tk.ID {
		t.Fatalf("update audit = %+v", upd)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

// I8: the migration 0002 down and up on a database with customers.
func TestTickets_I8_Migration(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	mustTicket(t, srv, token, c.ID, "S", nil)
	pool := srv.Pool(t)
	exists := func(table string) bool {
		var ok bool
		if err := pool.QueryRow(context.Background(), `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	run := func(name string) {
		sql, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if !exists("tickets") {
		t.Fatal("the table tickets does not exist after the migration up")
	}
	// The migration 0003 has a foreign key to the tickets, so it goes first.
	run("0003_ticket_messages.down.sql")
	run("0002_tickets.down.sql")
	if exists("tickets") || !exists("customers") {
		t.Fatal("the down migration must drop tickets and keep customers")
	}
	if n := count(t, srv, `SELECT count(*) FROM customers`); n != 1 {
		t.Fatalf("customers = %d, want 1", n)
	}
	run("0002_tickets.up.sql")
	run("0003_ticket_messages.up.sql")
	if !exists("tickets") || !exists("ticket_messages") {
		t.Fatal("the tables tickets and ticket_messages do not exist after the migration up again")
	}
}

// I9: the logs have no subject, no description, and no token.
func TestTickets_I9_Logs(t *testing.T) {
	logger, capture := testserver.NewLogCapture()
	srv := started(t, testserver.WithLogger(logger))
	agent := agentToken(t)
	viewer := viewerToken(t)
	const subject, description = "Log-SUBJECT-Zulu", "Log-DESC-Zulu"
	c := mustCreate(t, srv, agent, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, agent, c.ID, subject, map[string]any{"description": description})
	mustPatchTicket(t, srv, agent, tk.ID, map[string]any{"status": "closed", "subject": subject + "-2", "description": description + "-2"})
	srv.Do(t, http.MethodGet, "/v1/tickets", agent, nil)
	srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, agent, nil)
	postTicket(t, srv, viewer, map[string]any{"customerId": c.ID, "subject": subject + "-3", "description": description + "-3"})
	postTicket(t, srv, agent, map[string]any{"customerId": "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", "subject": subject + "-4"})
	postTicket(t, srv, agent, map[string]any{"customerId": c.ID, "subject": strings.Repeat("Z", 201) + subject})
	patchTicket(t, srv, agent, "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", map[string]any{"subject": subject + "-5"})
	srv.Do(t, http.MethodGet, "/v1/tickets?status=done-BAD-Zulu", agent, nil)

	text := capture.Text()
	if !strings.Contains(text, "executor") {
		t.Fatalf("the log capture has no record of the requests: %.500s", text)
	}
	for _, s := range []string{"Log-SUBJECT-Zulu", "Log-DESC-Zulu", "BAD-Zulu", agent, viewer} {
		if strings.Contains(text, s) {
			t.Errorf("the log has the secret %.12q", s)
		}
	}
}

// I10: a get of an existing ticket and of an unknown ID. An update of an unknown
// ID.
func TestTickets_I10_NotFound(t *testing.T) {
	_, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	const unknown = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, token, c.ID, "S", nil)

	resp := srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, token, nil)
	var got ticket
	resp.JSON(t, &got)
	if resp.Status != http.StatusOK || got.ID != tk.ID || got.Number != tk.Number {
		t.Fatalf("get: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = srv.Do(t, http.MethodGet, "/v1/tickets/"+unknown, token, nil)
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "ticket_not_found" {
		t.Fatalf("get unknown: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = patchTicket(t, srv, token, unknown, map[string]any{"status": "closed"})
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "ticket_not_found" {
		t.Fatalf("update unknown: status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := auditOf(t, audits, actionTicketUpdate, 1)
	e := entries[0].Entry
	if e.Result != "invalid" || e.Target == nil || e.Target.Type != "ticket" || e.Target.ID != unknown || e.Details["code"] != "ticket_not_found" {
		t.Fatalf("audit entry = %+v", e)
	}
	// The reads wrote no entry.
	time.Sleep(settle)
	if n := countAction(t, audits, actionTicketUpdate); n != 1 {
		t.Fatalf("update audit entries = %d, want 1", n)
	}
}

// I11: requests that are not valid change no row, write no event, and write one
// invalid entry each.
func TestTickets_I11_Invalid(t *testing.T) {
	events, audits := readers(t)
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	tk := mustTicket(t, srv, token, c.ID, "S", nil)
	eventsOfType(t, events, "helpdesk.ticket.created", 1)

	resp := postTicket(t, srv, token, map[string]any{"customerId": c.ID, "subject": strings.Repeat("a", 201)})
	p := problemOf(t, resp)
	if resp.Status != http.StatusUnprocessableEntity || p.Code != "validation_failed" || len(p.Errors) != 1 || p.Errors[0].Field != "/subject" {
		t.Fatalf("long subject: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = patchTicket(t, srv, token, tk.ID, map[string]any{"status": "done"})
	p = problemOf(t, resp)
	if resp.Status != http.StatusUnprocessableEntity || p.Code != "validation_failed" || len(p.Errors) != 1 || p.Errors[0].Field != "/status" {
		t.Fatalf("bad status: status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = patchTicket(t, srv, token, tk.ID, map[string]any{})
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "empty_update" {
		t.Fatalf("empty update: status = %d, body = %s", resp.Status, resp.Body)
	}
	creates := auditOf(t, audits, actionTicketCreate, 2)
	updates := auditOf(t, audits, actionTicketUpdate, 2)
	if creates[1].Entry.Result != "invalid" || updates[0].Entry.Result != "invalid" || updates[1].Entry.Result != "invalid" ||
		updates[1].Entry.Details["code"] != "empty_update" {
		t.Fatalf("audit = %+v and %+v", creates, updates)
	}
	time.Sleep(settle)
	if n := countAction(t, audits, actionTicketUpdate); n != 2 {
		t.Fatalf("update audit entries = %d, want 2", n)
	}
	if n := countType(events, "helpdesk.ticket.status_changed") + countType(events, "helpdesk.ticket.updated"); n != 0 {
		t.Fatalf("events = %d, want 0", n)
	}
	got := mustGetTicket(t, srv, token, tk.ID)
	if got.Status != "open" || got.Subject != "S" || !got.UpdatedAt.Equal(tk.UpdatedAt) {
		t.Fatalf("the row changed: %+v", got)
	}
	if n := count(t, srv, `SELECT count(*) FROM tickets`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

func mustGetTicket(t *testing.T, srv *testserver.Server, token, id string) ticket {
	t.Helper()
	resp := srv.Do(t, http.MethodGet, "/v1/tickets/"+id, token, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("get ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

// I12: the filters, the tokens, and the page sizes that are not valid.
func TestTickets_I12_ListParameters(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	mustTicket(t, srv, token, c.ID, "one", nil)
	mustTicket(t, srv, token, c.ID, "two", nil)
	page := listTickets(t, srv, token, "?pageSize=1")
	if page.NextPageToken == "" {
		t.Fatalf("page = %+v", page)
	}

	for _, query := range []string{"?status=done", "?priority=critical", "?customerId=abc"} {
		resp := srv.Do(t, http.MethodGet, "/v1/tickets"+query, token, nil)
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_parameter" {
			t.Errorf("%s: status = %d, body = %s", query, resp.Status, resp.Body)
		}
	}
	changed := []byte(page.NextPageToken)
	if changed[10] == 'a' {
		changed[10] = 'b'
	} else {
		changed[10] = 'a'
	}
	customersToken := queries.EncodePageToken(queries.OpCustomersList, customers.Cursor{CreatedAt: time.Now().UTC(), ID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"})
	for name, tok := range map[string]string{"a changed token": string(changed), "a token of Customers_list": customersToken} {
		resp := srv.Do(t, http.MethodGet, "/v1/tickets?pageToken="+url.QueryEscape(tok), token, nil)
		if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_page_token" {
			t.Errorf("%s: status = %d, body = %s", name, resp.Status, resp.Body)
		}
	}
	// A token of Tickets_list does not work for Customers_list.
	resp := srv.Do(t, http.MethodGet, "/v1/customers?pageToken="+url.QueryEscape(page.NextPageToken), token, nil)
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_page_token" {
		t.Errorf("a ticket token in the customer list: status = %d, body = %s", resp.Status, resp.Body)
	}
	for size, want := range map[string]int{"1": 200, "200": 200, "201": 400, "0": 400} {
		resp := srv.Do(t, http.MethodGet, "/v1/tickets?pageSize="+size, token, nil)
		if resp.Status != want {
			t.Errorf("pageSize %s: status = %d, want %d (%s)", size, resp.Status, want, resp.Body)
		}
		if want == 400 && problemOf(t, resp).Code != "invalid_parameter" {
			t.Errorf("pageSize %s: code = %s", size, problemOf(t, resp).Code)
		}
	}
}

// I13: the no-store headers on a 200, a 201, a 404, and a 422 response.
func TestTickets_I13_NoStore(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")
	resp := postTicket(t, srv, token, map[string]any{"customerId": c.ID, "subject": "S"})
	assertNoStore(t, "201", resp)
	var tk ticket
	resp.JSON(t, &tk)
	for label, r := range map[string]testserver.Response{
		"200 get":    srv.Do(t, http.MethodGet, "/v1/tickets/"+tk.ID, token, nil),
		"200 list":   srv.Do(t, http.MethodGet, "/v1/tickets", token, nil),
		"200 update": patchTicket(t, srv, token, tk.ID, map[string]any{"priority": "low"}),
		"404":        srv.Do(t, http.MethodGet, "/v1/tickets/0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", token, nil),
		"404 update": patchTicket(t, srv, token, "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", map[string]any{"priority": "low"}),
		"422":        postTicket(t, srv, token, map[string]any{"customerId": c.ID, "subject": ""}),
		"422 unknown": postTicket(t, srv, token, map[string]any{
			"customerId": "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f", "subject": "S",
		}),
		"400": patchTicket(t, srv, token, tk.ID, map[string]any{}),
		"403": postTicket(t, srv, viewerToken(t), map[string]any{"customerId": c.ID, "subject": "S"}),
	} {
		assertNoStore(t, label, r)
	}
}

// I14: 10 parallel updates of one ticket from open to resolved from 2 instances.
func TestTickets_I14_ParallelUpdates(t *testing.T) {
	events, audits := readers(t)
	first := started(t)
	second := env.Start(t, testserver.WithDB(first.DB))
	second.WaitReady(t)
	token := agentToken(t)
	c := mustCreate(t, first, token, "Ada", "ada@example.com")
	tk := mustTicket(t, first, token, c.ID, "S", nil)

	const n = 10
	var wg sync.WaitGroup
	results := make([]testserver.Response, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			srv := first
			if i%2 == 1 {
				srv = second
			}
			results[i] = patchTicket(t, srv, token, tk.ID, map[string]any{"status": "resolved"})
		}()
	}
	wg.Wait()
	for i, resp := range results {
		if resp.Status != http.StatusOK {
			t.Fatalf("update %d: status = %d, body = %s", i, resp.Status, resp.Body)
		}
	}
	eventsOfType(t, events, "helpdesk.ticket.status_changed", 1)
	auditOf(t, audits, actionTicketUpdate, 1)
	time.Sleep(settle)
	if got := countType(events, "helpdesk.ticket.status_changed"); got != 1 {
		t.Fatalf("status_changed events = %d, want 1", got)
	}
	if got := countAction(t, audits, actionTicketUpdate); got != 1 {
		t.Fatalf("update audit entries = %d, want 1", got)
	}
}

// I15: the metrics of the tickets.
func TestTickets_I15_Metrics(t *testing.T) {
	srv := started(t)
	token := agentToken(t)
	c := mustCreate(t, srv, token, "Ada", "ada@example.com")

	created := func() int64 {
		return counterValue(t, "constellation.helpdesk.tickets.created", attribute.String("priority", "high"), attribute.String("channel", "api"))
	}
	changed := func() int64 {
		return counterValue(t, "constellation.helpdesk.tickets.status_changed",
			attribute.String("from", "open"), attribute.String("to", "pending"))
	}
	anyChanged := func() int64 {
		return counterValue(t, "constellation.helpdesk.tickets.status_changed",
			attribute.String("from", "pending"), attribute.String("to", "pending")) + changed()
	}
	createdBefore, changedBefore := created(), changed()

	tk := mustTicket(t, srv, token, c.ID, "S", map[string]any{"priority": "high"})
	if got := created() - createdBefore; got != 1 {
		t.Fatalf("tickets.created with priority high changed by %d, want 1", got)
	}
	mustPatchTicket(t, srv, token, tk.ID, map[string]any{"status": "pending"})
	if got := changed() - changedBefore; got != 1 {
		t.Fatalf("tickets.status_changed open to pending changed by %d, want 1", got)
	}
	total := anyChanged()
	mustPatchTicket(t, srv, token, tk.ID, map[string]any{"status": "pending"})
	if got := anyChanged() - total; got != 0 {
		t.Fatalf("an update with no real change added %d status_changed values", got)
	}
	// A refused create adds no value.
	postTicket(t, srv, token, map[string]any{"customerId": c.ID, "subject": ""})
	if got := created() - createdBefore; got != 1 {
		t.Fatalf("tickets.created changed by %d after a refused create, want 1", got)
	}
}

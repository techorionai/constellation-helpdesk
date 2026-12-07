//go:build integration

package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// The integration tests of the SLA timers (plan 012, issue 23). The test ID of the
// plan is in the name of each test.

// I1: the migration 0005 on a database of v0.8.0 with tickets and replies. The 4
// policy rows exist, the old tickets have no timer, and the SQL of v0.8.0 still
// reads and writes tickets and replies.
func TestSLA_I1_Migration(t *testing.T) {
	f := newSLAFixture(t, slowPoll)
	pool := f.srv.Pool(t)
	run := func(name string) {
		t.Helper()
		sql, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	rf := fixtureOn(t, f.srv)
	mustReply(t, f.srv, rf.token, rf.ticket.ID, "Hello", "")
	run("0005_sla.down.sql")
	if n := count(t, f.srv, `SELECT count(*) FROM tickets`); n != 1 {
		t.Fatalf("tickets = %d, want 1", n)
	}
	run("0005_sla.up.sql")
	if n := count(t, f.srv, `SELECT count(*) FROM sla_policies`); n != 4 {
		t.Fatalf("policies = %d, want 4", n)
	}
	// The ticket of the previous release has no timer.
	old := f.get(t, rf.ticket.ID)
	if old.SLA != nil {
		t.Fatalf("an old ticket has sla = %+v", old.SLA)
	}
	if n := count(t, f.srv, `SELECT count(*) FROM tickets WHERE sla_tracked OR first_response_due_at IS NOT NULL OR resolution_due_at IS NOT NULL`); n != 0 {
		t.Fatalf("old tickets with a timer = %d, want 0", n)
	}
	// The statements of v0.8.0 do not name the new columns.
	ctx := context.Background()
	id := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO tickets (id, subject, description, status, priority, channel, customer_id, created_at, updated_at)
		VALUES ($1, 'S', NULL, 'open', 'normal', 'api', $2, now(), now())`, id, rf.customer.ID); err != nil {
		t.Fatalf("insert as v0.8.0: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tickets SET status = 'pending', priority = 'high', updated_at = now() WHERE id = $1`, id); err != nil {
		t.Fatalf("update as v0.8.0: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO ticket_messages (id, ticket_id, kind, author_id, body, delivery_status, email_request, created_at, updated_at)
		VALUES ($1, $2, 'agent_reply', 'agent', 'Text', 'sent', '{}', now(), now())`, uuid.NewString(), id); err != nil {
		t.Fatalf("insert reply as v0.8.0: %v", err)
	}
	if got := f.get(t, id); got.Status != "pending" || got.SLA != nil {
		t.Fatalf("ticket of v0.8.0 = %+v", got)
	}
}

// I2: SlaPolicies_list with a viewer token.
func TestSLA_I2_List(t *testing.T) {
	f := newSLAFixture(t)
	resp := f.srv.Do(t, http.MethodGet, "/v1/sla-policies", viewerToken(t), nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "list", resp)
	assertSchema(t, "SlaPolicyList", resp.Body)
	var list slaPolicyList
	resp.JSON(t, &list)
	order := []string{"urgent", "high", "normal", "low"}
	if len(list.Items) != 4 {
		t.Fatalf("items = %+v", list.Items)
	}
	for i, p := range list.Items {
		if p.Priority != order[i] || p.FirstResponseMinutes == nil || p.ResolutionMinutes == nil {
			t.Errorf("item %d = %+v, want the priority %s with 2 targets", i, p, order[i])
		}
	}
	if *list.Items[0].FirstResponseMinutes != 60 || *list.Items[3].ResolutionMinutes != 10080 {
		t.Errorf("default targets = %+v", list.Items)
	}
}

// I3: SlaPolicies_update of high with an admin token.
func TestSLA_I3_Update(t *testing.T) {
	f := newSLAFixture(t)
	resp := f.putPolicy(t, f.admin, "high", map[string]any{"firstResponseMinutes": 120, "resolutionMinutes": 1440})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertSchema(t, "SlaPolicy", resp.Body)
	var p slaPolicy
	resp.JSON(t, &p)
	if p.Priority != "high" || *p.FirstResponseMinutes != 120 || *p.ResolutionMinutes != 1440 {
		t.Fatalf("policy = %+v", p)
	}
	evs := waitEventsOf(t, f.events, eventSlaPolicyUpdated, "sla-policies/high", 1)
	if evs[0].Actor != "sla-admin-svc" {
		t.Errorf("actor = %q", evs[0].Actor)
	}
	var data struct {
		Priority      string   `json:"priority"`
		ChangedFields []string `json:"changedFields"`
	}
	if err := json.Unmarshal(evs[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data.Priority != "high" || len(data.ChangedFields) != 1 || data.ChangedFields[0] != "first_response_minutes" {
		t.Fatalf("event data = %s", evs[0].Data)
	}
	entries := waitAudits(t, f.audits, actionSlaPolicy, "high", 1)
	e := entries[0].Entry
	if e.Result != "success" || e.Target.Type != "sla_policy" || e.Details["priority"] != "high" {
		t.Fatalf("audit entry = %+v", e)
	}
	from, _ := e.Details["from"].(map[string]any)
	to, _ := e.Details["to"].(map[string]any)
	if from["first_response_minutes"] != float64(240) || to["first_response_minutes"] != float64(120) {
		t.Fatalf("from = %v, to = %v", from, to)
	}
	// A target that is not in the body has no timer after the change.
	resp = f.putPolicy(t, f.admin, "low", map[string]any{"firstResponseMinutes": 30})
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	var low slaPolicy
	resp.JSON(t, &low)
	if low.ResolutionMinutes != nil || low.FirstResponseMinutes == nil {
		t.Fatalf("policy = %+v", low)
	}
}

// I4: a refused update. A token with no write scope gives 403 and a denied entry.
// A priority that is not valid gives 404. A target of 0 gives 422.
func TestSLA_I4_Refused(t *testing.T) {
	f := newSLAFixture(t)
	body := map[string]any{"firstResponseMinutes": 30}
	resp := f.putPolicy(t, scopedToken(t, ticketRead, ticketWrite), "high", body)
	if resp.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	entries := waitAudits(t, f.audits, actionSlaPolicy, "high", 1)
	if entries[0].Entry.Result != "denied" || entries[0].Entry.Target.Type != "sla_policy" {
		t.Fatalf("entry = %+v", entries[0].Entry)
	}
	resp = f.putPolicy(t, f.admin, "x", body)
	if resp.Status != http.StatusNotFound || problemOf(t, resp).Code != "sla_policy_not_found" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = f.putPolicy(t, f.admin, "high", map[string]any{"resolutionMinutes": 0})
	p := problemOf(t, resp)
	if resp.Status != http.StatusUnprocessableEntity || p.Code != "validation_failed" || len(p.Errors) != 1 || p.Errors[0].Field != "/resolutionMinutes" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	waitAudits(t, f.audits, actionSlaPolicy, "high", 2)
	var invalid int
	for _, e := range testserver.Audit(t, f.audits.Events()) {
		if e.Entry.Action != actionSlaPolicy {
			continue
		}
		if e.Entry.Result == "invalid" && e.Entry.Target != nil && e.Entry.Target.ID == "high" {
			invalid++
		}
		if e.Entry.Target != nil && e.Entry.Target.ID == "x" {
			t.Errorf("a priority that is not valid is in the audit trail: %+v", e.Entry)
		}
	}
	if invalid != 1 {
		t.Errorf("invalid entries for high = %d, want 1", invalid)
	}
	if n := countType(f.events, eventSlaPolicyUpdated); n != 0 {
		t.Errorf("policy events = %d, want 0", n)
	}
}

// I5: the same PUT 2 times. The second gives 200 and writes nothing.
func TestSLA_I5_NoChange(t *testing.T) {
	f := newSLAFixture(t)
	body := map[string]any{"firstResponseMinutes": 90, "resolutionMinutes": 600}
	for i := range 2 {
		if resp := f.putPolicy(t, f.admin, "normal", body); resp.Status != http.StatusOK {
			t.Fatalf("PUT %d: status = %d, body = %s", i+1, resp.Status, resp.Body)
		}
	}
	waitEventsOf(t, f.events, eventSlaPolicyUpdated, "sla-policies/normal", 1)
	time.Sleep(settle)
	if n := len(waitEventsOf(t, f.events, eventSlaPolicyUpdated, "sla-policies/normal", 1)); n != 1 {
		t.Fatalf("policy events = %d, want 1", n)
	}
	if n := len(waitAudits(t, f.audits, actionSlaPolicy, "normal", 1)); n != 1 {
		t.Fatalf("audit entries = %d, want 1", n)
	}
}

// I6: an urgent ticket from REST and a ticket from an inbound email have the due
// times of the policy of their priority.
func TestSLA_I6_DueTimes(t *testing.T) {
	f := newInboundFixture(t)
	c := mustCreate(t, f.srv, f.token, "Ada", sender())
	tk := mustTicket(t, f.srv, f.token, c.ID, "Urgent", map[string]any{"priority": "urgent"})
	got := f.getTicket(t, tk.ID)
	if got.SLA == nil {
		t.Fatal("the REST ticket has no sla")
	}
	wantDue(t, "REST first response", got.SLA.FirstResponse, got.CreatedAt, 60)
	wantDue(t, "REST resolution", got.SLA.Resolution, got.CreatedAt, 480)

	id := f.deliver(t, withHeader(f.mail(sender(), "Help", "Text")))
	f.wantOutcome(t, id, "ticket_created")
	mailed := f.ticketOf(t, id)
	if mailed.SLA == nil || mailed.Channel != "email" {
		t.Fatalf("the email ticket = %+v", mailed)
	}
	wantDue(t, "email first response", mailed.SLA.FirstResponse, mailed.CreatedAt, 480)
	wantDue(t, "email resolution", mailed.SLA.Resolution, mailed.CreatedAt, 4320)
}

// I7: a reply to a new ticket completes the first response. The histogram and the
// counter have the author type. A token of a client has the type service, and a
// personal API token has the type user.
func TestSLA_I7_FirstResponse(t *testing.T) {
	srv := started(t)
	rf := fixtureOn(t, srv)
	service := attribute.String("author_type", "service")
	user := attribute.String("author_type", "user")
	attrs := func(a attribute.KeyValue) []attribute.KeyValue {
		return []attribute.KeyValue{attribute.String("priority", "normal"), attribute.String("channel", "api"), a}
	}
	beforeService := histogramCount(t, metricFirstResponse, attrs(service)...)
	beforeUser := histogramCount(t, metricFirstResponse, attrs(user)...)
	createdService := counterValue(t, metricRepliesCreated, attribute.String("channel", "api"), service)
	createdUser := counterValue(t, metricRepliesCreated, attribute.String("channel", "api"), user)

	m := mustReply(t, srv, rf.token, rf.ticket.ID, "First", "")
	if m.AuthorType == nil || *m.AuthorType != "service" || m.ActID != nil {
		t.Fatalf("message = %+v", m)
	}
	tk := mustGetTicket(t, srv, rf.token, rf.ticket.ID)
	if tk.SLA == nil || tk.SLA.FirstResponse == nil || tk.SLA.FirstResponse.CompletedAt == nil || tk.SLA.FirstResponse.Breached {
		t.Fatalf("ticket sla = %+v", tk.SLA)
	}
	if got := histogramCount(t, metricFirstResponse, attrs(service)...) - beforeService; got != 1 {
		t.Errorf("first_response_time values = %d, want 1", got)
	}
	if got := counterValue(t, metricRepliesCreated, attribute.String("channel", "api"), service) - createdService; got != 1 {
		t.Errorf("replies.created = %d, want 1", got)
	}
	// A second reply adds no first response value.
	mustReply(t, srv, rf.token, rf.ticket.ID, "Second", "")
	if got := histogramCount(t, metricFirstResponse, attrs(service)...) - beforeService; got != 1 {
		t.Errorf("first_response_time values after a second reply = %d, want 1", got)
	}

	// A personal API token is a user.
	rf2 := fixtureOn(t, srv)
	apiToken, _ := env.APIToken(t, "helpdesk:support_agent")
	m2 := mustReply(t, srv, apiToken, rf2.ticket.ID, "First", "")
	if m2.AuthorType == nil || *m2.AuthorType != "user" {
		t.Fatalf("message = %+v", m2)
	}
	if got := histogramCount(t, metricFirstResponse, attrs(user)...) - beforeUser; got != 1 {
		t.Errorf("first_response_time values for a user = %d, want 1", got)
	}
	if got := counterValue(t, metricRepliesCreated, attribute.String("channel", "api"), user) - createdUser; got != 1 {
		t.Errorf("replies.created for a user = %d, want 1", got)
	}
	list := listMessages(t, srv, rf2.token, rf2.ticket.ID, "")
	var page messagePage
	list.JSON(t, &page)
	if len(page.Items) != 1 || page.Items[0].AuthorType == nil || *page.Items[0].AuthorType != "user" {
		t.Fatalf("messages = %+v", page.Items)
	}
}

// I8: a change to pending, a wait, and an inbound email of the customer. The ticket
// opens again and the resolution due time moves by the wait.
func TestSLA_I8_PauseEndsByEmail(t *testing.T) {
	clock := newTestClock()
	f := newInboundFixture(t, testserver.WithClock(clock.Now), slowPoll)
	rf, header := f.replyFixtureOf(t)
	before := f.getTicket(t, rf.ticket.ID)
	mustPatchTicket(t, f.srv, f.token, rf.ticket.ID, map[string]any{"status": "pending"})
	paused := f.getTicket(t, rf.ticket.ID)
	if paused.SLA == nil || paused.SLA.Resolution == nil || !paused.SLA.Resolution.Paused || paused.SLA.Resolution.PausedAt == nil {
		t.Fatalf("paused ticket sla = %+v", paused.SLA)
	}
	if !paused.SLA.Resolution.DueAt.Equal(before.SLA.Resolution.DueAt) {
		t.Fatal("the due time changed while the resolution paused")
	}
	clock.Advance(2 * time.Second)
	m := withHeader(f.mail(rf.email, "Other", "More"))
	m.InReplyTo = &header
	f.wantOutcome(t, f.deliver(t, m), "message_added")
	after := f.getTicket(t, rf.ticket.ID)
	if after.Status != "open" || after.SLA.Resolution.Paused || after.SLA.Resolution.PausedAt != nil {
		t.Fatalf("ticket = %+v, sla = %+v", after, after.SLA.Resolution)
	}
	if moved := after.SLA.Resolution.DueAt.Sub(before.SLA.Resolution.DueAt); moved < 2*time.Second {
		t.Fatalf("the due time moved by %s, want 2 seconds or more", moved)
	}
}

// I9: the filter slaBreached, and the page token with the filter.
func TestSLA_I9_Filter(t *testing.T) {
	f := newSLAFixture(t, fastPoll)
	late := f.ticket(t, "urgent")
	f.clock.Advance(2 * time.Hour)
	waitBreaches(t, f.events, late.ID, 1)
	f.ticket(t, "urgent")
	f.ticket(t, "urgent")

	yes := listTickets(t, f.srv, f.agent, "?slaBreached=true")
	if got := ids(yes.Items); len(got) != 1 || got[0] != late.ID {
		t.Fatalf("breached = %v, want [%s]", got, late.ID)
	}
	no := listTickets(t, f.srv, f.agent, "?slaBreached=false")
	if len(no.Items) != 2 {
		t.Fatalf("not breached = %v, want 2 tickets", ids(no.Items))
	}
	page := listTickets(t, f.srv, f.agent, "?slaBreached=false&pageSize=1")
	if page.NextPageToken == "" {
		t.Fatal("no next page token")
	}
	resp := f.srv.Do(t, http.MethodGet, "/v1/tickets?slaBreached=true&pageSize=1&pageToken="+page.NextPageToken, f.agent, nil)
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_page_token" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	resp = f.srv.Do(t, http.MethodGet, "/v1/tickets?slaBreached=maybe", f.agent, nil)
	if resp.Status != http.StatusBadRequest || problemOf(t, resp).Code != "invalid_parameter" {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
}

// I10: a first response target of 1 minute and a clock 2 minutes later. The worker
// marks the breach, writes one event, and counts it.
func TestSLA_I10_WorkerBreach(t *testing.T) {
	f := newSLAFixture(t, fastPoll)
	if resp := f.putPolicy(t, f.admin, "normal", map[string]any{"firstResponseMinutes": 1, "resolutionMinutes": 600}); resp.Status != http.StatusOK {
		t.Fatalf("policy: status = %d, body = %s", resp.Status, resp.Body)
	}
	attrs := []attribute.KeyValue{attribute.String("target", "first_response"), attribute.String("priority", "normal")}
	before := counterValue(t, metricSlaBreaches, attrs...)
	tk := f.ticket(t, "normal")
	f.clock.Advance(2 * time.Minute)
	waitBreaches(t, f.events, tk.ID, 1)
	time.Sleep(tickWait)
	got := breaches(t, f.events, tk.ID)
	if len(got) != 1 || got[0].Target != "first_response" || got[0].Priority != "normal" || got[0].Number != tk.Number ||
		!got[0].DueAt.Equal(tk.CreatedAt.Add(time.Minute)) {
		t.Fatalf("breaches = %+v", got)
	}
	evs := waitEventsOf(t, f.events, eventSlaBreached, "tickets/"+tk.ID, 1)
	if evs[0].Actor != "helpdesk" || evs[0].ActorType != "service" {
		t.Errorf("actor = %q (%s)", evs[0].Actor, evs[0].ActorType)
	}
	if got := counterValue(t, metricSlaBreaches, attrs...) - before; got != 1 {
		t.Errorf("sla.breaches = %d, want 1", got)
	}
	st := f.get(t, tk.ID)
	if !st.SLA.FirstResponse.Breached || st.SLA.Resolution.Breached {
		t.Fatalf("sla = %+v", st.SLA)
	}
}

// I11: a reply after the due time and before the worker run. The reply command
// writes the breach event. A worker that starts later writes no second event.
func TestSLA_I11_ReplyAfterDue(t *testing.T) {
	db := env.NewDB(t)
	f := newSLAFixture(t, slowPoll, testserver.WithDB(db))
	tk := f.ticket(t, "urgent")
	f.clock.Advance(61 * time.Minute)
	mustReply(t, f.srv, f.agent, tk.ID, "Late", "")
	got := waitBreaches(t, f.events, tk.ID, 1)
	if len(got) != 1 || got[0].Target != "first_response" {
		t.Fatalf("breaches = %+v", got)
	}
	st := f.get(t, tk.ID)
	if st.SLA.FirstResponse.CompletedAt == nil || !st.SLA.FirstResponse.Breached {
		t.Fatalf("sla = %+v", st.SLA.FirstResponse)
	}
	// A second service on the same database, with a fast worker.
	second := env.Start(t, testserver.WithDB(db), testserver.WithClock(f.clock.Now), fastPoll)
	second.WaitReady(t)
	time.Sleep(tickWait)
	if got := breaches(t, f.events, tk.ID); len(got) != 1 {
		t.Fatalf("breaches after the worker runs = %+v", got)
	}
}

// I12: 2 service instances with the SLA worker and 50 due targets. One event for
// each target.
func TestSLA_I12_TwoWorkers(t *testing.T) {
	events, _ := readers(t)
	clock := newTestClock()
	db := env.NewDB(t)
	first := started(t, testserver.WithDB(db), testserver.WithClock(clock.Now), fastPoll)
	started(t, testserver.WithDB(db), testserver.WithClock(clock.Now), fastPoll)
	token := agentToken(t)
	c := mustCreate(t, first, token, "Customer", fmt.Sprintf("many-%s@customer.test", uuid.NewString()[:8]))
	want := map[string]bool{}
	for i := range 50 {
		tk := mustTicket(t, first, token, c.ID, fmt.Sprintf("Ticket %d", i), map[string]any{"priority": "urgent"})
		want[tk.ID] = true
	}
	clock.Advance(2 * time.Hour)
	deadline := time.Now().Add(60 * time.Second)
	for {
		seen := 0
		for id := range want {
			seen += len(breaches(t, events, id))
		}
		if seen >= 50 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("breach events = %d after 60 seconds, want 50", seen)
		}
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(tickWait)
	for id := range want {
		if got := breaches(t, events, id); len(got) != 1 || got[0].Target != "first_response" {
			t.Fatalf("ticket %s: breaches = %+v", id, got)
		}
	}
}

// I13: a pending ticket with a resolution due time in the past has no resolution
// breach.
func TestSLA_I13_PendingNoBreach(t *testing.T) {
	f := newSLAFixture(t, fastPoll)
	tk := f.ticket(t, "urgent")
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "pending"})
	f.clock.Advance(10 * time.Hour)
	waitBreaches(t, f.events, tk.ID, 1)
	time.Sleep(tickWait)
	got := breaches(t, f.events, tk.ID)
	if len(got) != 1 || got[0].Target != "first_response" {
		t.Fatalf("breaches = %v, want only first_response", targetsOf(got))
	}
	if st := f.get(t, tk.ID); st.SLA.Resolution.Breached || !st.SLA.Resolution.Paused {
		t.Fatalf("resolution = %+v", st.SLA.Resolution)
	}
}

// I14: a change to resolved sets the completion time and records the resolution
// time.
func TestSLA_I14_Resolve(t *testing.T) {
	f := newSLAFixture(t, slowPoll)
	attrs := []attribute.KeyValue{attribute.String("priority", "high"), attribute.String("channel", "api")}
	before := histogramCount(t, metricResolution, attrs...)
	tk := f.ticket(t, "high")
	f.clock.Advance(30 * time.Minute)
	got := mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "resolved"})
	if got.SLA == nil || got.SLA.Resolution == nil || got.SLA.Resolution.CompletedAt == nil || got.SLA.Resolution.Breached {
		t.Fatalf("sla = %+v", got.SLA)
	}
	fr := got.SLA.FirstResponse
	if fr == nil || fr.StoppedAt == nil || fr.CompletedAt != nil || !fr.StoppedAt.Equal(*got.SLA.Resolution.CompletedAt) {
		t.Fatalf("first response = %+v", fr)
	}
	if n := histogramCount(t, metricResolution, attrs...) - before; n != 1 {
		t.Errorf("resolution_time values = %d, want 1", n)
	}
	// A second change to closed adds no value.
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "closed"})
	if n := histogramCount(t, metricResolution, attrs...) - before; n != 1 {
		t.Errorf("resolution_time values after closed = %d, want 1", n)
	}
}

// I19: a change to resolved after the resolution due time and before the worker
// run. The update command writes the breach event, once for each target.
func TestSLA_I19_ResolveAfterDue(t *testing.T) {
	f := newSLAFixture(t, slowPoll)
	tk := f.ticket(t, "urgent")
	f.clock.Advance(9 * time.Hour)
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "resolved"})
	got := waitBreaches(t, f.events, tk.ID, 2)
	if len(got) != 2 {
		t.Fatalf("breaches = %v", targetsOf(got))
	}
	st := f.get(t, tk.ID)
	if !st.SLA.Resolution.Breached || st.SLA.Resolution.CompletedAt == nil || !st.SLA.FirstResponse.Breached {
		t.Fatalf("sla = %+v %+v", st.SLA.FirstResponse, st.SLA.Resolution)
	}
}

// I20: a tracked ticket that the previous version changed with SQL. The worker
// marks no target that the change stopped.
func TestSLA_I20_PreviousVersionWrites(t *testing.T) {
	f := newSLAFixture(t, fastPoll)
	replied, resolved, pending := f.ticket(t, "urgent"), f.ticket(t, "urgent"), f.ticket(t, "urgent")
	ctx := context.Background()
	pool := f.srv.Pool(t)
	if _, err := pool.Exec(ctx, `
		INSERT INTO ticket_messages (id, ticket_id, kind, author_id, body, delivery_status, email_request, created_at, updated_at)
		VALUES ($1, $2, 'agent_reply', 'agent', 'Text', 'sent', '{}', now(), now())`, uuid.NewString(), replied.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tickets SET status = 'resolved' WHERE id = $1`, resolved.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tickets SET status = 'pending' WHERE id = $1`, pending.ID); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(10 * time.Hour)
	// The ticket with a reply still breaches the resolution, and the pending
	// ticket still breaches the first response. The targets that the SQL stopped
	// must not breach.
	waitBreaches(t, f.events, pending.ID, 1)
	waitBreaches(t, f.events, replied.ID, 1)
	time.Sleep(tickWait)
	for _, tc := range []struct {
		name   string
		id     string
		denied string
	}{{"replied", replied.ID, "first_response"}, {"resolved", resolved.ID, ""}, {"pending", pending.ID, "resolution"}} {
		for _, b := range breaches(t, f.events, tc.id) {
			if tc.denied == "" || b.Target == tc.denied {
				t.Errorf("%s: unexpected breach %+v", tc.name, b)
			}
		}
	}
}

// I18: a priority change from low to urgent with the clock 2 hours after the
// create. The first response breaches at once, with one event from the update.
func TestSLA_I18_PriorityChangeBreach(t *testing.T) {
	f := newSLAFixture(t, slowPoll)
	tk := f.ticket(t, "low")
	f.clock.Advance(2 * time.Hour)
	got := mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"priority": "urgent"})
	if got.SLA == nil || !got.SLA.FirstResponse.Breached || got.SLA.Resolution.Breached {
		t.Fatalf("sla = %+v", got.SLA)
	}
	wantDue(t, "resolution", &slaTarget{DueAt: got.SLA.Resolution.DueAt}, tk.CreatedAt, 480)
	b := waitBreaches(t, f.events, tk.ID, 1)
	if len(b) != 1 || b[0].Target != "first_response" || b[0].Priority != "urgent" {
		t.Fatalf("breaches = %+v", b)
	}
	// A priority change after the breach does not start a new timer.
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"priority": "high"})
	if st := f.get(t, tk.ID); !st.SLA.FirstResponse.Breached {
		t.Fatalf("sla = %+v", st.SLA)
	}
	time.Sleep(settle)
	if got := breaches(t, f.events, tk.ID); len(got) != 1 {
		t.Fatalf("breaches = %+v", got)
	}
}

// I15: the MCP tools list_sla_policies and update_sla_policy, and the argument
// slaBreached of list_tickets. They give the results of REST.
func TestSLA_I15_MCP(t *testing.T) {
	f := newSLAFixture(t, fastPoll)
	s := mcpConnect(t, f.srv, f.admin)
	var list slaPolicyList
	mcpOK(t, mcpCall(t, s, "list_sla_policies", map[string]any{}), &list)
	if len(list.Items) != 4 || list.Items[0].Priority != "urgent" {
		t.Fatalf("policies = %+v", list.Items)
	}
	var p slaPolicy
	mcpOK(t, mcpCall(t, s, "update_sla_policy", map[string]any{"priority": "low", "firstResponseMinutes": 15, "resolutionMinutes": 100}), &p)
	if p.Priority != "low" || *p.FirstResponseMinutes != 15 {
		t.Fatalf("policy = %+v", p)
	}
	entries := waitAudits(t, f.audits, actionSlaPolicy, "low", 1)
	if entries[0].Entry.Details["channel"] != "mcp" || entries[0].Entry.Result != "success" {
		t.Fatalf("entry = %+v", entries[0].Entry)
	}
	e := mcpFail(t, mcpCall(t, s, "update_sla_policy", map[string]any{"priority": "x", "firstResponseMinutes": 15}))
	if e.Code != "sla_policy_not_found" {
		t.Fatalf("error = %+v", e)
	}
	e = mcpFail(t, mcpCall(t, s, "update_sla_policy", map[string]any{"priority": "low", "firstResponseMinutes": 0}))
	if e.Code != "validation_failed" && e.Code != "invalid_arguments" {
		t.Fatalf("error = %+v", e)
	}
	// A token with no write scope is refused.
	denied := mcpRaw(t, f.srv, agentToken(t), "update_sla_policy", map[string]any{"priority": "low", "firstResponseMinutes": 15})
	if denied.Status != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", denied.Status, denied.Body)
	}

	late := f.ticket(t, "urgent")
	f.clock.Advance(2 * time.Hour)
	waitBreaches(t, f.events, late.ID, 1)
	var page ticketPage
	mcpOK(t, mcpCall(t, s, "list_tickets", map[string]any{"slaBreached": true}), &page)
	if got := ids(page.Items); len(got) != 1 || got[0] != late.ID || page.Items[0].SLA == nil {
		t.Fatalf("breached tickets = %v", got)
	}
}

// I17: the service registers the 10 event types and the manifest with the role
// admin, and is ready.
func TestSLA_I17_Registration(t *testing.T) {
	srv := started(t)
	if srv.Ready() != http.StatusOK {
		t.Fatalf("readiness = %d, want 200", srv.Ready())
	}
	// The identity service has the permission, so the admin client gets a token
	// that has it.
	if tok := adminToken(t); tok == "" {
		t.Fatal("no admin token")
	}
	catalog := env.DoEvents(t, "/v1/event-types?app=helpdesk")
	var page struct {
		Items []struct {
			Type string `json:"type"`
		} `json:"items"`
	}
	catalog.JSON(t, &page)
	seen := map[string]bool{}
	for _, it := range page.Items {
		seen[it.Type] = true
	}
	if len(seen) != 10 || !seen[eventSlaBreached] || !seen[eventSlaPolicyUpdated] {
		t.Fatalf("event types = %v", seen)
	}
}

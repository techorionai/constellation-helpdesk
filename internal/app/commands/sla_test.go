package commands_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// Unit tests of the SLA steps of the commands (plan 012, issue 23).

// slaNow is the time of the clock of the fixtures.
var slaNow = time.Date(2026, 11, 28, 10, 0, 0, 123456000, time.UTC)

// trackedTicket is a ticket that was created at the given time with the default
// policy of the priority.
func trackedTicket(created time.Time, p domain.TicketPriority) domain.Ticket {
	t := openTicket()
	t.Priority, t.CreatedAt = p, created
	for _, pol := range domain.DefaultSlaPolicies(created) {
		if pol.Priority == p {
			t.StartSla(pol)
		}
	}
	return t
}

func TestSlaCreateSetsDueTimes(t *testing.T) {
	f := newTicketFixture(t)
	urgent := domain.PriorityUrgent
	in := goodTicketInput()
	in.Priority = &urgent
	got, err := f.create.Execute(context.Background(), commands.CreateTicket{Input: in, Principal: agent})
	if err != nil {
		t.Fatal(err)
	}
	s := got.Sla
	if !s.Tracked || s.FirstResponseDueAt == nil || !s.FirstResponseDueAt.Equal(slaNow.Add(time.Hour)) ||
		s.ResolutionDueAt == nil || !s.ResolutionDueAt.Equal(slaNow.Add(8*time.Hour)) {
		t.Fatalf("sla = %+v", s)
	}
	if ins := f.repo.Inserted(); len(ins) != 1 || !ins[0].Sla.Tracked {
		t.Fatalf("inserted = %+v", ins)
	}
}

func TestSlaReplyFirstResponse(t *testing.T) {
	late := slaNow.Add(-61 * time.Minute)
	t.Run("a reply after the due time writes the breach event", func(t *testing.T) {
		f := newReplyFixture(t)
		f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
			return trackedTicket(late.Add(-time.Second), domain.PriorityUrgent), nil
		}
		m, err := doReply(f, context.Background(), "Hello", nil)
		if err != nil {
			t.Fatal(err)
		}
		if m.AuthorType != domain.AuthorService || m.ActID != nil {
			t.Fatalf("author = %q, act = %v", m.AuthorType, m.ActID)
		}
		up := f.tickets.SlaUpdated()
		if len(up) != 1 || up[0].Sla.FirstRespondedAt == nil || up[0].Sla.FirstResponseBreachedAt == nil {
			t.Fatalf("SLA updates = %+v", up)
		}
		evs := f.events.Events()
		if len(evs) != 2 || evs[1].Type != domain.EventSlaBreached || evs[1].Actor.ID != "helpdesk" || evs[1].Actor.Type != auth.PrincipalService {
			t.Fatalf("events = %+v", evs)
		}
		data, ok := evs[1].Data.(domain.SlaBreachedData)
		if !ok || data.Target != domain.SlaFirstResponse || data.Priority != domain.PriorityUrgent || data.Number != 42 {
			t.Fatalf("data = %+v", evs[1].Data)
		}
		if len(f.audit.Entries()) != 1 {
			t.Fatalf("a breach must write no audit entry: %+v", f.audit.Entries())
		}
	})
	t.Run("a second reply changes nothing", func(t *testing.T) {
		f := newReplyFixture(t)
		tk := trackedTicket(slaNow.Add(-time.Minute), domain.PriorityUrgent)
		tk.Sla.FirstRespondedAt = &late
		f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) { return tk, nil }
		if _, err := doReply(f, context.Background(), "Hello", nil); err != nil {
			t.Fatal(err)
		}
		if len(f.tickets.SlaUpdated()) != 0 || len(f.events.Events()) != 1 {
			t.Fatalf("SLA updates = %v, events = %d", f.tickets.SlaUpdated(), len(f.events.Events()))
		}
	})
	t.Run("a ticket with no timer", func(t *testing.T) {
		f := newReplyFixture(t)
		if _, err := doReply(f, context.Background(), "Hello", nil); err != nil {
			t.Fatal(err)
		}
		if len(f.tickets.SlaUpdated()) != 0 {
			t.Fatal("a ticket with no timer must get no SLA update")
		}
	})
}

// U9 and I16: the author type of a reply for an agent principal and for a user
// that an agent acts for. The identity fixture cannot make such a token, so this
// unit test runs the command with these principals.
func TestSlaReplyAuthorType(t *testing.T) {
	for _, tc := range []struct {
		name      string
		principal auth.Principal
		wantType  domain.AuthorType
		wantAct   string
	}{
		{"agent", auth.Principal{ID: "a1", Type: auth.PrincipalAgent}, domain.AuthorAgent, ""},
		{"user acted for by an agent", auth.Principal{ID: "u1", Type: auth.PrincipalUser, Act: &auth.Actor{ID: "a2", Type: auth.PrincipalAgent}}, domain.AuthorAgent, "a2"},
		{"user", auth.Principal{ID: "u1", Type: auth.PrincipalUser}, domain.AuthorUser, ""},
		{"workflow", auth.Principal{ID: "w1", Type: auth.PrincipalWorkflow}, domain.AuthorWorkflow, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReplyFixture(t)
			f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
				return trackedTicket(slaNow.Add(-time.Minute), domain.PriorityNormal), nil
			}
			m, err := f.reply.Execute(context.Background(), commands.ReplyToTicket{
				TicketID: ticketID, Input: domain.ReplyInput{Text: "Hi"}, Principal: tc.principal,
			})
			if err != nil {
				t.Fatal(err)
			}
			if m.AuthorType != tc.wantType {
				t.Fatalf("author type = %q, want %q", m.AuthorType, tc.wantType)
			}
			if (tc.wantAct == "") != (m.ActID == nil) || (m.ActID != nil && *m.ActID != tc.wantAct) {
				t.Fatalf("act ID = %v, want %q", m.ActID, tc.wantAct)
			}
			ins := f.messages.Inserted()
			if len(ins) != 1 || ins[0].AuthorType != tc.wantType {
				t.Fatalf("inserted = %+v", ins)
			}
		})
	}
}

func TestSlaUpdateTicket(t *testing.T) {
	resolved, pending := domain.StatusResolved, domain.StatusPending
	urgent := domain.PriorityUrgent
	t.Run("a change to resolved after the due time writes both breach events", func(t *testing.T) {
		f := newTicketFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
			return trackedTicket(slaNow.Add(-9*time.Hour), domain.PriorityUrgent), nil
		}
		got, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Status: &resolved}, Principal: agent,
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.Sla.ResolvedAt == nil || got.Sla.ResolutionBreachedAt == nil || got.Sla.FirstResponseBreachedAt == nil {
			t.Fatalf("sla = %+v", got.Sla)
		}
		var n int
		for _, ev := range f.events.Events() {
			if ev.Type == domain.EventSlaBreached {
				n++
				if ev.Actor.ID != "helpdesk" {
					t.Errorf("actor = %+v", ev.Actor)
				}
			}
		}
		if n != 2 {
			t.Fatalf("breach events = %d, want 2", n)
		}
		if len(f.audit.Entries()) != 1 {
			t.Fatalf("a breach must write no audit entry: %+v", f.audit.Entries())
		}
	})
	t.Run("a change to pending starts a pause", func(t *testing.T) {
		f := newTicketFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
			return trackedTicket(slaNow.Add(-time.Minute), domain.PriorityNormal), nil
		}
		got, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Status: &pending}, Principal: agent,
		})
		if err != nil || got.Sla.PausedAt == nil {
			t.Fatalf("sla = %+v, error = %v", got.Sla, err)
		}
	})
	t.Run("a priority change reads the new policy", func(t *testing.T) {
		f := newTicketFixture(t)
		created := slaNow.Add(-30 * time.Minute)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
			return trackedTicket(created, domain.PriorityLow), nil
		}
		got, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Priority: &urgent}, Principal: agent,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Sla.FirstResponseDueAt.Equal(created.Add(time.Hour)) || !got.Sla.ResolutionDueAt.Equal(created.Add(8*time.Hour)) {
			t.Fatalf("sla = %+v", got.Sla)
		}
	})
	t.Run("a ticket with no timer gets none", func(t *testing.T) {
		f := newTicketFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) { return existingTicket(), nil }
		got, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Priority: &urgent, Status: &resolved}, Principal: agent,
		})
		if err != nil || got.Sla.Tracked || got.Sla.ResolvedAt != nil || got.Sla.FirstResponseDueAt != nil {
			t.Fatalf("sla = %+v, error = %v", got.Sla, err)
		}
	})
}

// U13: the histograms of the first response time and of the resolution time have
// the 12 bucket limits of the plan.
func TestSlaU13_HistogramBuckets(t *testing.T) {
	m, err := commands.NewSlaMetrics()
	if err != nil {
		t.Fatal(err)
	}
	tk := trackedTicket(slaNow.Add(-time.Hour), domain.PriorityNormal)
	m.FirstResponse(context.Background(), tk, slaNow, domain.AuthorUser)
	m.Resolution(context.Background(), tk, slaNow)
	var rm metricdata.ResourceMetrics
	if err := metricReader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, sm := range rm.ScopeMetrics {
		for _, md := range sm.Metrics {
			h, ok := md.Data.(metricdata.Histogram[float64])
			if !ok || (md.Name != "constellation.helpdesk.tickets.first_response_time" && md.Name != "constellation.helpdesk.tickets.resolution_time") {
				continue
			}
			seen[md.Name] = true
			if md.Unit != "s" {
				t.Errorf("%s: unit = %q", md.Name, md.Unit)
			}
			for _, dp := range h.DataPoints {
				if len(dp.Bounds) != 12 || dp.Bounds[0] != 60 || dp.Bounds[11] != 604800 {
					t.Errorf("%s: bounds = %v", md.Name, dp.Bounds)
				}
			}
		}
	}
	if len(seen) != 2 {
		t.Fatalf("histograms = %v", seen)
	}
	if len(commands.TimeBucketBounds) != 12 {
		t.Fatalf("bucket limits = %d, want 12", len(commands.TimeBucketBounds))
	}
}

func TestUpdateSlaPolicy(t *testing.T) {
	type fx struct {
		f      *ticketFixture
		update *commands.UpdateSlaPolicyHandler
	}
	setup := func(t *testing.T) fx {
		f := newTicketFixture(t)
		store := f.sla
		h, err := commands.NewUpdateSlaPolicy(commands.SlaPolicyDeps{
			Store: store, Tx: f.tx, Events: f.events, Audit: f.audit, Refusals: f.refusals, Now: func() time.Time { return slaNow },
		})
		if err != nil {
			t.Fatal(err)
		}
		return fx{f: f, update: h}
	}
	min := func(n int) *int { return &n }
	t.Run("a change writes the row, the event, and the entry", func(t *testing.T) {
		s := setup(t)
		got, err := s.update.Execute(context.Background(), commands.UpdateSlaPolicy{
			Priority: "high", Input: domain.SlaPolicyInput{FirstResponseMinutes: min(120), ResolutionMinutes: min(1440)}, Principal: agent,
		})
		if err != nil || *got.FirstResponseMinutes != 120 {
			t.Fatalf("policy = %+v, error = %v", got, err)
		}
		evs := s.f.events.Events()
		if len(evs) != 1 || evs[0].Type != domain.EventSlaPolicyUpdated || evs[0].Subject != "sla-policies/high" {
			t.Fatalf("events = %+v", evs)
		}
		data := evs[0].Data.(domain.SlaPolicyUpdatedData)
		if len(data.ChangedFields) != 1 || data.ChangedFields[0] != "first_response_minutes" {
			t.Fatalf("data = %+v", data)
		}
		entries := s.f.audit.Entries()
		if len(entries) != 1 || entries[0].Action != "helpdesk:sla_policy:update" || entries[0].Target.ID != "high" ||
			entries[0].Target.Type != "sla_policy" || entries[0].Result != audit.Success {
			t.Fatalf("entries = %+v", entries)
		}
		if len(s.f.sla.Updated()) != 1 {
			t.Fatal("the policy is not stored")
		}
	})
	t.Run("a request with no change writes nothing", func(t *testing.T) {
		s := setup(t)
		if _, err := s.update.Execute(context.Background(), commands.UpdateSlaPolicy{
			Priority: "high", Input: domain.SlaPolicyInput{FirstResponseMinutes: min(240), ResolutionMinutes: min(1440)}, Principal: agent,
		}); err != nil {
			t.Fatal(err)
		}
		if len(s.f.events.Events()) != 0 || len(s.f.audit.Entries()) != 0 || len(s.f.sla.Updated()) != 0 {
			t.Fatal("an update with no change must write nothing")
		}
	})
	t.Run("a priority that is not valid", func(t *testing.T) {
		s := setup(t)
		_, err := s.update.Execute(context.Background(), commands.UpdateSlaPolicy{Priority: "x", Principal: agent})
		if pe := problem(t, err); pe.Status != http.StatusNotFound || pe.Code != "sla_policy_not_found" {
			t.Fatalf("problem = %+v", pe)
		}
		entries := s.f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Target != nil {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("a target out of range", func(t *testing.T) {
		s := setup(t)
		_, err := s.update.Execute(context.Background(), commands.UpdateSlaPolicy{
			Priority: "low", Input: domain.SlaPolicyInput{ResolutionMinutes: min(0)}, Principal: agent,
		})
		if err == nil {
			t.Fatal("no error")
		}
		entries := s.f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Target == nil || entries[0].Target.ID != "low" ||
			entries[0].Details["code"] != "validation_failed" {
			t.Fatalf("entries = %+v", entries)
		}
	})
}

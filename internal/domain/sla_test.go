package domain_test

import (
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
)

// The tests of this file are the unit tests U2 to U9 and U14 to U18 of the plan
// of the SLA timers (issue 23). The test name has the plan ID.

var slaStart = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func minutes(m int) *int { return &m }

func defaultPolicy(t *testing.T, p domain.TicketPriority) domain.SlaPolicy {
	t.Helper()
	for _, d := range domain.DefaultSlaPolicies(slaStart) {
		if d.Priority == p {
			return d
		}
	}
	t.Fatalf("no default policy for %s", p)
	return domain.SlaPolicy{}
}

// newTracked returns a ticket that was created at slaStart with the default
// policy of its priority.
func newTracked(t *testing.T, p domain.TicketPriority) domain.Ticket {
	t.Helper()
	prio := p
	tk := domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", Priority: &prio, CustomerID: customerID}, slaStart)
	tk.StartSla(defaultPolicy(t, p))
	return tk
}

func at(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || !got.Equal(want) {
		t.Fatalf("time = %v, want %v", got, want)
	}
}

// U2: the due times of a new ticket for each priority, and for a policy with no
// resolution target.
func TestSlaU2_DueTimes(t *testing.T) {
	for _, tc := range []struct {
		p           domain.TicketPriority
		first, resl time.Duration
	}{
		{domain.PriorityUrgent, time.Hour, 8 * time.Hour},
		{domain.PriorityHigh, 4 * time.Hour, 24 * time.Hour},
		{domain.PriorityNormal, 8 * time.Hour, 72 * time.Hour},
		{domain.PriorityLow, 24 * time.Hour, 168 * time.Hour},
	} {
		tk := newTracked(t, tc.p)
		if !tk.Sla.Tracked {
			t.Fatalf("%s: not tracked", tc.p)
		}
		at(t, tk.Sla.FirstResponseDueAt, slaStart.Add(tc.first))
		at(t, tk.Sla.ResolutionDueAt, slaStart.Add(tc.resl))
	}
	tk := domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", CustomerID: customerID}, slaStart)
	tk.StartSla(domain.SlaPolicy{Priority: domain.PriorityNormal, FirstResponseMinutes: minutes(30)})
	at(t, tk.Sla.FirstResponseDueAt, slaStart.Add(30*time.Minute))
	if tk.Sla.ResolutionDueAt != nil {
		t.Fatalf("resolution due = %v, want nil", tk.Sla.ResolutionDueAt)
	}
	if tk.Sla.View().Resolution != nil {
		t.Fatal("the view has a resolution target with no due time")
	}
}

// U3: a reply before the due time, and a reply after it.
func TestSlaU3_FirstResponse(t *testing.T) {
	tk := newTracked(t, domain.PriorityUrgent)
	due := *tk.Sla.FirstResponseDueAt
	if b := tk.CompleteFirstResponse(due.Add(-time.Second)); len(b) != 0 {
		t.Fatalf("breaches = %+v", b)
	}
	at(t, tk.Sla.FirstRespondedAt, due.Add(-time.Second))
	if tk.Sla.FirstResponseBreachedAt != nil {
		t.Fatal("the target is breached")
	}
	// A second reply changes nothing.
	if b := tk.CompleteFirstResponse(due.Add(time.Hour)); len(b) != 0 || tk.Sla.FirstResponseBreachedAt != nil {
		t.Fatalf("a second reply breaches: %+v", b)
	}

	late := newTracked(t, domain.PriorityUrgent)
	b := late.CompleteFirstResponse(due.Add(10 * time.Second))
	if len(b) != 1 || b[0].Target != domain.SlaFirstResponse || !b[0].DueAt.Equal(due) {
		t.Fatalf("breaches = %+v", b)
	}
	at(t, late.Sla.FirstRespondedAt, due.Add(10*time.Second))
	if late.Sla.FirstResponseBreachedAt == nil {
		t.Fatal("the target is not breached")
	}
	v := late.Sla.View().FirstResponse
	if v == nil || v.CompletedAt == nil || !v.Breached {
		t.Fatalf("view = %+v", v)
	}
}

// U4: a change to pending at T1 and back to open at T1 plus 2 hours.
func TestSlaU4_Pause(t *testing.T) {
	tk := newTracked(t, domain.PriorityNormal)
	due := *tk.Sla.ResolutionDueAt
	t1 := slaStart.Add(time.Hour)
	if b := tk.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, t1); len(b) != 0 {
		t.Fatalf("breaches = %+v", b)
	}
	at(t, tk.Sla.PausedAt, t1)
	v := tk.Sla.View().Resolution
	if !v.Paused || v.PausedAt == nil || !v.DueAt.Equal(due) {
		t.Fatalf("view during the pause = %+v", v)
	}
	tk.ApplyStatusChange(domain.StatusPending, domain.StatusOpen, t1.Add(2*time.Hour))
	if tk.Sla.PausedSeconds != 7200 || tk.Sla.PausedAt != nil {
		t.Fatalf("paused seconds = %d, paused at = %v", tk.Sla.PausedSeconds, tk.Sla.PausedAt)
	}
	at(t, tk.Sla.ResolutionDueAt, due.Add(2*time.Hour))
	// The first response timer does not pause.
	at(t, tk.Sla.FirstResponseDueAt, slaStart.Add(8*time.Hour))
}

// R6: a pause that ends with a move to resolved or closed. The end of the pause
// moves the due time before the breach check, so the ticket does not breach for
// the time of the pause.
func TestSlaPauseEndsWithResolve(t *testing.T) {
	for _, to := range []domain.TicketStatus{domain.StatusResolved, domain.StatusClosed} {
		t.Run(string(to), func(t *testing.T) {
			tk := newTracked(t, domain.PriorityNormal)
			due := *tk.Sla.ResolutionDueAt
			t1 := due.Add(-time.Hour)
			first := slaStart
			tk.Sla.FirstRespondedAt = &first
			if b := tk.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, t1); len(b) != 0 {
				t.Fatalf("breaches = %+v", b)
			}
			// The end of the pause is after the original due time.
			end := due.Add(30 * time.Minute)
			if b := tk.ApplyStatusChange(domain.StatusPending, to, end); len(b) != 0 {
				t.Fatalf("breaches = %+v", b)
			}
			if tk.Sla.ResolutionBreachedAt != nil || tk.Sla.PausedAt != nil {
				t.Fatalf("breached at = %v, paused at = %v", tk.Sla.ResolutionBreachedAt, tk.Sla.PausedAt)
			}
			at(t, tk.Sla.ResolutionDueAt, due.Add(90*time.Minute))
			at(t, tk.Sla.ResolvedAt, end)
		})
	}
}

// U5: a change to pending after a breach mark, and after the due time with no
// mark.
func TestSlaU5_PendingAfterDue(t *testing.T) {
	marked := newTracked(t, domain.PriorityUrgent)
	due := *marked.Sla.ResolutionDueAt
	if b := marked.ApplyStatusChange(domain.StatusOpen, domain.StatusOpen, due); len(b) != 0 {
		t.Fatal("no change must breach nothing")
	}
	b := marked.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, due.Add(time.Minute))
	if len(b) != 1 || b[0].Target != domain.SlaResolution {
		t.Fatalf("breaches = %+v", b)
	}
	if marked.Sla.PausedAt != nil || marked.Sla.ResolutionBreachedAt == nil {
		t.Fatalf("state = %+v", marked.Sla)
	}
	// The breach is final: a later pending change does not pause.
	marked.ApplyStatusChange(domain.StatusPending, domain.StatusOpen, due.Add(2*time.Minute))
	if b := marked.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, due.Add(3*time.Minute)); len(b) != 0 || marked.Sla.PausedAt != nil {
		t.Fatalf("breaches = %+v, paused = %v", b, marked.Sla.PausedAt)
	}
}

// U6: a priority change from low to urgent 30 minutes after the create, with no
// reply.
func TestSlaU6_PriorityChange(t *testing.T) {
	tk := newTracked(t, domain.PriorityLow)
	tk.Priority = domain.PriorityUrgent
	b := tk.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), slaStart.Add(30*time.Minute))
	if len(b) != 0 {
		t.Fatalf("breaches = %+v", b)
	}
	at(t, tk.Sla.FirstResponseDueAt, slaStart.Add(time.Hour))
	at(t, tk.Sla.ResolutionDueAt, slaStart.Add(8*time.Hour))
}

// U7: a priority change after the first response completed.
func TestSlaU7_PriorityAfterFirstResponse(t *testing.T) {
	tk := newTracked(t, domain.PriorityLow)
	tk.CompleteFirstResponse(slaStart.Add(time.Hour))
	old := *tk.Sla.FirstResponseDueAt
	tk.Priority = domain.PriorityUrgent
	tk.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), slaStart.Add(2*time.Hour))
	at(t, tk.Sla.FirstResponseDueAt, old)
	at(t, tk.Sla.ResolutionDueAt, slaStart.Add(8*time.Hour))
	if tk.Sla.FirstResponseBreachedAt != nil {
		t.Fatal("a completed target must not breach")
	}
}

// U8: a change to resolved before a reply, then to open, then a reply.
func TestSlaU8_ResolveBeforeReply(t *testing.T) {
	tk := newTracked(t, domain.PriorityNormal)
	resolved := slaStart.Add(time.Hour)
	if b := tk.ApplyStatusChange(domain.StatusOpen, domain.StatusResolved, resolved); len(b) != 0 {
		t.Fatalf("breaches = %+v", b)
	}
	at(t, tk.Sla.ResolvedAt, resolved)
	v := tk.Sla.View()
	if v.FirstResponse.StoppedAt == nil || !v.FirstResponse.StoppedAt.Equal(resolved) || v.FirstResponse.CompletedAt != nil {
		t.Fatalf("first response view = %+v", v.FirstResponse)
	}
	if v.Resolution.CompletedAt == nil {
		t.Fatalf("resolution view = %+v", v.Resolution)
	}
	tk.ApplyStatusChange(domain.StatusResolved, domain.StatusOpen, resolved.Add(time.Hour))
	if b := tk.CompleteFirstResponse(resolved.Add(2 * time.Hour)); len(b) != 0 || tk.Sla.FirstRespondedAt != nil {
		t.Fatalf("a later reply completes a stopped target: %+v", b)
	}
	at(t, tk.Sla.ResolvedAt, resolved)
	if tk.Sla.PausedAt != nil || tk.Sla.FirstResponseBreachedAt != nil {
		t.Fatalf("state = %+v", tk.Sla)
	}
	// A change to pending after a resolution starts no pause.
	tk.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, resolved.Add(3*time.Hour))
	if tk.Sla.PausedAt != nil {
		t.Fatal("a resolved ticket pauses")
	}
}

// A change to resolved after the due time marks the breach of each target (D9).
func TestSlaD9_ResolveAfterDue(t *testing.T) {
	tk := newTracked(t, domain.PriorityUrgent)
	b := tk.ApplyStatusChange(domain.StatusOpen, domain.StatusClosed, slaStart.Add(9*time.Hour))
	if len(b) != 2 || b[0].Target != domain.SlaFirstResponse || b[1].Target != domain.SlaResolution {
		t.Fatalf("breaches = %+v", b)
	}
	// A second call changes nothing.
	if b := tk.ApplyStatusChange(domain.StatusClosed, domain.StatusResolved, slaStart.Add(10*time.Hour)); len(b) != 0 {
		t.Fatalf("breaches = %+v", b)
	}
}

// U9: the author type of a reply.
func TestSlaU9_AuthorType(t *testing.T) {
	for _, tc := range []struct {
		principal, act string
		want           domain.AuthorType
	}{
		{"user", "", domain.AuthorUser},
		{"agent", "", domain.AuthorAgent},
		{"user", "agent", domain.AuthorAgent},
		{"service", "", domain.AuthorService},
		{"workflow", "", domain.AuthorWorkflow},
		{"user", "workflow", domain.AuthorUser},
		{"unknown", "", ""},
		{"", "", ""},
	} {
		if got := domain.ReplyAuthorType(tc.principal, tc.act); got != tc.want {
			t.Errorf("ReplyAuthorType(%q, %q) = %q, want %q", tc.principal, tc.act, got, tc.want)
		}
	}
}

// U14: a priority change to a policy with no first response target, a ticket with
// no resolution target that gets a policy with one, and a ticket with no timer.
func TestSlaU14_PolicyShapes(t *testing.T) {
	tk := newTracked(t, domain.PriorityNormal)
	tk.Priority = domain.PriorityHigh
	tk.ApplyPriorityChange(domain.SlaPolicy{Priority: domain.PriorityHigh, ResolutionMinutes: minutes(60)}, slaStart.Add(time.Minute))
	if tk.Sla.FirstResponseDueAt != nil {
		t.Fatalf("first response due = %v, want nil", tk.Sla.FirstResponseDueAt)
	}
	at(t, tk.Sla.ResolutionDueAt, slaStart.Add(time.Hour))

	noResolution := domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", CustomerID: customerID}, slaStart)
	noResolution.StartSla(domain.SlaPolicy{Priority: domain.PriorityNormal, FirstResponseMinutes: minutes(10)})
	noResolution.Priority = domain.PriorityUrgent
	noResolution.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), slaStart.Add(time.Minute))
	at(t, noResolution.Sla.ResolutionDueAt, slaStart.Add(8*time.Hour))

	old := domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", CustomerID: customerID}, slaStart)
	old.Priority = domain.PriorityUrgent
	if b := old.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), slaStart.Add(24*time.Hour)); len(b) != 0 ||
		old.Sla.FirstResponseDueAt != nil || old.Sla.ResolutionDueAt != nil {
		t.Fatalf("a ticket with no timer changed: %+v %+v", b, old.Sla)
	}
	if old.Sla.View() != nil {
		t.Fatal("a ticket with no timer has a view")
	}
}

// U15: a priority change after the new first response due time breaches at once.
// The resolution does not breach while it pauses.
func TestSlaU15_PriorityChangeBreach(t *testing.T) {
	tk := newTracked(t, domain.PriorityLow)
	now := slaStart.Add(2 * time.Hour)
	tk.Priority = domain.PriorityUrgent
	b := tk.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), now)
	if len(b) != 1 || b[0].Target != domain.SlaFirstResponse || tk.Sla.FirstResponseBreachedAt == nil {
		t.Fatalf("breaches = %+v", b)
	}
	if tk.Sla.ResolutionBreachedAt != nil {
		t.Fatal("the resolution breached")
	}

	paused := newTracked(t, domain.PriorityLow)
	paused.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, slaStart.Add(time.Hour))
	paused.Priority = domain.PriorityUrgent
	// The new resolution due time is 8 hours, and now is 9 hours.
	b = paused.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), slaStart.Add(9*time.Hour))
	for _, x := range b {
		if x.Target == domain.SlaResolution {
			t.Fatalf("the paused resolution breached: %+v", b)
		}
	}
	if paused.Sla.ResolutionBreachedAt != nil {
		t.Fatal("the paused resolution has a breach mark")
	}
}

// U16: a change to pending, a policy change of the priority, then a change to
// open 2 hours later.
func TestSlaU16_PolicyChangeDuringPause(t *testing.T) {
	tk := newTracked(t, domain.PriorityNormal)
	due := *tk.Sla.ResolutionDueAt
	tk.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, slaStart.Add(time.Hour))
	// The policy of the same priority has another value. Ending the pause does
	// not read it.
	tk.ApplyStatusChange(domain.StatusPending, domain.StatusOpen, slaStart.Add(3*time.Hour))
	at(t, tk.Sla.ResolutionDueAt, due.Add(2*time.Hour))
}

// U17: a priority change during a pause, then the end of the pause.
func TestSlaU17_PriorityChangeDuringPause(t *testing.T) {
	tk := newTracked(t, domain.PriorityLow)
	tk.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, slaStart.Add(time.Hour))
	tk.Priority = domain.PriorityHigh
	tk.ApplyPriorityChange(defaultPolicy(t, domain.PriorityHigh), slaStart.Add(2*time.Hour))
	// During the pause the due time is created + target + the ended pauses.
	at(t, tk.Sla.ResolutionDueAt, slaStart.Add(24*time.Hour))
	tk.ApplyStatusChange(domain.StatusPending, domain.StatusOpen, slaStart.Add(4*time.Hour))
	// The pause is 3 hours.
	at(t, tk.Sla.ResolutionDueAt, slaStart.Add(27*time.Hour))
	if tk.Sla.PausedSeconds != 3*3600 {
		t.Fatalf("paused seconds = %d", tk.Sla.PausedSeconds)
	}
}

// U18: a pause with no resolution target, then a priority change to a policy with
// one.
func TestSlaU18_PauseWithNoTarget(t *testing.T) {
	tk := domain.NewTicket(ticketID, domain.NewTicketInput{Subject: "S", CustomerID: customerID}, slaStart)
	tk.StartSla(domain.SlaPolicy{Priority: domain.PriorityNormal, FirstResponseMinutes: minutes(30)})
	tk.ApplyStatusChange(domain.StatusOpen, domain.StatusPending, slaStart.Add(time.Hour))
	if tk.Sla.PausedAt == nil {
		t.Fatal("no pause bookkeeping with no target")
	}
	tk.ApplyStatusChange(domain.StatusPending, domain.StatusOpen, slaStart.Add(2*time.Hour))
	if tk.Sla.PausedSeconds != 3600 || tk.Sla.ResolutionDueAt != nil {
		t.Fatalf("state = %+v", tk.Sla)
	}
	tk.Priority = domain.PriorityUrgent
	tk.ApplyPriorityChange(defaultPolicy(t, domain.PriorityUrgent), slaStart.Add(3*time.Hour))
	at(t, tk.Sla.ResolutionDueAt, slaStart.Add(9*time.Hour))
}

func TestSlaPolicyInput(t *testing.T) {
	if errs := (domain.SlaPolicyInput{FirstResponseMinutes: minutes(0)}).Validate(); len(errs) != 1 || errs[0].Field != "/firstResponseMinutes" {
		t.Fatalf("errors = %+v", errs)
	}
	if errs := (domain.SlaPolicyInput{ResolutionMinutes: minutes(525601)}).Validate(); len(errs) != 1 || errs[0].Field != "/resolutionMinutes" {
		t.Fatalf("errors = %+v", errs)
	}
	if errs := (domain.SlaPolicyInput{FirstResponseMinutes: minutes(1), ResolutionMinutes: minutes(525600)}).Validate(); len(errs) != 0 {
		t.Fatalf("errors = %+v", errs)
	}
	p := defaultPolicy(t, domain.PriorityHigh)
	if got := p.ChangedFields(domain.SlaPolicyInput{FirstResponseMinutes: minutes(240), ResolutionMinutes: minutes(1440)}); len(got) != 0 {
		t.Fatalf("changed = %v", got)
	}
	got := p.ChangedFields(domain.SlaPolicyInput{FirstResponseMinutes: minutes(10)})
	if len(got) != 2 || got[0] != "first_response_minutes" || got[1] != "resolution_minutes" {
		t.Fatalf("changed = %v", got)
	}
}

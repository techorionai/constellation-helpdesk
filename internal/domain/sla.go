package domain

import (
	"time"
)

// Limits of an SLA target. They are the limits of the contract.
const (
	MinSlaMinutes = 1
	MaxSlaMinutes = 525600
)

// SlaTarget is the name of an SLA target of a ticket.
type SlaTarget string

// The SLA targets. They are the values of the contract.
const (
	SlaFirstResponse SlaTarget = "first_response"
	SlaResolution    SlaTarget = "resolution"
)

// Names of the fields of an SLA policy. They are the values of changedFields in
// the data of the event helpdesk.sla_policy.updated.
const (
	FieldFirstResponseMinutes = "first_response_minutes"
	FieldResolutionMinutes    = "resolution_minutes"
)

// SlaPolicy is the SLA policy of one ticket priority. A target with no value has
// no timer.
type SlaPolicy struct {
	Priority             TicketPriority
	FirstResponseMinutes *int
	ResolutionMinutes    *int
	UpdatedAt            time.Time
}

func minutesDuration(m *int) (time.Duration, bool) {
	if m == nil {
		return 0, false
	}
	return time.Duration(*m) * time.Minute, true
}

// FirstResponseTarget returns the first response target, or false if the policy
// has none.
func (p SlaPolicy) FirstResponseTarget() (time.Duration, bool) {
	return minutesDuration(p.FirstResponseMinutes)
}

// ResolutionTarget returns the resolution target, or false if the policy has none.
func (p SlaPolicy) ResolutionTarget() (time.Duration, bool) {
	return minutesDuration(p.ResolutionMinutes)
}

func intPtr(v int) *int { return &v }

// DefaultSlaPolicies returns the default policies of a new install, in the order
// urgent, high, normal, low (plan 012 D1).
func DefaultSlaPolicies(now time.Time) []SlaPolicy {
	return []SlaPolicy{
		{Priority: PriorityUrgent, FirstResponseMinutes: intPtr(60), ResolutionMinutes: intPtr(480), UpdatedAt: now},
		{Priority: PriorityHigh, FirstResponseMinutes: intPtr(240), ResolutionMinutes: intPtr(1440), UpdatedAt: now},
		{Priority: PriorityNormal, FirstResponseMinutes: intPtr(480), ResolutionMinutes: intPtr(4320), UpdatedAt: now},
		{Priority: PriorityLow, FirstResponseMinutes: intPtr(1440), ResolutionMinutes: intPtr(10080), UpdatedAt: now},
	}
}

// SlaPolicyOrder returns the priorities in the order of the list of policies.
func SlaPolicyOrder() []TicketPriority {
	return []TicketPriority{PriorityUrgent, PriorityHigh, PriorityNormal, PriorityLow}
}

// SlaPolicyInput is the input to replace an SLA policy. A nil target has no
// timer after the change.
type SlaPolicyInput struct {
	FirstResponseMinutes *int
	ResolutionMinutes    *int
}

// Validate checks the targets of an input. It returns one error for each target
// that is out of range.
func (in SlaPolicyInput) Validate() []FieldError {
	var errs []FieldError
	check := func(ptr string, v *int) {
		if v != nil && (*v < MinSlaMinutes || *v > MaxSlaMinutes) {
			errs = append(errs, FieldError{
				Field: ptr, Code: CodeInvalidValue, Message: "The value must be from 1 to 525600 minutes.",
			})
		}
	}
	check("/firstResponseMinutes", in.FirstResponseMinutes)
	check("/resolutionMinutes", in.ResolutionMinutes)
	return errs
}

func sameMinutes(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// ChangedFields returns the names of the targets that the input changes, in the
// order first_response_minutes, resolution_minutes.
func (p SlaPolicy) ChangedFields(in SlaPolicyInput) []string {
	var out []string
	if !sameMinutes(p.FirstResponseMinutes, in.FirstResponseMinutes) {
		out = append(out, FieldFirstResponseMinutes)
	}
	if !sameMinutes(p.ResolutionMinutes, in.ResolutionMinutes) {
		out = append(out, FieldResolutionMinutes)
	}
	return out
}

// Apply returns the policy with the targets of the input.
func (p SlaPolicy) Apply(in SlaPolicyInput, now time.Time) SlaPolicy {
	p.FirstResponseMinutes, p.ResolutionMinutes, p.UpdatedAt = in.FirstResponseMinutes, in.ResolutionMinutes, now
	return p
}

// SlaState is the SLA data of a ticket (plan 012 D2 to D9). A time is nil when
// the event has not happened.
type SlaState struct {
	// Tracked is true for a ticket that was created with the timers. A ticket of
	// the previous release has false and gets no timer.
	Tracked                 bool
	FirstResponseDueAt      *time.Time
	FirstRespondedAt        *time.Time
	FirstResponseBreachedAt *time.Time
	ResolutionDueAt         *time.Time
	ResolvedAt              *time.Time
	ResolutionBreachedAt    *time.Time
	// PausedAt is the start of the current pause of the resolution timer.
	PausedAt *time.Time
	// PausedSeconds is the sum of the ended pauses, in seconds.
	PausedSeconds int64
}

// SlaBreach is a target that breached in a change of a ticket. The caller writes
// the event helpdesk.sla.breached for it.
type SlaBreach struct {
	Target SlaTarget
	DueAt  time.Time
}

func timePtr(t time.Time) *time.Time { return &t }

// due tells whether the time is not later than now.
func due(at *time.Time, now time.Time) bool { return at != nil && !at.After(now) }

// StartSla starts the timers of a new ticket with the policy of its priority.
// The due times count from the creation time (D3).
func (t *Ticket) StartSla(p SlaPolicy) {
	t.Sla = SlaState{Tracked: true}
	if d, ok := p.FirstResponseTarget(); ok {
		t.Sla.FirstResponseDueAt = timePtr(t.CreatedAt.Add(d))
	}
	if d, ok := p.ResolutionTarget(); ok {
		t.Sla.ResolutionDueAt = timePtr(t.CreatedAt.Add(d))
	}
}

// breachFirstResponse marks the first response target as breached if it is due.
func (t *Ticket) breachFirstResponse(now time.Time, out []SlaBreach) []SlaBreach {
	s := &t.Sla
	if s.FirstResponseBreachedAt == nil && due(s.FirstResponseDueAt, now) {
		s.FirstResponseBreachedAt = timePtr(now)
		out = append(out, SlaBreach{Target: SlaFirstResponse, DueAt: *s.FirstResponseDueAt})
	}
	return out
}

// breachResolution marks the resolution target as breached if it is due and the
// timer does not pause.
func (t *Ticket) breachResolution(now time.Time, out []SlaBreach) []SlaBreach {
	s := &t.Sla
	if s.ResolutionBreachedAt == nil && s.PausedAt == nil && due(s.ResolutionDueAt, now) {
		s.ResolutionBreachedAt = timePtr(now)
		out = append(out, SlaBreach{Target: SlaResolution, DueAt: *s.ResolutionDueAt})
	}
	return out
}

// CompleteFirstResponse is the effect of a reply on the first response timer
// (D4, D9). It sets the time of the first response if the ticket has a timer, has
// no first response, and is not resolved. A reply after the due time also marks
// the breach. It returns the breach, if there is one.
func (t *Ticket) CompleteFirstResponse(now time.Time) []SlaBreach {
	s := &t.Sla
	if !s.Tracked || s.FirstRespondedAt != nil || s.ResolvedAt != nil {
		return nil
	}
	var out []SlaBreach
	if s.FirstResponseBreachedAt == nil {
		out = t.breachFirstResponse(now, out)
	}
	s.FirstRespondedAt = timePtr(now)
	return out
}

// ApplyStatusChange is the effect of a status change on the timers (D5, D6, D9).
// It runs before the status of the ticket changes, with the old and the new
// status. It returns the targets that breached in the change.
func (t *Ticket) ApplyStatusChange(from, to TicketStatus, now time.Time) []SlaBreach {
	s := &t.Sla
	if !s.Tracked || s.ResolvedAt != nil || from == to {
		return nil
	}
	var out []SlaBreach
	// The end of a pause. It does not read the policy.
	if from == StatusPending && s.PausedAt != nil {
		pause := now.Sub(*s.PausedAt).Truncate(time.Second)
		if pause < 0 {
			pause = 0
		}
		s.PausedSeconds += int64(pause / time.Second)
		if s.ResolutionDueAt != nil {
			s.ResolutionDueAt = timePtr(s.ResolutionDueAt.Add(pause))
		}
		s.PausedAt = nil
	}
	switch to {
	case StatusResolved, StatusClosed:
		// The first response timer stops here if it has no first response. A
		// target that is due and not marked breaches at once.
		if s.FirstRespondedAt == nil {
			out = t.breachFirstResponse(now, out)
		}
		out = t.breachResolution(now, out)
		s.ResolvedAt = timePtr(now)
	case StatusPending:
		// A due target that is not marked yet breaches at once. It does not pause.
		before := len(out)
		out = t.breachResolution(now, out)
		if len(out) == before && s.ResolutionBreachedAt == nil {
			s.PausedAt = timePtr(now)
		}
	}
	return out
}

// ApplyPriorityChange is the effect of a priority change on the timers (D7). The
// priority of the ticket is the new priority, and p is the policy of the new
// priority. It applies to each target that is not complete, not stopped, and not
// breached. It returns the targets that breach in the change.
func (t *Ticket) ApplyPriorityChange(p SlaPolicy, now time.Time) []SlaBreach {
	s := &t.Sla
	if !s.Tracked {
		return nil
	}
	var out []SlaBreach
	if s.FirstRespondedAt == nil && s.ResolvedAt == nil && s.FirstResponseBreachedAt == nil {
		if d, ok := p.FirstResponseTarget(); ok {
			s.FirstResponseDueAt = timePtr(t.CreatedAt.Add(d))
			out = t.breachFirstResponse(now, out)
		} else {
			s.FirstResponseDueAt = nil
		}
	}
	if s.ResolvedAt == nil && s.ResolutionBreachedAt == nil {
		if d, ok := p.ResolutionTarget(); ok {
			s.ResolutionDueAt = timePtr(t.CreatedAt.Add(d).Add(time.Duration(s.PausedSeconds) * time.Second))
			out = t.breachResolution(now, out)
		} else {
			s.ResolutionDueAt = nil
		}
	}
	return out
}

// SlaTargetView is the state of one timer for the API (D15).
type SlaTargetView struct {
	DueAt       time.Time
	CompletedAt *time.Time
	StoppedAt   *time.Time
	Breached    bool
	Paused      bool
	PausedAt    *time.Time
}

// SlaView is the SLA state of a ticket for the API. A nil target has no timer.
type SlaView struct {
	FirstResponse *SlaTargetView
	Resolution    *SlaTargetView
}

// View returns the SLA state of the ticket for the API, or nil if the ticket has
// no timer (D15).
func (s SlaState) View() *SlaView {
	var v SlaView
	if s.FirstResponseDueAt != nil {
		t := &SlaTargetView{
			DueAt: *s.FirstResponseDueAt, CompletedAt: s.FirstRespondedAt, Breached: s.FirstResponseBreachedAt != nil,
		}
		if s.FirstRespondedAt == nil && s.ResolvedAt != nil {
			t.StoppedAt = s.ResolvedAt
		}
		v.FirstResponse = t
	}
	if s.ResolutionDueAt != nil {
		t := &SlaTargetView{
			DueAt: *s.ResolutionDueAt, CompletedAt: s.ResolvedAt, Breached: s.ResolutionBreachedAt != nil,
		}
		if s.PausedAt != nil {
			t.Paused, t.PausedAt = true, s.PausedAt
		}
		v.Resolution = t
	}
	if v.FirstResponse == nil && v.Resolution == nil {
		return nil
	}
	return &v
}

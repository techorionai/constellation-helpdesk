package apimap_test

import (
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
)

const (
	id       = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e10"
	customer = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e11"
)

var base = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func tp(t time.Time) *time.Time { return &t }

func ticketWith(s domain.SlaState) domain.Ticket {
	return domain.Ticket{
		ID: id, Number: 1, Subject: "S", Status: domain.StatusOpen, Priority: domain.PriorityNormal, Channel: domain.ChannelAPI,
		CustomerID: customer, CreatedAt: base, UpdatedAt: base, Sla: s,
	}
}

// U10: the API map of Ticket.sla for 5 tickets: no due times, a pause, a breach, a
// completion, and a resolve before the first reply.
func TestU10_TicketSla(t *testing.T) {
	due1, due2 := base.Add(time.Hour), base.Add(8*time.Hour)

	none, err := apimap.Ticket(ticketWith(domain.SlaState{}))
	if err != nil || none.Sla != nil {
		t.Fatalf("no due times: sla = %+v, error = %v", none.Sla, err)
	}

	pausedAt := base.Add(30 * time.Minute)
	paused, _ := apimap.Ticket(ticketWith(domain.SlaState{
		Tracked: true, FirstResponseDueAt: &due1, ResolutionDueAt: &due2, PausedAt: &pausedAt,
	}))
	r := paused.Sla.Resolution
	if r == nil || !r.Paused || r.PausedAt == nil || !r.PausedAt.Equal(pausedAt) || !r.DueAt.Equal(due2) {
		t.Fatalf("paused resolution = %+v", r)
	}
	if paused.Sla.FirstResponse.Paused || paused.Sla.FirstResponse.PausedAt != nil {
		t.Fatalf("the first response pauses: %+v", paused.Sla.FirstResponse)
	}

	breached, _ := apimap.Ticket(ticketWith(domain.SlaState{Tracked: true, FirstResponseDueAt: &due1, FirstResponseBreachedAt: tp(due1.Add(time.Second))}))
	if breached.Sla.FirstResponse == nil || !breached.Sla.FirstResponse.Breached || breached.Sla.Resolution != nil {
		t.Fatalf("breached sla = %+v", breached.Sla)
	}

	done, _ := apimap.Ticket(ticketWith(domain.SlaState{Tracked: true, FirstResponseDueAt: &due1, FirstRespondedAt: tp(base.Add(10 * time.Minute))}))
	if f := done.Sla.FirstResponse; f.CompletedAt == nil || f.StoppedAt != nil || f.Breached {
		t.Fatalf("completed first response = %+v", f)
	}

	resolvedAt := base.Add(20 * time.Minute)
	stopped, _ := apimap.Ticket(ticketWith(domain.SlaState{
		Tracked: true, FirstResponseDueAt: &due1, ResolutionDueAt: &due2, ResolvedAt: &resolvedAt,
	}))
	if f := stopped.Sla.FirstResponse; f.StoppedAt == nil || !f.StoppedAt.Equal(resolvedAt) || f.CompletedAt != nil {
		t.Fatalf("stopped first response = %+v", f)
	}
	if r := stopped.Sla.Resolution; r.CompletedAt == nil || r.StoppedAt != nil {
		t.Fatalf("completed resolution = %+v", r)
	}
}

func TestMessageAuthor(t *testing.T) {
	author := "agent-1"
	act := "agent-2"
	m, err := apimap.TicketMessage(domain.TicketMessage{
		ID: id, TicketID: customer, Kind: domain.KindAgentReply, AuthorID: &author, AuthorType: domain.AuthorAgent, ActID: &act,
		DeliveryStatus: domain.DeliveryPending, CreatedAt: base,
	})
	if err != nil || m.AuthorType == nil || string(*m.AuthorType) != "agent" || m.ActId == nil || *m.ActId != act {
		t.Fatalf("message = %+v, error = %v", m, err)
	}
	old, _ := apimap.TicketMessage(domain.TicketMessage{
		ID: id, TicketID: customer, Kind: domain.KindAgentReply, AuthorID: &author, DeliveryStatus: domain.DeliverySent, CreatedAt: base,
	})
	if old.AuthorType != nil || old.ActId != nil {
		t.Fatalf("a reply from before the release has author data: %+v", old)
	}
}

// U12 of plan 014: the API map of a customer_web message has customerId,
// senderVerified false, and an empty list of attachments. It has no
// deliveryStatus, authorId, authorType, or actId.
func TestWebFormU12_CustomerWebMessage(t *testing.T) {
	cid := customer
	verified := true // The map must not copy a value. A web message is never verified.
	m := domain.TicketMessage{
		ID: id, TicketID: id, Kind: domain.KindCustomerWeb, CustomerID: &cid, Body: "text", SenderVerified: &verified, CreatedAt: base,
	}
	got, err := apimap.TicketMessage(m)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "customer_web" || got.CustomerId == nil || got.CustomerId.String() != customer {
		t.Fatalf("message = %+v", got)
	}
	if got.SenderVerified == nil || *got.SenderVerified {
		t.Fatalf("senderVerified = %v, want false", got.SenderVerified)
	}
	if got.Attachments == nil || len(got.Attachments) != 0 {
		t.Fatalf("attachments = %v, want an empty list", got.Attachments)
	}
	if got.DeliveryStatus != nil || got.AuthorId != nil || got.AuthorType != nil || got.ActId != nil || got.FailureCode != nil {
		t.Fatalf("a customer_web message has a delivery field: %+v", got)
	}
}

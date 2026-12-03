package workers_test

import (
	"context"
	"errors"
	"testing"
	"time"

	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/workers"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

func newSLAWorker(t *testing.T, store *mock.SLA) (*workers.SLAWorker, *platformmock.OutboxWriter, *int) {
	t.Helper()
	events := &platformmock.OutboxWriter{}
	var notified int
	w, err := workers.NewSLAWorker(workers.SLADeps{
		Store: store, Tx: &platformmock.Transactor{}, Events: events, ClientID: "helpdesk",
		NotifyEvents: func() { notified++ }, PollInterval: time.Second, BatchSize: 2, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return w, events, &notified
}

// The SLA worker writes one event for each target that the claim returns, with
// the service actor and the data of the contract.
func TestSLAWorkerWritesEvents(t *testing.T) {
	due := now.Add(-time.Minute)
	var gotLimit int
	var gotNow time.Time
	store := &mock.SLA{ClaimDueFunc: func(_ context.Context, at time.Time, limit int) ([]sla.Due, error) {
		gotNow, gotLimit = at, limit
		return []sla.Due{
			{TicketID: "t1", Number: 1, Priority: domain.PriorityUrgent, Target: domain.SlaFirstResponse, DueAt: due},
			{TicketID: "t2", Number: 2, Priority: domain.PriorityLow, Target: domain.SlaResolution, DueAt: due},
		}, nil
	}}
	w, events, notified := newSLAWorker(t, store)
	n, err := w.RunOnce(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("n = %d, error = %v", n, err)
	}
	if gotLimit != 2 || !gotNow.Equal(now) {
		t.Fatalf("claim: limit = %d, now = %v", gotLimit, gotNow)
	}
	evs := events.Events()
	if len(evs) != 2 || evs[0].Type != domain.EventSlaBreached || evs[0].Subject != "tickets/t1" || evs[1].Subject != "tickets/t2" {
		t.Fatalf("events = %+v", evs)
	}
	if evs[0].Actor.ID != "helpdesk" || evs[0].Actor.Type != "service" {
		t.Fatalf("actor = %+v", evs[0].Actor)
	}
	data := evs[1].Data.(domain.SlaBreachedData)
	if data.Target != domain.SlaResolution || data.Priority != domain.PriorityLow || !data.DueAt.Equal(due) || data.Number != 2 {
		t.Fatalf("data = %+v", data)
	}
	if *notified != 1 {
		t.Fatalf("notified = %d, want 1", *notified)
	}
}

func TestSLAWorkerNothingDue(t *testing.T) {
	w, events, notified := newSLAWorker(t, &mock.SLA{})
	n, err := w.RunOnce(context.Background())
	if err != nil || n != 0 || len(events.Events()) != 0 || *notified != 0 {
		t.Fatalf("n = %d, error = %v, events = %d, notified = %d", n, err, len(events.Events()), *notified)
	}
}

func TestSLAWorkerClaimError(t *testing.T) {
	boom := errors.New("boom")
	store := &mock.SLA{ClaimDueFunc: func(context.Context, time.Time, int) ([]sla.Due, error) { return nil, boom }}
	w, events, _ := newSLAWorker(t, store)
	if _, err := w.RunOnce(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("error = %v", err)
	}
	if len(events.Events()) != 0 {
		t.Fatal("an event is written after a failed claim")
	}
}

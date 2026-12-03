package commands_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const ticketID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e10"

type ticketFixture struct {
	sla      *mock.SLA
	refusals *commands.Refusals
	repo     *mock.Tickets
	tx       *platformmock.Transactor
	events   *platformmock.OutboxWriter
	audit    *platformmock.AuditWriter
	create   *commands.CreateTicketHandler
	update   *commands.UpdateTicketHandler
}

func newTicketFixture(t *testing.T) *ticketFixture {
	t.Helper()
	f := &ticketFixture{
		repo: &mock.Tickets{}, tx: &platformmock.Transactor{},
		events: &platformmock.OutboxWriter{}, audit: &platformmock.AuditWriter{},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 123456789, time.UTC) }
	refusals, err := commands.NewRefusals(commands.RefusalsDeps{
		Tx: f.tx, Writer: f.audit, Limiter: commands.NewRefusedLimiter(60, nil), Log: log, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.sla, f.refusals = &mock.SLA{}, refusals
	deps := commands.TicketDeps{
		Repo: f.repo, SLA: f.sla, ClientID: "helpdesk", Tx: f.tx, Events: f.events, Audit: f.audit, Refusals: refusals, Log: log, Now: now,
		NewID: func() (string, error) { return ticketID, nil },
	}
	if f.create, err = commands.NewCreateTicket(deps); err != nil {
		t.Fatal(err)
	}
	if f.update, err = commands.NewUpdateTicket(deps); err != nil {
		t.Fatal(err)
	}
	return f
}

func goodTicketInput() domain.NewTicketInput {
	return domain.NewTicketInput{Subject: "Printer is broken", Description: ptr("It makes a noise."), CustomerID: customerID}
}

func TestCreateTicketSuccess(t *testing.T) {
	f := newTicketFixture(t)
	f.repo.InsertFunc = func(context.Context, domain.Ticket) (int64, error) { return 42, nil }
	got, err := f.create.Execute(context.Background(), commands.CreateTicket{Input: goodTicketInput(), Principal: agent})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != ticketID || got.Number != 42 || got.Status != domain.StatusOpen || got.Priority != domain.PriorityNormal {
		t.Fatalf("ticket = %+v", got)
	}
	evs := f.events.Events()
	if len(evs) != 1 || evs[0].Type != domain.EventTicketCreated || evs[0].Subject != "tickets/"+ticketID {
		t.Fatalf("events = %+v", evs)
	}
	data, ok := evs[0].Data.(domain.TicketCreatedData)
	if !ok || data.Number != 42 || data.CustomerID != customerID {
		t.Fatalf("event data = %+v", evs[0].Data)
	}
	entries := f.audit.Entries()
	if len(entries) != 1 || entries[0].Action != commands.ActionTicketCreate || entries[0].Result != audit.Success ||
		entries[0].Target == nil || entries[0].Target.Type != "ticket" || entries[0].Target.ID != ticketID {
		t.Fatalf("entries = %+v", entries)
	}
	text := entries[0].Summary
	for _, d := range entries[0].Details {
		text += " " + d.(string)
	}
	if strings.Contains(text, "Printer") || strings.Contains(text, "noise") {
		t.Fatalf("the audit entry has the text of the customer: %q", text)
	}
}

// U5: the create command. A foreign key violation gives 422 customer_unknown and
// an invalid entry. The unavailable store gives 503 with Retry-After.
func TestU5_CreateTicket(t *testing.T) {
	t.Run("customer unknown", func(t *testing.T) {
		f := newTicketFixture(t)
		f.repo.InsertFunc = func(context.Context, domain.Ticket) (int64, error) { return 0, tickets.ErrCustomerUnknown }
		_, err := f.create.Execute(context.Background(), commands.CreateTicket{Input: goodTicketInput(), Principal: agent})
		ve, ok := apperrors.AsValidationError(err)
		if !ok || ve.Code != "customer_unknown" || len(ve.Fields) != 1 || ve.Fields[0].Field != "/customerId" {
			t.Fatalf("error = %v", err)
		}
		if len(f.events.Events()) != 0 {
			t.Fatalf("events = %v", f.events.Events())
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Action != commands.ActionTicketCreate ||
			entries[0].Details["code"] != "customer_unknown" {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("store unavailable", func(t *testing.T) {
		f := newTicketFixture(t)
		f.repo.InsertFunc = func(context.Context, domain.Ticket) (int64, error) { return 0, tickets.ErrUnavailable }
		_, err := f.create.Execute(context.Background(), commands.CreateTicket{Input: goodTicketInput(), Principal: agent})
		pe := problem(t, err)
		if pe.Status != http.StatusServiceUnavailable || pe.RetryAfter != 5*time.Second {
			t.Fatalf("problem = %+v", pe)
		}
		if len(f.audit.Entries()) != 0 || len(f.events.Events()) != 0 {
			t.Fatalf("entries = %v, events = %v", f.audit.Entries(), f.events.Events())
		}
	})
	t.Run("validation", func(t *testing.T) {
		f := newTicketFixture(t)
		_, err := f.create.Execute(context.Background(), commands.CreateTicket{
			Input: domain.NewTicketInput{Subject: "", CustomerID: customerID}, Principal: agent,
		})
		ve, ok := apperrors.AsValidationError(err)
		if !ok || ve.Code != "validation_failed" || len(ve.Fields) != 1 {
			t.Fatalf("error = %v", err)
		}
		if len(f.repo.Inserted()) != 0 || len(f.events.Events()) != 0 {
			t.Fatal("an invalid request must not change data")
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Details["code"] != "validation_failed" {
			t.Fatalf("entries = %+v", entries)
		}
	})
}

func existingTicket() domain.Ticket {
	return domain.Ticket{
		ID: ticketID, Number: 5, Subject: "Printer", Description: ptr("Noise"), Status: domain.StatusOpen,
		Priority: domain.PriorityNormal, CustomerID: customerID,
	}
}

func TestUpdateTicket(t *testing.T) {
	pending, resolved := domain.StatusPending, domain.StatusResolved
	high := domain.PriorityHigh
	setup := func(t *testing.T) *ticketFixture {
		f := newTicketFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) { return existingTicket(), nil }
		return f
	}
	t.Run("status and priority write two events and one entry", func(t *testing.T) {
		f := setup(t)
		got, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Status: &pending, Priority: &high}, Principal: agent,
		})
		if err != nil || got.Status != domain.StatusPending || got.Priority != domain.PriorityHigh {
			t.Fatalf("ticket = %+v, error = %v", got, err)
		}
		evs := f.events.Events()
		if len(evs) != 2 || evs[0].Type != domain.EventTicketStatusChanged || evs[1].Type != domain.EventTicketUpdated {
			t.Fatalf("events = %+v", evs)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Success || entries[0].Details["from"] != "open" ||
			entries[0].Details["to"] != "pending" {
			t.Fatalf("entries = %+v", entries)
		}
		fields, _ := entries[0].Details["changedFields"].([]string)
		if len(fields) != 2 || fields[0] != "priority" || fields[1] != "status" {
			t.Fatalf("details = %v", entries[0].Details)
		}
	})
	t.Run("priority only writes the updated event", func(t *testing.T) {
		f := setup(t)
		if _, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Priority: &high}, Principal: agent,
		}); err != nil {
			t.Fatal(err)
		}
		evs := f.events.Events()
		if len(evs) != 1 || evs[0].Type != domain.EventTicketUpdated {
			t.Fatalf("events = %+v", evs)
		}
		if _, hasFrom := f.audit.Entries()[0].Details["from"]; hasFrom {
			t.Fatal("an update with no status change has no from")
		}
	})
	t.Run("no real change", func(t *testing.T) {
		f := setup(t)
		open := domain.StatusOpen
		got, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Subject: ptr("Printer"), Status: &open}, Principal: agent,
		})
		if err != nil || got.ID != ticketID {
			t.Fatalf("ticket = %+v, error = %v", got, err)
		}
		if len(f.events.Events()) != 0 || len(f.audit.Entries()) != 0 || len(f.repo.Updated()) != 0 {
			t.Fatal("an update with no change must write nothing")
		}
	})
	t.Run("empty body", func(t *testing.T) {
		f := setup(t)
		_, err := f.update.Execute(context.Background(), commands.UpdateTicket{ID: ticketID, Principal: agent})
		if pe := problem(t, err); pe.Status != http.StatusBadRequest || pe.Code != "empty_update" {
			t.Fatalf("problem = %+v", pe)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Target == nil || entries[0].Target.ID != ticketID {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("unknown ticket", func(t *testing.T) {
		f := newTicketFixture(t)
		_, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Status: &resolved}, Principal: agent,
		})
		if pe := problem(t, err); pe.Status != http.StatusNotFound || pe.Code != "ticket_not_found" {
			t.Fatalf("problem = %+v", pe)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Action != commands.ActionTicketUpdate ||
			entries[0].Target == nil || entries[0].Target.ID != ticketID {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("bad status", func(t *testing.T) {
		f := setup(t)
		done := domain.TicketStatus("done")
		_, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Status: &done}, Principal: agent,
		})
		if ve, ok := apperrors.AsValidationError(err); !ok || len(ve.Fields) != 1 || ve.Fields[0].Field != "/status" {
			t.Fatalf("error = %v", err)
		}
		if len(f.repo.Updated()) != 0 {
			t.Fatal("an invalid request must not change data")
		}
	})
	t.Run("store unavailable", func(t *testing.T) {
		f := setup(t)
		f.repo.UpdateFunc = func(context.Context, domain.Ticket) error { return tickets.ErrUnavailable }
		_, err := f.update.Execute(context.Background(), commands.UpdateTicket{
			ID: ticketID, Input: domain.UpdateTicketInput{Status: &resolved}, Principal: agent,
		})
		if pe := problem(t, err); pe.Status != http.StatusServiceUnavailable || pe.RetryAfter != 5*time.Second {
			t.Fatalf("problem = %+v", pe)
		}
		if len(f.events.Events()) != 0 || f.tx.CommitCalls() != 0 {
			t.Fatalf("events = %v, commits = %d", f.events.Events(), f.tx.CommitCalls())
		}
	})
}

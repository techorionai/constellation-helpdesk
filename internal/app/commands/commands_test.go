package commands_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/outbox"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const customerID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"

var agent = auth.Principal{ID: "agent-1", Type: auth.PrincipalService}

type fixture struct {
	repo    *mock.Customers
	tx      *platformmock.Transactor
	events  *platformmock.OutboxWriter
	audit   *platformmock.AuditWriter
	notify  int
	create  *commands.CreateCustomerHandler
	update  *commands.UpdateCustomerHandler
	limiter *commands.RefusedLimiter
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		repo: &mock.Customers{}, tx: &platformmock.Transactor{},
		events: &platformmock.OutboxWriter{}, audit: &platformmock.AuditWriter{},
		limiter: commands.NewRefusedLimiter(60, nil),
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 123456789, time.UTC) }
	refusals, err := commands.NewRefusals(commands.RefusalsDeps{
		Tx: f.tx, Writer: f.audit, Limiter: f.limiter, NotifyAudit: func() { f.notify++ }, Log: log, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	deps := commands.Deps{
		Repo: f.repo, Tx: f.tx, Events: f.events, Audit: f.audit, Refusals: refusals,
		NotifyEvents: func() { f.notify++ }, NotifyAudit: func() { f.notify++ }, Log: log, Now: now,
		NewID: func() (string, error) { return customerID, nil },
	}
	if f.create, err = commands.NewCreateCustomer(deps); err != nil {
		t.Fatal(err)
	}
	if f.update, err = commands.NewUpdateCustomer(deps); err != nil {
		t.Fatal(err)
	}
	return f
}

func ptr(s string) *string { return &s }

func problem(t *testing.T, err error) *apperrors.ProblemError {
	t.Helper()
	pe, ok := apperrors.AsProblem(err)
	if !ok {
		t.Fatalf("error = %v, want a Problem error", err)
	}
	return pe
}

func goodInput() domain.NewCustomerInput {
	return domain.NewCustomerInput{Name: "Ada Lovelace", Email: "Ada@Example.com", Phone: ptr("123")}
}

func TestCreateSuccess(t *testing.T) {
	f := newFixture(t)
	c, err := f.create.Execute(context.Background(), commands.CreateCustomer{Input: goodInput(), Principal: agent})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != customerID || c.Email != "Ada@Example.com" || c.CreatedAt.Nanosecond()%1000 != 0 {
		t.Fatalf("customer = %+v", c)
	}
	evs := f.events.Events()
	if len(evs) != 1 || evs[0].Type != domain.EventCustomerCreated || evs[0].Subject != "customers/"+customerID ||
		evs[0].Actor != outbox.ActorFromPrincipal(agent) {
		t.Fatalf("events = %+v", evs)
	}
	entries := f.audit.Entries()
	if len(entries) != 1 || entries[0].Action != commands.ActionCustomerCreate || entries[0].Result != audit.Success ||
		entries[0].Target == nil || entries[0].Target.ID != customerID {
		t.Fatalf("entries = %+v", entries)
	}
	if f.tx.CommitCalls() != 1 || f.notify != 2 {
		t.Fatalf("commits = %d, notifications = %d", f.tx.CommitCalls(), f.notify)
	}
	text := entries[0].Summary
	for _, d := range entries[0].Details {
		text += " " + d.(string)
	}
	if strings.Contains(text, "Ada") || strings.Contains(text, "example") {
		t.Fatalf("the audit entry has personal data: %q", text)
	}
}

// U4: the create command. A unique violation gives a 409 error and an invalid
// entry. The unavailable store gives a 503 error. An error of the audit writer
// gives a 500 error and a rollback.
func TestU4_Create(t *testing.T) {
	t.Run("email taken", func(t *testing.T) {
		f := newFixture(t)
		f.repo.InsertFunc = func(context.Context, domain.Customer) error { return customers.ErrEmailTaken }
		_, err := f.create.Execute(context.Background(), commands.CreateCustomer{Input: goodInput(), Principal: agent})
		pe := problem(t, err)
		if pe.Status != http.StatusConflict || pe.Code != "customer_email_taken" {
			t.Fatalf("problem = %+v", pe)
		}
		if len(f.events.Events()) != 0 || f.tx.CommitCalls() != 1 {
			// The one commit is the transaction of the invalid entry.
			t.Fatalf("events = %v, commits = %d", f.events.Events(), f.tx.CommitCalls())
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Action != commands.ActionCustomerCreate ||
			entries[0].Details["code"] != "customer_email_taken" || entries[0].Target != nil {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("store unavailable", func(t *testing.T) {
		f := newFixture(t)
		f.repo.InsertFunc = func(context.Context, domain.Customer) error { return customers.ErrUnavailable }
		_, err := f.create.Execute(context.Background(), commands.CreateCustomer{Input: goodInput(), Principal: agent})
		pe := problem(t, err)
		if pe.Status != http.StatusServiceUnavailable || pe.RetryAfter != 5*time.Second {
			t.Fatalf("problem = %+v", pe)
		}
		if len(f.audit.Entries()) != 0 || len(f.events.Events()) != 0 {
			t.Fatalf("entries = %v, events = %v", f.audit.Entries(), f.events.Events())
		}
	})
	t.Run("audit writer error", func(t *testing.T) {
		f := newFixture(t)
		f.audit.WriteFunc = func(context.Context, ...audit.Entry) error { return audit.ErrInvalidDetails }
		_, err := f.create.Execute(context.Background(), commands.CreateCustomer{Input: goodInput(), Principal: agent})
		if err == nil {
			t.Fatal("no error")
		}
		if _, isProblem := apperrors.AsProblem(err); isProblem {
			t.Fatalf("error = %v, want a plain error that the server maps to 500", err)
		}
		if !strings.Contains(err.Error(), "audit.ErrInvalidDetails") {
			t.Fatalf("error = %v", err)
		}
		if f.tx.CommitCalls() != 0 || f.notify != 0 {
			t.Fatalf("a failed change must not commit: commits = %d, notifications = %d", f.tx.CommitCalls(), f.notify)
		}
	})
	t.Run("event writer error", func(t *testing.T) {
		f := newFixture(t)
		f.events.WriteFunc = func(context.Context, ...outbox.Event) error { return outbox.ErrUnknownEventType }
		_, err := f.create.Execute(context.Background(), commands.CreateCustomer{Input: goodInput(), Principal: agent})
		if err == nil || !strings.Contains(err.Error(), "outbox.ErrUnknownEventType") || f.tx.CommitCalls() != 0 {
			t.Fatalf("error = %v, commits = %d", err, f.tx.CommitCalls())
		}
	})
	t.Run("database error of a writer", func(t *testing.T) {
		f := newFixture(t)
		f.audit.WriteFunc = func(context.Context, ...audit.Entry) error { return errors.New("connection reset") }
		_, err := f.create.Execute(context.Background(), commands.CreateCustomer{Input: goodInput(), Principal: agent})
		if pe := problem(t, err); pe.Status != http.StatusServiceUnavailable {
			t.Fatalf("problem = %+v", pe)
		}
	})
	t.Run("validation", func(t *testing.T) {
		f := newFixture(t)
		_, err := f.create.Execute(context.Background(), commands.CreateCustomer{
			Input: domain.NewCustomerInput{Name: "", Email: "x"}, Principal: agent,
		})
		ve, ok := apperrors.AsValidationError(err)
		if !ok || ve.Code != "validation_failed" || len(ve.Fields) != 2 {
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

func existing() domain.Customer {
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	return domain.Customer{ID: customerID, Name: "Ada", Email: "ada@example.com", Phone: ptr("1"), CreatedAt: now, UpdatedAt: now}
}

func TestUpdate(t *testing.T) {
	t.Run("a real change", func(t *testing.T) {
		f := newFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Customer, error) { return existing(), nil }
		c, err := f.update.Execute(context.Background(), commands.UpdateCustomer{
			ID: customerID, Input: domain.UpdateCustomerInput{Phone: ptr("2")}, Principal: agent,
		})
		if err != nil {
			t.Fatal(err)
		}
		if *c.Phone != "2" || !c.UpdatedAt.After(existing().UpdatedAt) {
			t.Fatalf("customer = %+v", c)
		}
		evs := f.events.Events()
		data, ok := evs[0].Data.(domain.CustomerUpdatedData)
		if len(evs) != 1 || evs[0].Type != domain.EventCustomerUpdated || !ok || len(data.ChangedFields) != 1 || data.ChangedFields[0] != "phone" {
			t.Fatalf("events = %+v", evs)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Action != commands.ActionCustomerUpdate || entries[0].Result != audit.Success {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("no real change", func(t *testing.T) {
		f := newFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Customer, error) { return existing(), nil }
		c, err := f.update.Execute(context.Background(), commands.UpdateCustomer{
			ID: customerID, Input: domain.UpdateCustomerInput{Phone: ptr("1"), Name: ptr("Ada")}, Principal: agent,
		})
		if err != nil || c.UpdatedAt != existing().UpdatedAt {
			t.Fatalf("customer = %+v, error = %v", c, err)
		}
		if len(f.events.Events()) != 0 || len(f.audit.Entries()) != 0 || len(f.repo.Updated()) != 0 {
			t.Fatal("an update with no change writes no event, no entry, and no row")
		}
	})
	t.Run("empty body", func(t *testing.T) {
		f := newFixture(t)
		_, err := f.update.Execute(context.Background(), commands.UpdateCustomer{ID: customerID, Principal: agent})
		if pe := problem(t, err); pe.Status != http.StatusBadRequest || pe.Code != "empty_update" {
			t.Fatalf("problem = %+v", pe)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Target == nil || entries[0].Target.ID != customerID {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("not found", func(t *testing.T) {
		f := newFixture(t)
		_, err := f.update.Execute(context.Background(), commands.UpdateCustomer{
			ID: customerID, Input: domain.UpdateCustomerInput{Name: ptr("B")}, Principal: agent,
		})
		if pe := problem(t, err); pe.Status != http.StatusNotFound || pe.Code != "customer_not_found" {
			t.Fatalf("problem = %+v", pe)
		}
		entries := f.audit.Entries()
		if len(entries) != 1 || entries[0].Result != audit.Invalid || entries[0].Target.ID != customerID {
			t.Fatalf("entries = %+v", entries)
		}
	})
	t.Run("email taken", func(t *testing.T) {
		f := newFixture(t)
		f.repo.GetForUpdateFunc = func(context.Context, string) (domain.Customer, error) { return existing(), nil }
		f.repo.UpdateFunc = func(context.Context, domain.Customer) error { return customers.ErrEmailTaken }
		_, err := f.update.Execute(context.Background(), commands.UpdateCustomer{
			ID: customerID, Input: domain.UpdateCustomerInput{Email: ptr("b@example.com")}, Principal: agent,
		})
		if pe := problem(t, err); pe.Status != http.StatusConflict || pe.Code != "customer_email_taken" {
			t.Fatalf("problem = %+v", pe)
		}
		if len(f.events.Events()) != 0 {
			t.Fatal("a refused update writes no event")
		}
	})
}

// The limit of the refused entries for each principal. The 61st refused request
// in a minute writes no entry.
func TestRefusedLimit(t *testing.T) {
	f := newFixture(t)
	for range 61 {
		_, _ = f.create.Execute(context.Background(), commands.CreateCustomer{Input: domain.NewCustomerInput{}, Principal: agent})
	}
	if n := len(f.audit.Entries()); n != 60 {
		t.Fatalf("entries = %d, want 60", n)
	}
	// Another principal has its own limit.
	_, _ = f.create.Execute(context.Background(), commands.CreateCustomer{
		Input: domain.NewCustomerInput{}, Principal: auth.Principal{ID: "agent-2", Type: auth.PrincipalService},
	})
	if n := len(f.audit.Entries()); n != 61 {
		t.Fatalf("entries = %d, want 61", n)
	}
}

func TestRefusedLimiterWindow(t *testing.T) {
	now := time.Unix(1000, 0)
	l := commands.NewRefusedLimiter(2, func() time.Time { return now })
	first, second, third := l.Allow("a"), l.Allow("a"), l.Allow("a")
	if !first || !second || third {
		t.Fatal("the limit is 2 in one window")
	}
	now = now.Add(commands.RefusedWindow)
	if !l.Allow("a") {
		t.Fatal("a new window gives new entries")
	}
}

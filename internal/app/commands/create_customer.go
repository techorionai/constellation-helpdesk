package commands

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/outbox"
	"github.com/techorionai/constellation-platform-go/transaction"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

// Deps are the dependencies of the customer commands.
type Deps struct {
	Repo customers.Repository
	// Tx runs a change in a transaction.
	Tx transaction.Transactor
	// Events writes the events in the transaction of the context.
	Events outbox.Writer
	// Audit writes the audit entries in the transaction of the context.
	Audit audit.Writer
	// Refusals writes the audit entries of refused requests. It is required.
	Refusals *Refusals
	// NotifyEvents tells the event relay that a new event exists. NotifyAudit
	// tells the audit relay that a new entry exists. They run after the commit.
	// They can be nil.
	NotifyEvents func()
	NotifyAudit  func()
	// Log is the logger. A nil value means slog.Default.
	Log *slog.Logger
	// Now is the clock. A nil value means time.Now.
	Now func() time.Time
	// NewID makes the ID of a customer. A nil value makes a UUIDv7.
	NewID func() (string, error)
}

func (d *Deps) check() error {
	if d.Repo == nil || d.Tx == nil || d.Events == nil || d.Audit == nil || d.Refusals == nil {
		return errors.New("make the customer command: the repository, the transactor, the event writer, the audit writer, and the refusals writer are required")
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.NotifyEvents == nil {
		d.NotifyEvents = func() {}
	}
	if d.NotifyAudit == nil {
		d.NotifyAudit = func() {}
	}
	if d.NewID == nil {
		d.NewID = newID
	}
	return nil
}

func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// timestamp returns the time that the database keeps: UTC with a precision of
// microseconds.
func timestamp(now func() time.Time) time.Time { return now().UTC().Truncate(time.Microsecond) }

// validationError makes the 422 error of the field errors.
func validationError(errs []domain.FieldError) *apperrors.ValidationError {
	fields := make([]apperrors.FieldError, 0, len(errs))
	for _, e := range errs {
		fields = append(fields, apperrors.FieldError{Field: e.Field, Code: e.Code, Message: e.Message})
	}
	return &apperrors.ValidationError{Code: domain.CodeValidationFailed, Fields: fields}
}

// CreateCustomer is the command that creates a customer.
type CreateCustomer struct {
	Input domain.NewCustomerInput
	// Principal is the caller.
	Principal auth.Principal
}

// CreateCustomerHandler runs CreateCustomer.
type CreateCustomerHandler struct {
	d       Deps
	created metric.Int64Counter
}

// NewCreateCustomer makes the handler.
func NewCreateCustomer(d Deps) (*CreateCustomerHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	created, err := otel.Meter("helpdesk").Int64Counter("constellation.helpdesk.customers.created",
		metric.WithUnit("{customer}"),
		metric.WithDescription("Customers that the service created."))
	if err != nil {
		return nil, fmt.Errorf("make the customer counter: %w", err)
	}
	return &CreateCustomerHandler{d: d, created: created}, nil
}

// Execute checks the input, then stores the customer, the event, and the audit
// entry in one transaction.
func (h *CreateCustomerHandler) Execute(ctx context.Context, cmd CreateCustomer) (domain.Customer, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionCustomerCreate, Result: audit.Invalid, Code: code, Summary: "Customer create refused",
		})
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Customer{}, validationError(errs)
	}
	id, err := h.d.NewID()
	if err != nil {
		return domain.Customer{}, fmt.Errorf("make the customer ID: %w", err)
	}
	now := timestamp(h.d.Now)
	c := domain.Customer{
		ID: id, Name: cmd.Input.Name, Email: cmd.Input.Email, Phone: cmd.Input.Phone, CreatedAt: now, UpdatedAt: now,
	}
	err = h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := h.d.Repo.Insert(ctx, c); err != nil {
			return err
		}
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventCustomerCreated,
			Subject: domain.CustomerSubject(c.ID),
			Data:    domain.CustomerCreatedData{CustomerID: c.ID},
			Actor:   outbox.ActorFromPrincipal(cmd.Principal),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionCustomerCreate,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetCustomer, ID: c.ID},
			Summary: "Customer created",
			Details: withChannel(ctx, nil),
			Time:    now,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
		})
		return nil
	}, transaction.Name("create_customer"))
	switch {
	case errors.Is(err, customers.ErrEmailTaken):
		refuse(CodeCustomerEmailTaken)
		return domain.Customer{}, apperrors.NewConflict(CodeCustomerEmailTaken, "Another customer has this email address.")
	case err != nil:
		return domain.Customer{}, failure(ctx, h.d, err)
	}
	h.created.Add(context.WithoutCancel(ctx), 1)
	return c, nil
}

// failure maps the error of the transaction of a change. A database error gives
// 503. A rule error of a writer gives a plain error that the server maps to 500
// internal_error.
func failure(ctx context.Context, d Deps, err error) error {
	if mapped := writeFailure(ctx, d.Log, err); mapped != nil {
		return mapped
	}
	if errors.Is(err, customers.ErrUnavailable) || d.Repo.Unavailable(err) {
		return apperrors.NewUnavailable()
	}
	return fmt.Errorf("customer change: %w", err)
}

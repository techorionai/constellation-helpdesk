package commands

import (
	"context"
	"errors"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	"github.com/techorionai/constellation-platform-go/outbox"
	"github.com/techorionai/constellation-platform-go/transaction"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

// UpdateCustomer is the command that changes a customer.
type UpdateCustomer struct {
	// ID is the ID of the customer, in lower case text form.
	ID    string
	Input domain.UpdateCustomerInput
	// Principal is the caller.
	Principal auth.Principal
}

// UpdateCustomerHandler runs UpdateCustomer.
type UpdateCustomerHandler struct{ d Deps }

// NewUpdateCustomer makes the handler.
func NewUpdateCustomer(d Deps) (*UpdateCustomerHandler, error) {
	if err := d.check(); err != nil {
		return nil, err
	}
	return &UpdateCustomerHandler{d: d}, nil
}

// Execute checks the input, then changes the customer, writes the event, and
// writes the audit entry in one transaction. An update with no real change
// writes no event and no audit entry.
func (h *UpdateCustomerHandler) Execute(ctx context.Context, cmd UpdateCustomer) (domain.Customer, error) {
	refuse := func(code string) {
		h.d.Refusals.Write(ctx, cmd.Principal, Refused{
			Action: ActionCustomerUpdate, Result: audit.Invalid, TargetType: TargetCustomer, TargetID: cmd.ID,
			Code: code, Summary: "Customer update refused",
		})
	}
	if cmd.Input.Empty() {
		refuse(CodeEmptyUpdate)
		return domain.Customer{}, apperrors.NewBadRequest(CodeEmptyUpdate, "The request has no field to change.")
	}
	if errs := cmd.Input.Validate(); len(errs) > 0 {
		refuse(domain.CodeValidationFailed)
		return domain.Customer{}, validationError(errs)
	}
	var result domain.Customer
	err := h.d.Tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := h.d.Repo.GetForUpdate(ctx, cmd.ID)
		if err != nil {
			return err
		}
		changed := domain.ChangedFields(current, cmd.Input)
		if len(changed) == 0 {
			result = current
			return nil
		}
		updated := current.Apply(cmd.Input)
		updated.UpdatedAt = timestamp(h.d.Now)
		if err := h.d.Repo.Update(ctx, updated); err != nil {
			return err
		}
		if err := h.d.Events.Write(ctx, outbox.Event{
			Type:    domain.EventCustomerUpdated,
			Subject: domain.CustomerSubject(updated.ID),
			Data:    domain.CustomerUpdatedData{CustomerID: updated.ID, ChangedFields: changed},
			Actor:   outbox.ActorFromPrincipal(cmd.Principal),
		}); err != nil {
			return &writeError{what: "event", err: err}
		}
		if err := h.d.Audit.Write(ctx, audit.Entry{
			Action:  ActionCustomerUpdate,
			Result:  audit.Success,
			Target:  &audit.Target{Type: TargetCustomer, ID: updated.ID},
			Summary: "Customer updated",
			Details: withChannel(ctx, map[string]any{"changedFields": changed}),
			Time:    updated.UpdatedAt,
		}); err != nil {
			return &writeError{what: "audit entry", err: err}
		}
		h.d.Tx.AfterCommit(ctx, func(context.Context) {
			h.d.NotifyEvents()
			h.d.NotifyAudit()
		})
		result = updated
		return nil
	}, transaction.Name("update_customer"))
	switch {
	case errors.Is(err, customers.ErrNotFound):
		refuse(CodeCustomerNotFound)
		return domain.Customer{}, apperrors.NewNotFound(CodeCustomerNotFound, "The customer does not exist.")
	case errors.Is(err, customers.ErrEmailTaken):
		refuse(CodeCustomerEmailTaken)
		return domain.Customer{}, apperrors.NewConflict(CodeCustomerEmailTaken, "Another customer has this email address.")
	case err != nil:
		return domain.Customer{}, failure(ctx, h.d, err)
	}
	return result, nil
}

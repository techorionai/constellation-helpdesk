// Package queries holds the use cases that read the helpdesk data.
package queries

import (
	"context"
	"errors"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
)

// Page limits. They are the limits of CursorPageParams in the contract.
const (
	DefaultPageSize = 50
	MaxPageSize     = 200
	// MaxPageTokenLength is the largest length of a page token.
	MaxPageTokenLength = 1024
)

// Codes of the Problem of a query.
const (
	CodeCustomerNotFound = "customer_not_found"
	CodeInvalidParameter = "invalid_parameter"
	CodeInvalidPageToken = "invalid_page_token"
	CodeInvalidRequest   = "invalid_request"
)

// mapStoreError maps an error of the store.
func mapStoreError(err error) error {
	if errors.Is(err, customers.ErrUnavailable) {
		return apperrors.NewUnavailable()
	}
	return err
}

func customerNotFound() error {
	return apperrors.NewNotFound(CodeCustomerNotFound, "The customer does not exist.")
}

// GetCustomer reads one customer.
type GetCustomer struct {
	// ID is the ID of the customer, in lower case text form.
	ID string
}

// GetCustomerHandler runs GetCustomer.
type GetCustomerHandler struct{ repo customers.Repository }

// NewGetCustomer makes the handler.
func NewGetCustomer(repo customers.Repository) *GetCustomerHandler {
	return &GetCustomerHandler{repo: repo}
}

// Execute returns the customer, or a 404 error.
func (h *GetCustomerHandler) Execute(ctx context.Context, q GetCustomer) (domain.Customer, error) {
	c, err := h.repo.Get(ctx, q.ID)
	switch {
	case errors.Is(err, customers.ErrNotFound):
		return domain.Customer{}, customerNotFound()
	case err != nil:
		return domain.Customer{}, mapStoreError(err)
	}
	return c, nil
}

// LookupCustomer finds the customer with an email address. The match is exact
// and has no case.
type LookupCustomer struct {
	Email string
}

// LookupCustomerHandler runs LookupCustomer.
type LookupCustomerHandler struct{ repo customers.Repository }

// NewLookupCustomer makes the handler.
func NewLookupCustomer(repo customers.Repository) *LookupCustomerHandler {
	return &LookupCustomerHandler{repo: repo}
}

// Execute returns the customer, a 400 error with the code invalid_request for
// an email that is not a plain address, or a 404 error. The error has no value of
// the request.
func (h *LookupCustomerHandler) Execute(ctx context.Context, q LookupCustomer) (domain.Customer, error) {
	key, errs := domain.LookupKey(q.Email)
	if len(errs) > 0 {
		return domain.Customer{}, apperrors.NewBadRequest(CodeInvalidRequest, "The request is not valid.")
	}
	c, err := h.repo.FindByEmail(ctx, key)
	switch {
	case errors.Is(err, customers.ErrNotFound):
		return domain.Customer{}, customerNotFound()
	case err != nil:
		return domain.Customer{}, mapStoreError(err)
	}
	return c, nil
}

// ListCustomers reads a page of customers, newest first.
type ListCustomers struct {
	// PageSize is nil for the default size.
	PageSize *int
	// PageToken is the token of the previous page, or empty.
	PageToken string
}

// ListCustomersResult is a page of customers. NextPageToken is empty on the
// last page.
type ListCustomersResult struct {
	Items         []domain.Customer
	NextPageToken string
}

// ListCustomersHandler runs ListCustomers.
type ListCustomersHandler struct{ repo customers.Repository }

// NewListCustomers makes the handler.
func NewListCustomers(repo customers.Repository) *ListCustomersHandler {
	return &ListCustomersHandler{repo: repo}
}

// Execute returns a page. A page size out of range gives a 400 error with the
// code invalid_parameter. A token that is not valid gives a 400 error with the
// code invalid_page_token.
func (h *ListCustomersHandler) Execute(ctx context.Context, q ListCustomers) (ListCustomersResult, error) {
	size := DefaultPageSize
	if q.PageSize != nil {
		size = *q.PageSize
	}
	if size < 1 || size > MaxPageSize {
		return ListCustomersResult{}, apperrors.NewBadRequest(CodeInvalidParameter, "The pageSize is not valid.")
	}
	var after *customers.Cursor
	if q.PageToken != "" {
		if len(q.PageToken) > MaxPageTokenLength {
			return ListCustomersResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		c, err := decodePageToken(OpCustomersList, q.PageToken)
		if err != nil {
			return ListCustomersResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		after = &c
	}
	items, err := h.repo.List(ctx, after, size+1)
	if err != nil {
		return ListCustomersResult{}, mapStoreError(err)
	}
	res := ListCustomersResult{Items: items}
	if len(items) > size {
		res.Items = items[:size]
		last := res.Items[size-1]
		res.NextPageToken = EncodePageToken(OpCustomersList, customers.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return res, nil
}

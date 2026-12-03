package queries

import (
	"context"
	"errors"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
)

// ListSlaPolicies reads the 4 SLA policies.
type ListSlaPolicies struct{}

// ListSlaPoliciesHandler runs ListSlaPolicies.
type ListSlaPoliciesHandler struct{ store sla.Store }

// NewListSlaPolicies makes the handler.
func NewListSlaPolicies(store sla.Store) *ListSlaPoliciesHandler {
	return &ListSlaPoliciesHandler{store: store}
}

// Execute returns the policies in the order urgent, high, normal, low.
func (h *ListSlaPoliciesHandler) Execute(ctx context.Context, _ ListSlaPolicies) ([]domain.SlaPolicy, error) {
	items, err := h.store.List(ctx)
	if err != nil {
		if errors.Is(err, sla.ErrUnavailable) {
			return nil, apperrors.NewUnavailable()
		}
		return nil, err
	}
	return items, nil
}

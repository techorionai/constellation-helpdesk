package queries

import (
	"context"
	"errors"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// Page limits of the list of the messages of a ticket. They are the limits of
// TicketMessagePageParams in the contract. A text can have 262144 characters,
// so the page is small.
const (
	DefaultMessagePageSize = 20
	MaxMessagePageSize     = 50
)

// ListTicketMessages reads a page of the messages of a ticket, oldest first.
type ListTicketMessages struct {
	// TicketID is the ID of the ticket, in lower case text form.
	TicketID string
	// PageSize is nil for the default size.
	PageSize *int
	// PageToken is the token of the previous page, or empty.
	PageToken string
}

// ListTicketMessagesResult is a page of messages. NextPageToken is empty on the
// last page.
type ListTicketMessagesResult struct {
	Items         []domain.TicketMessage
	NextPageToken string
}

// ListTicketMessagesHandler runs ListTicketMessages.
type ListTicketMessagesHandler struct {
	tickets  tickets.Repository
	messages messages.Repository
}

// NewListTicketMessages makes the handler.
func NewListTicketMessages(t tickets.Repository, m messages.Repository) *ListTicketMessagesHandler {
	return &ListTicketMessagesHandler{tickets: t, messages: m}
}

// Execute returns a page. A page size out of range gives a 400 error with the
// code invalid_parameter. A token that is not valid, that is for another
// operation or another ticket gives a 400 error with the code
// invalid_page_token. An unknown ticket gives a 404 error.
func (h *ListTicketMessagesHandler) Execute(ctx context.Context, q ListTicketMessages) (ListTicketMessagesResult, error) {
	size := DefaultMessagePageSize
	if q.PageSize != nil {
		size = *q.PageSize
	}
	if size < 1 || size > MaxMessagePageSize {
		return ListTicketMessagesResult{}, apperrors.NewBadRequest(CodeInvalidParameter, "The pageSize is not valid.")
	}
	var after *messages.Cursor
	if q.PageToken != "" {
		if len(q.PageToken) > MaxPageTokenLength {
			return ListTicketMessagesResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		c, err := decodeMessagePageToken(q.TicketID, q.PageToken)
		if err != nil {
			return ListTicketMessagesResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		after = &c
	}
	if _, err := h.tickets.Get(ctx, q.TicketID); err != nil {
		if errors.Is(err, tickets.ErrNotFound) {
			return ListTicketMessagesResult{}, ticketNotFound()
		}
		return ListTicketMessagesResult{}, h.mapError(err)
	}
	items, err := h.messages.List(ctx, q.TicketID, after, size+1)
	if err != nil {
		return ListTicketMessagesResult{}, h.mapError(err)
	}
	res := ListTicketMessagesResult{Items: items}
	if len(items) > size {
		res.Items = items[:size]
		last := res.Items[size-1]
		res.NextPageToken = encodeMessagePageToken(q.TicketID, messages.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return res, nil
}

func (h *ListTicketMessagesHandler) mapError(err error) error {
	if errors.Is(err, tickets.ErrUnavailable) || errors.Is(err, messages.ErrUnavailable) {
		return apperrors.NewUnavailable()
	}
	return err
}

package queries

import (
	"context"
	"errors"

	"github.com/techorionai/constellation-platform-go/auth"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// CodeTicketNotFound is the code of the 404 Problem of an unknown ticket.
const CodeTicketNotFound = "ticket_not_found"

func mapTicketStoreError(err error) error {
	if errors.Is(err, tickets.ErrUnavailable) {
		return apperrors.NewUnavailable()
	}
	return err
}

func ticketNotFound() error {
	return apperrors.NewNotFound(CodeTicketNotFound, "The ticket does not exist.")
}

// GetTicket reads one ticket.
type GetTicket struct {
	// ID is the ID of the ticket, in lower case text form.
	ID string
}

// GetTicketHandler runs GetTicket.
type GetTicketHandler struct{ repo tickets.Repository }

// NewGetTicket makes the handler.
func NewGetTicket(repo tickets.Repository) *GetTicketHandler { return &GetTicketHandler{repo: repo} }

// Execute returns the ticket, or a 404 error.
func (h *GetTicketHandler) Execute(ctx context.Context, q GetTicket) (domain.Ticket, error) {
	t, err := h.repo.Get(ctx, q.ID)
	switch {
	case errors.Is(err, tickets.ErrNotFound):
		return domain.Ticket{}, ticketNotFound()
	case err != nil:
		return domain.Ticket{}, mapTicketStoreError(err)
	}
	return t, nil
}

// ListTickets reads a page of tickets, newest first.
type ListTickets struct {
	// PageSize is nil for the default size.
	PageSize *int
	// PageToken is the token of the previous page, or empty.
	PageToken string
	// Status, Priority, and CustomerID are the filters. A nil value is no
	// filter. They combine with AND.
	Status     *string
	Priority   *string
	CustomerID *string
	// SlaBreached is the filter slaBreached. A nil value is no filter.
	SlaBreached *bool
	// TeamID is the filter teamId. A nil value is no filter.
	TeamID *string
	// AssigneeID is the filter assigneeId: me, none, or a UUID. A nil value is no
	// filter.
	AssigneeID *string
	// Principal is the caller. It gives the value of the filter me.
	Principal auth.Principal
}

// ListTicketsResult is a page of tickets. NextPageToken is empty on the last
// page.
type ListTicketsResult struct {
	Items         []domain.Ticket
	NextPageToken string
}

// ListTicketsHandler runs ListTickets.
type ListTicketsHandler struct{ repo tickets.Repository }

// NewListTickets makes the handler.
func NewListTickets(repo tickets.Repository) *ListTicketsHandler {
	return &ListTicketsHandler{repo: repo}
}

// Execute returns a page. A filter value or a page size that is not valid gives
// a 400 error with the code invalid_parameter. A token that is not valid, that
// is for another operation, or that has other filters gives a 400 error with the
// code invalid_page_token. The errors have no value of the request.
func (h *ListTicketsHandler) Execute(ctx context.Context, q ListTickets) (ListTicketsResult, error) {
	invalidParameter := func(detail string) error { return apperrors.NewBadRequest(CodeInvalidParameter, detail) }
	var f tickets.Filter
	if q.Status != nil {
		f.Status = domain.TicketStatus(*q.Status)
		if !f.Status.Valid() {
			return ListTicketsResult{}, invalidParameter("The status is not valid.")
		}
	}
	if q.Priority != nil {
		f.Priority = domain.TicketPriority(*q.Priority)
		if !f.Priority.Valid() {
			return ListTicketsResult{}, invalidParameter("The priority is not valid.")
		}
	}
	if q.CustomerID != nil {
		if !validUUID(*q.CustomerID) {
			return ListTicketsResult{}, invalidParameter("The customerId is not valid.")
		}
		f.CustomerID = *q.CustomerID
	}
	f.SlaBreached = q.SlaBreached
	assignee := ""
	noResult := false
	if q.TeamID != nil {
		if !validUUID(*q.TeamID) {
			return ListTicketsResult{}, invalidParameter("The teamId is not valid.")
		}
		f.TeamID = *q.TeamID
	}
	if q.AssigneeID != nil {
		assignee = *q.AssigneeID
		switch {
		case assignee == "none":
			f.Unassigned = true
		case assignee == domain.AssigneeMe:
			// A principal ID that is not a UUID, for example a service client ID,
			// owns no ticket.
			f.AssigneeID = q.Principal.ID
			noResult = !validUUID(f.AssigneeID)
		case validUUID(assignee):
			f.AssigneeID = assignee
		default:
			return ListTicketsResult{}, invalidParameter("The assigneeId is not valid.")
		}
	}
	size := DefaultPageSize
	if q.PageSize != nil {
		size = *q.PageSize
	}
	if size < 1 || size > MaxPageSize {
		return ListTicketsResult{}, invalidParameter("The pageSize is not valid.")
	}
	var after *tickets.Cursor
	if q.PageToken != "" {
		if len(q.PageToken) > MaxPageTokenLength {
			return ListTicketsResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		c, err := decodeTicketPageToken(f, assignee, q.PageToken)
		if err != nil {
			return ListTicketsResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		after = &c
	}
	if noResult {
		return ListTicketsResult{Items: []domain.Ticket{}}, nil
	}
	items, err := h.repo.List(ctx, f, after, size+1)
	if err != nil {
		return ListTicketsResult{}, mapTicketStoreError(err)
	}
	res := ListTicketsResult{Items: items}
	if len(items) > size {
		res.Items = items[:size]
		last := res.Items[size-1]
		res.NextPageToken = encodeTicketPageToken(f, assignee, tickets.Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return res, nil
}

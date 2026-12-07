package httpapi

import (
	"context"
	"errors"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// errNoBody is the error of a request with no body that needs one. The strict
// server sets the body of each request that has a valid body.
var errNoBody = errors.New("the request has no body")

func priorityPtr(p *gen.TicketPriority) *domain.TicketPriority {
	if p == nil {
		return nil
	}
	v := domain.TicketPriority(*p)
	return &v
}

func statusPtr(s *gen.TicketStatus) *domain.TicketStatus {
	if s == nil {
		return nil
	}
	v := domain.TicketStatus(*s)
	return &v
}

func stringPtr[T ~string](v *T) *string {
	if v == nil {
		return nil
	}
	s := string(*v)
	return &s
}

// TicketsList implements gen.StrictServerInterface.
func (s *Server) TicketsList(ctx context.Context, req gen.TicketsListRequestObject) (gen.TicketsListResponseObject, error) {
	q := queries.ListTickets{
		Status:   stringPtr(req.Params.Status),
		Priority: stringPtr(req.Params.Priority), SlaBreached: req.Params.SlaBreached,
	}
	if req.Params.CustomerId != nil {
		id := req.Params.CustomerId.String()
		q.CustomerID = &id
	}
	if req.Params.TeamId != nil {
		id := req.Params.TeamId.String()
		q.TeamID = &id
	}
	q.AssigneeID = req.Params.AssigneeId
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	q.Principal = p
	if req.Params.PageSize != nil {
		size := int(*req.Params.PageSize)
		q.PageSize = &size
	}
	if req.Params.PageToken != nil {
		q.PageToken = *req.Params.PageToken
	}
	res, err := s.d.ListTickets.Execute(ctx, q)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Ticket, 0, len(res.Items))
	for _, t := range res.Items {
		item, err := apimap.Ticket(t)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	page := gen.TicketPage{Items: items}
	if res.NextPageToken != "" {
		next := res.NextPageToken
		page.NextPageToken = &next
	}
	return gen.TicketsList200JSONResponse{
		Body:    page,
		Headers: gen.TicketsList200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TicketsCreate implements gen.StrictServerInterface.
func (s *Server) TicketsCreate(ctx context.Context, req gen.TicketsCreateRequestObject) (gen.TicketsCreateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	t, err := s.d.CreateTicket.Execute(ctx, commands.CreateTicket{
		Input: domain.NewTicketInput{
			Subject: req.Body.Subject, Description: req.Body.Description, Priority: priorityPtr(req.Body.Priority),
			CustomerID: req.Body.CustomerId.String(),
		},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Ticket(t)
	if err != nil {
		return nil, err
	}
	return gen.TicketsCreate201JSONResponse{
		Body:    body,
		Headers: gen.TicketsCreate201ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TicketsGet implements gen.StrictServerInterface.
func (s *Server) TicketsGet(ctx context.Context, req gen.TicketsGetRequestObject) (gen.TicketsGetResponseObject, error) {
	t, err := s.d.GetTicket.Execute(ctx, queries.GetTicket{ID: req.TicketId.String()})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Ticket(t)
	if err != nil {
		return nil, err
	}
	return gen.TicketsGet200JSONResponse{
		Body:    body,
		Headers: gen.TicketsGet200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TicketsUpdate implements gen.StrictServerInterface.
func (s *Server) TicketsUpdate(ctx context.Context, req gen.TicketsUpdateRequestObject) (gen.TicketsUpdateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	t, err := s.d.UpdateTicket.Execute(ctx, commands.UpdateTicket{
		ID: req.TicketId.String(),
		Input: domain.UpdateTicketInput{
			Subject: req.Body.Subject, Description: req.Body.Description,
			Priority: priorityPtr(req.Body.Priority), Status: statusPtr(req.Body.Status),
		},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Ticket(t)
	if err != nil {
		return nil, err
	}
	return gen.TicketsUpdate200JSONResponse{
		Body:    body,
		Headers: gen.TicketsUpdate200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TicketsAssign implements gen.StrictServerInterface.
func (s *Server) TicketsAssign(ctx context.Context, req gen.TicketsAssignRequestObject) (gen.TicketsAssignResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	in := domain.AssignmentInput{}
	if req.Body.TeamId != nil {
		in.TeamID = req.Body.TeamId.String()
	}
	if req.Body.AssigneeId != nil {
		in.AssigneeID = *req.Body.AssigneeId
	}
	t, err := s.d.AssignTicket.Execute(ctx, commands.AssignTicket{ID: req.TicketId.String(), Input: in, Principal: p})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Ticket(t)
	if err != nil {
		return nil, err
	}
	return gen.TicketsAssign200JSONResponse{
		Body:    body,
		Headers: gen.TicketsAssign200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

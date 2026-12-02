package httpapi

import (
	"context"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// TicketMessagesList implements gen.StrictServerInterface.
func (s *Server) TicketMessagesList(ctx context.Context, req gen.TicketMessagesListRequestObject) (gen.TicketMessagesListResponseObject, error) {
	q := queries.ListTicketMessages{TicketID: req.TicketId.String()}
	if req.Params.PageSize != nil {
		size := int(*req.Params.PageSize)
		q.PageSize = &size
	}
	if req.Params.PageToken != nil {
		q.PageToken = *req.Params.PageToken
	}
	res, err := s.d.ListTicketMessages.Execute(ctx, q)
	if err != nil {
		return nil, err
	}
	items := make([]gen.TicketMessage, 0, len(res.Items))
	for _, m := range res.Items {
		item, err := apimap.TicketMessage(m)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	page := gen.TicketMessagePage{Items: items}
	if res.NextPageToken != "" {
		next := res.NextPageToken
		page.NextPageToken = &next
	}
	return gen.TicketMessagesList200JSONResponse{
		Body:    page,
		Headers: gen.TicketMessagesList200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TicketMessagesReply implements gen.StrictServerInterface.
func (s *Server) TicketMessagesReply(ctx context.Context, req gen.TicketMessagesReplyRequestObject) (gen.TicketMessagesReplyResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	m, err := s.d.ReplyToTicket.Execute(ctx, commands.ReplyToTicket{
		TicketID:       req.TicketId.String(),
		Input:          domain.ReplyInput{Text: req.Body.Text},
		IdempotencyKey: req.Params.IdempotencyKey,
		Principal:      p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.TicketMessage(m)
	if err != nil {
		return nil, err
	}
	return gen.TicketMessagesReply202JSONResponse{
		Body:    body,
		Headers: gen.TicketMessagesReply202ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

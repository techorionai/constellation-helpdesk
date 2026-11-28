package httpapi

import (
	"context"
	"errors"

	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// errNoBody is the error of a request with no body that needs one. The strict
// server sets the body of each request that has a valid body.
var errNoBody = errors.New("the request has no body")

// The ticket operations are in the next issue of the idea. Until then, they
// answer 501 not_implemented after the token check and the scope check.

// TicketsList implements gen.StrictServerInterface.
func (s *Server) TicketsList(context.Context, gen.TicketsListRequestObject) (gen.TicketsListResponseObject, error) {
	return nil, notImplemented()
}

// TicketsCreate implements gen.StrictServerInterface.
func (s *Server) TicketsCreate(context.Context, gen.TicketsCreateRequestObject) (gen.TicketsCreateResponseObject, error) {
	return nil, notImplemented()
}

// TicketsGet implements gen.StrictServerInterface.
func (s *Server) TicketsGet(context.Context, gen.TicketsGetRequestObject) (gen.TicketsGetResponseObject, error) {
	return nil, notImplemented()
}

// TicketsUpdate implements gen.StrictServerInterface.
func (s *Server) TicketsUpdate(context.Context, gen.TicketsUpdateRequestObject) (gen.TicketsUpdateResponseObject, error) {
	return nil, notImplemented()
}

package httpapi

import (
	"context"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// CustomersCreate implements gen.StrictServerInterface.
func (s *Server) CustomersCreate(ctx context.Context, req gen.CustomersCreateRequestObject) (gen.CustomersCreateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	c, err := s.d.CreateCustomer.Execute(ctx, commands.CreateCustomer{
		Input:     domain.NewCustomerInput{Name: req.Body.Name, Email: req.Body.Email, Phone: req.Body.Phone},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Customer(c)
	if err != nil {
		return nil, err
	}
	return gen.CustomersCreate201JSONResponse{
		Body:    body,
		Headers: gen.CustomersCreate201ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// CustomersUpdate implements gen.StrictServerInterface.
func (s *Server) CustomersUpdate(ctx context.Context, req gen.CustomersUpdateRequestObject) (gen.CustomersUpdateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	c, err := s.d.UpdateCustomer.Execute(ctx, commands.UpdateCustomer{
		ID:        req.CustomerId.String(),
		Input:     domain.UpdateCustomerInput{Name: req.Body.Name, Email: req.Body.Email, Phone: req.Body.Phone},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Customer(c)
	if err != nil {
		return nil, err
	}
	return gen.CustomersUpdate200JSONResponse{
		Body:    body,
		Headers: gen.CustomersUpdate200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// CustomersGet implements gen.StrictServerInterface.
func (s *Server) CustomersGet(ctx context.Context, req gen.CustomersGetRequestObject) (gen.CustomersGetResponseObject, error) {
	c, err := s.d.GetCustomer.Execute(ctx, queries.GetCustomer{ID: req.CustomerId.String()})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Customer(c)
	if err != nil {
		return nil, err
	}
	return gen.CustomersGet200JSONResponse{
		Body:    body,
		Headers: gen.CustomersGet200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// CustomersLookup implements gen.StrictServerInterface.
func (s *Server) CustomersLookup(ctx context.Context, req gen.CustomersLookupRequestObject) (gen.CustomersLookupResponseObject, error) {
	if req.Body == nil {
		return nil, errNoBody
	}
	c, err := s.d.LookupCustomer.Execute(ctx, queries.LookupCustomer{Email: req.Body.Email})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Customer(c)
	if err != nil {
		return nil, err
	}
	return gen.CustomersLookup200JSONResponse{
		Body:    body,
		Headers: gen.CustomersLookup200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// CustomersList implements gen.StrictServerInterface.
func (s *Server) CustomersList(ctx context.Context, req gen.CustomersListRequestObject) (gen.CustomersListResponseObject, error) {
	q := queries.ListCustomers{}
	if req.Params.PageSize != nil {
		size := int(*req.Params.PageSize)
		q.PageSize = &size
	}
	if req.Params.PageToken != nil {
		q.PageToken = *req.Params.PageToken
	}
	res, err := s.d.ListCustomers.Execute(ctx, q)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Customer, 0, len(res.Items))
	for _, c := range res.Items {
		item, err := apimap.Customer(c)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	page := gen.CustomerPage{Items: items}
	if res.NextPageToken != "" {
		next := res.NextPageToken
		page.NextPageToken = &next
	}
	return gen.CustomersList200JSONResponse{
		Body:    page,
		Headers: gen.CustomersList200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

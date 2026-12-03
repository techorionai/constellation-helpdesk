package httpapi

import (
	"context"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// SlaPoliciesList implements gen.StrictServerInterface.
func (s *Server) SlaPoliciesList(ctx context.Context, _ gen.SlaPoliciesListRequestObject) (gen.SlaPoliciesListResponseObject, error) {
	items, err := s.d.ListSlaPolicies.Execute(ctx, queries.ListSlaPolicies{})
	if err != nil {
		return nil, err
	}
	return gen.SlaPoliciesList200JSONResponse{
		Body:    apimap.SlaPolicyList(items),
		Headers: gen.SlaPoliciesList200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// SlaPoliciesUpdate implements gen.StrictServerInterface.
func (s *Server) SlaPoliciesUpdate(ctx context.Context, req gen.SlaPoliciesUpdateRequestObject) (gen.SlaPoliciesUpdateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	policy, err := s.d.UpdateSlaPolicy.Execute(ctx, commands.UpdateSlaPolicy{
		Priority: req.Priority,
		Input: domain.SlaPolicyInput{
			FirstResponseMinutes: minutesInt(req.Body.FirstResponseMinutes), ResolutionMinutes: minutesInt(req.Body.ResolutionMinutes),
		},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	return gen.SlaPoliciesUpdate200JSONResponse{
		Body:    apimap.SlaPolicy(policy),
		Headers: gen.SlaPoliciesUpdate200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

func minutesInt(v *int32) *int {
	if v == nil {
		return nil
	}
	m := int(*v)
	return &m
}

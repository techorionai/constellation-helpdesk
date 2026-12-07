package httpapi

import (
	"context"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/apimap"
	"github.com/techorionai/constellation-helpdesk/internal/handlers/http/gen"
)

// TeamsList implements gen.StrictServerInterface.
func (s *Server) TeamsList(ctx context.Context, req gen.TeamsListRequestObject) (gen.TeamsListResponseObject, error) {
	var q queries.ListTeams
	if req.Params.PageSize != nil {
		size := int(*req.Params.PageSize)
		q.PageSize = &size
	}
	if req.Params.PageToken != nil {
		q.PageToken = *req.Params.PageToken
	}
	res, err := s.d.ListTeams.Execute(ctx, q)
	if err != nil {
		return nil, err
	}
	items := make([]gen.Team, 0, len(res.Items))
	for _, t := range res.Items {
		item, err := apimap.Team(t)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	page := gen.TeamPage{Items: items}
	if res.NextPageToken != "" {
		next := res.NextPageToken
		page.NextPageToken = &next
	}
	return gen.TeamsList200JSONResponse{
		Body:    page,
		Headers: gen.TeamsList200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TeamsCreate implements gen.StrictServerInterface.
func (s *Server) TeamsCreate(ctx context.Context, req gen.TeamsCreateRequestObject) (gen.TeamsCreateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	t, err := s.d.CreateTeam.Execute(ctx, commands.CreateTeam{
		Input:     domain.TeamInput{Name: req.Body.Name, Description: req.Body.Description},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Team(t)
	if err != nil {
		return nil, err
	}
	return gen.TeamsCreate201JSONResponse{
		Body:    body,
		Headers: gen.TeamsCreate201ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TeamsGet implements gen.StrictServerInterface.
func (s *Server) TeamsGet(ctx context.Context, req gen.TeamsGetRequestObject) (gen.TeamsGetResponseObject, error) {
	t, err := s.d.GetTeam.Execute(ctx, queries.GetTeam{ID: req.TeamId.String()})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Team(t)
	if err != nil {
		return nil, err
	}
	return gen.TeamsGet200JSONResponse{
		Body:    body,
		Headers: gen.TeamsGet200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TeamsUpdate implements gen.StrictServerInterface.
func (s *Server) TeamsUpdate(ctx context.Context, req gen.TeamsUpdateRequestObject) (gen.TeamsUpdateResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	t, err := s.d.UpdateTeam.Execute(ctx, commands.UpdateTeam{
		ID:        req.TeamId.String(),
		Input:     domain.TeamUpdateInput{Name: req.Body.Name, Description: req.Body.Description},
		Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.Team(t)
	if err != nil {
		return nil, err
	}
	return gen.TeamsUpdate200JSONResponse{
		Body:    body,
		Headers: gen.TeamsUpdate200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TeamsDelete implements gen.StrictServerInterface.
func (s *Server) TeamsDelete(ctx context.Context, req gen.TeamsDeleteRequestObject) (gen.TeamsDeleteResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.d.DeleteTeam.Execute(ctx, commands.DeleteTeam{ID: req.TeamId.String(), Principal: p}); err != nil {
		return nil, err
	}
	return gen.TeamsDelete204Response{Headers: gen.TeamsDelete204ResponseHeaders{CacheControl: cacheControl, Pragma: pragma}}, nil
}

// TeamMembersList implements gen.StrictServerInterface.
func (s *Server) TeamMembersList(ctx context.Context, req gen.TeamMembersListRequestObject) (gen.TeamMembersListResponseObject, error) {
	items, err := s.d.ListTeamMembers.Execute(ctx, queries.ListTeamMembers{TeamID: req.TeamId.String()})
	if err != nil {
		return nil, err
	}
	body, err := apimap.TeamMemberList(items)
	if err != nil {
		return nil, err
	}
	return gen.TeamMembersList200JSONResponse{
		Body:    body,
		Headers: gen.TeamMembersList200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TeamMembersAdd implements gen.StrictServerInterface.
func (s *Server) TeamMembersAdd(ctx context.Context, req gen.TeamMembersAddRequestObject) (gen.TeamMembersAddResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errNoBody
	}
	m, err := s.d.AddTeamMember.Execute(ctx, commands.AddTeamMember{
		TeamID: req.TeamId.String(), PrincipalID: req.PrincipalId.String(),
		PrincipalType: domain.TeamPrincipalType(req.Body.PrincipalType), Principal: p,
	})
	if err != nil {
		return nil, err
	}
	body, err := apimap.TeamMember(m)
	if err != nil {
		return nil, err
	}
	return gen.TeamMembersAdd200JSONResponse{
		Body:    body,
		Headers: gen.TeamMembersAdd200ResponseHeaders{CacheControl: cacheControl, Pragma: pragma},
	}, nil
}

// TeamMembersRemove implements gen.StrictServerInterface.
func (s *Server) TeamMembersRemove(ctx context.Context, req gen.TeamMembersRemoveRequestObject) (gen.TeamMembersRemoveResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.d.RemoveTeamMember.Execute(ctx, commands.RemoveTeamMember{
		TeamID: req.TeamId.String(), PrincipalID: req.PrincipalId.String(), Principal: p,
	}); err != nil {
		return nil, err
	}
	return gen.TeamMembersRemove204Response{Headers: gen.TeamMembersRemove204ResponseHeaders{CacheControl: cacheControl, Pragma: pragma}}, nil
}

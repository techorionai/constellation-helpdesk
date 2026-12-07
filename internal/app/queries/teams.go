package queries

import (
	"context"
	"errors"

	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
)

// CodeTeamNotFound is the code of the 404 Problem of an unknown team.
const CodeTeamNotFound = "team_not_found"

func mapTeamStoreError(err error) error {
	if errors.Is(err, teams.ErrUnavailable) {
		return apperrors.NewUnavailable()
	}
	return err
}

func teamNotFound() error {
	return apperrors.NewNotFound(CodeTeamNotFound, "The team does not exist.")
}

// GetTeam reads one team.
type GetTeam struct {
	// ID is the ID of the team, in lower case text form.
	ID string
}

// GetTeamHandler runs GetTeam.
type GetTeamHandler struct{ store teams.Store }

// NewGetTeam makes the handler.
func NewGetTeam(store teams.Store) *GetTeamHandler { return &GetTeamHandler{store: store} }

// Execute returns the team, or a 404 error.
func (h *GetTeamHandler) Execute(ctx context.Context, q GetTeam) (domain.Team, error) {
	t, err := h.store.Get(ctx, q.ID)
	switch {
	case errors.Is(err, teams.ErrNotFound):
		return domain.Team{}, teamNotFound()
	case err != nil:
		return domain.Team{}, mapTeamStoreError(err)
	}
	return t, nil
}

// ListTeams reads a page of teams in the order of the name in lower case.
type ListTeams struct {
	// PageSize is nil for the default size.
	PageSize *int
	// PageToken is the token of the previous page, or empty.
	PageToken string
}

// ListTeamsResult is a page of teams. NextPageToken is empty on the last page.
type ListTeamsResult struct {
	Items         []domain.Team
	NextPageToken string
}

// ListTeamsHandler runs ListTeams.
type ListTeamsHandler struct{ store teams.Store }

// NewListTeams makes the handler.
func NewListTeams(store teams.Store) *ListTeamsHandler { return &ListTeamsHandler{store: store} }

// Execute returns a page. A page size out of range gives a 400 error with the
// code invalid_parameter. A token that is not valid or that is for another
// operation gives a 400 error with the code invalid_page_token.
func (h *ListTeamsHandler) Execute(ctx context.Context, q ListTeams) (ListTeamsResult, error) {
	size := DefaultPageSize
	if q.PageSize != nil {
		size = *q.PageSize
	}
	if size < 1 || size > MaxPageSize {
		return ListTeamsResult{}, apperrors.NewBadRequest(CodeInvalidParameter, "The pageSize is not valid.")
	}
	var after *teams.Cursor
	if q.PageToken != "" {
		if len(q.PageToken) > MaxPageTokenLength {
			return ListTeamsResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		c, err := decodeTeamPageToken(q.PageToken)
		if err != nil {
			return ListTeamsResult{}, apperrors.NewBadRequest(CodeInvalidPageToken, "The page token is not valid.")
		}
		after = &c
	}
	items, err := h.store.List(ctx, after, size+1)
	if err != nil {
		return ListTeamsResult{}, mapTeamStoreError(err)
	}
	res := ListTeamsResult{Items: items}
	if len(items) > size {
		res.Items = items[:size]
		last := res.Items[size-1]
		res.NextPageToken = encodeTeamPageToken(teams.Cursor{Name: last.Name, ID: last.ID})
	}
	return res, nil
}

// ListTeamMembers reads all members of a team.
type ListTeamMembers struct {
	// TeamID is the ID of the team, in lower case text form.
	TeamID string
}

// ListTeamMembersHandler runs ListTeamMembers.
type ListTeamMembersHandler struct{ store teams.Store }

// NewListTeamMembers makes the handler.
func NewListTeamMembers(store teams.Store) *ListTeamMembersHandler {
	return &ListTeamMembersHandler{store: store}
}

// Execute returns the members in the order of addedAt, or a 404 error.
func (h *ListTeamMembersHandler) Execute(ctx context.Context, q ListTeamMembers) ([]domain.TeamMember, error) {
	if _, err := h.store.Get(ctx, q.TeamID); err != nil {
		if errors.Is(err, teams.ErrNotFound) {
			return nil, teamNotFound()
		}
		return nil, mapTeamStoreError(err)
	}
	items, err := h.store.Members(ctx, q.TeamID)
	if err != nil {
		return nil, mapTeamStoreError(err)
	}
	return items, nil
}

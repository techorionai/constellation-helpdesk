package queries_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/auth"

	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const userID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e30"

func wantBadRequest(t *testing.T, err error, code string) {
	t.Helper()
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusBadRequest || pe.Code != code {
		t.Fatalf("error = %v, want 400 %s", err, code)
	}
}

// U11: a token with assigneeId=me does not work with assigneeId=none, with a
// UUID, with no filter, or with another team.
func TestU11_TicketTokenAssignee(t *testing.T) {
	all := make3Tickets()
	var seen tickets.Filter
	repo := &mock.Tickets{ListFunc: func(_ context.Context, f tickets.Filter, _ *tickets.Cursor, limit int) ([]domain.Ticket, error) {
		seen = f
		if limit > len(all) {
			limit = len(all)
		}
		return all[:limit], nil
	}}
	h := queries.NewListTickets(repo)
	me := auth.Principal{ID: userID, Type: auth.PrincipalUser}
	page, err := h.Execute(context.Background(), queries.ListTickets{PageSize: ptr(2), AssigneeID: ptr("me"), Principal: me})
	if err != nil || page.NextPageToken == "" {
		t.Fatalf("page = %+v, error = %v", page, err)
	}
	if seen.AssigneeID != userID || seen.Unassigned {
		t.Fatalf("filter = %+v", seen)
	}
	team := "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e20"
	for name, q := range map[string]queries.ListTickets{
		"none":       {PageToken: page.NextPageToken, AssigneeID: ptr("none"), Principal: me},
		"uuid":       {PageToken: page.NextPageToken, AssigneeID: ptr(userID), Principal: me},
		"no filter":  {PageToken: page.NextPageToken},
		"added team": {PageToken: page.NextPageToken, AssigneeID: ptr("me"), TeamID: &team, Principal: me},
	} {
		_, err := h.Execute(context.Background(), q)
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Code != "invalid_page_token" {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	// The token of the same request works.
	if _, err := h.Execute(context.Background(), queries.ListTickets{PageToken: page.NextPageToken, AssigneeID: ptr("me"), Principal: me}); err != nil {
		t.Fatal(err)
	}
	// A token of a filter with a team works with the same team only.
	paged, err := h.Execute(context.Background(), queries.ListTickets{PageSize: ptr(1), TeamID: &team})
	if err != nil || paged.NextPageToken == "" || seen.TeamID != team {
		t.Fatalf("page = %+v, error = %v, filter = %+v", paged, err, seen)
	}
	_, err = h.Execute(context.Background(), queries.ListTickets{PageToken: paged.NextPageToken})
	wantBadRequest(t, err, "invalid_page_token")
}

func TestListTicketsAssigneeFilter(t *testing.T) {
	var seen tickets.Filter
	called := 0
	repo := &mock.Tickets{ListFunc: func(_ context.Context, f tickets.Filter, _ *tickets.Cursor, _ int) ([]domain.Ticket, error) {
		seen, called = f, called+1
		return nil, nil
	}}
	h := queries.NewListTickets(repo)
	if _, err := h.Execute(context.Background(), queries.ListTickets{AssigneeID: ptr("none")}); err != nil || !seen.Unassigned || seen.AssigneeID != "" {
		t.Fatalf("none: filter = %+v, error = %v", seen, err)
	}
	if _, err := h.Execute(context.Background(), queries.ListTickets{AssigneeID: ptr(userID)}); err != nil || seen.AssigneeID != userID {
		t.Fatalf("uuid: filter = %+v, error = %v", seen, err)
	}
	// A principal that is not a UUID owns no ticket. The store is not called.
	called = 0
	res, err := h.Execute(context.Background(), queries.ListTickets{AssigneeID: ptr("me"), Principal: auth.Principal{ID: "viewer-svc", Type: auth.PrincipalService}})
	if err != nil || len(res.Items) != 0 || res.NextPageToken != "" || called != 0 {
		t.Fatalf("me for a service: %+v, error = %v, calls = %d", res, err, called)
	}
	for name, q := range map[string]queries.ListTickets{
		"bad assignee":   {AssigneeID: ptr("bob")},
		"upper assignee": {AssigneeID: ptr("0192F2C4-7B1E-7C3A-9D4E-5A6B7C8D9E30")},
		"bad team":       {TeamID: ptr("abc")},
	} {
		_, err := h.Execute(context.Background(), q)
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusBadRequest || pe.Code != "invalid_parameter" {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

// U12: the token of the list of tickets, with the key a, does not work for the
// customer list and for the message list.
func TestU12_TicketTokenKeysRefused(t *testing.T) {
	repo := &mock.Tickets{ListFunc: func(context.Context, tickets.Filter, *tickets.Cursor, int) ([]domain.Ticket, error) {
		return make3Tickets(), nil
	}}
	page, err := queries.NewListTickets(repo).Execute(context.Background(), queries.ListTickets{
		PageSize: ptr(1), AssigneeID: ptr("none"), TeamID: ptr("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e20"),
	})
	if err != nil || page.NextPageToken == "" {
		t.Fatalf("page = %+v, error = %v", page, err)
	}
	_, err = queries.NewListCustomers(&mock.Customers{}).Execute(context.Background(), queries.ListCustomers{PageToken: page.NextPageToken})
	wantBadRequest(t, err, "invalid_page_token")
	// The message list refuses a token of a ticket list.
	mh, _ := messageFixture(t, makeMessages(3))
	_, err = mh.Execute(context.Background(), queries.ListTicketMessages{TicketID: someTicket, PageToken: page.NextPageToken})
	wantBadRequest(t, err, "invalid_page_token")
	// The team list refuses the tokens of the customer list and of the ticket list.
	th := queries.NewListTeams(&mock.Teams{})
	_, err = th.Execute(context.Background(), queries.ListTeams{PageToken: page.NextPageToken})
	wantBadRequest(t, err, "invalid_page_token")
	ct := queries.EncodePageToken(queries.OpCustomersList, customers.Cursor{CreatedAt: time.Now(), ID: someCustomer})
	_, err = th.Execute(context.Background(), queries.ListTeams{PageToken: ct})
	wantBadRequest(t, err, "invalid_page_token")
}

func TestListTeams(t *testing.T) {
	all := make([]domain.Team, 0, 3)
	for i := range 3 {
		all = append(all, domain.Team{ID: fmt.Sprintf("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e2%d", i), Name: fmt.Sprintf("Team %d", i)})
	}
	var after *teams.Cursor
	store := &mock.Teams{ListFunc: func(_ context.Context, a *teams.Cursor, limit int) ([]domain.Team, error) {
		after = a
		start := 0
		if a != nil {
			for i, tm := range all {
				if tm.ID == a.ID {
					start = i + 1
				}
			}
		}
		out := all[start:]
		if limit < len(out) {
			out = out[:limit]
		}
		return out, nil
	}}
	h := queries.NewListTeams(store)
	p1, err := h.Execute(context.Background(), queries.ListTeams{PageSize: ptr(2)})
	if err != nil || len(p1.Items) != 2 || p1.NextPageToken == "" || after != nil {
		t.Fatalf("page 1 = %+v, error = %v", p1, err)
	}
	p2, err := h.Execute(context.Background(), queries.ListTeams{PageSize: ptr(2), PageToken: p1.NextPageToken})
	if err != nil || len(p2.Items) != 1 || p2.NextPageToken != "" || after == nil || after.Name != "Team 1" || p2.Items[0].ID != all[2].ID {
		t.Fatalf("page 2 = %+v, error = %v, cursor = %+v", p2, err, after)
	}
	_, err = h.Execute(context.Background(), queries.ListTeams{PageSize: ptr(0)})
	wantBadRequest(t, err, "invalid_parameter")
	_, err = h.Execute(context.Background(), queries.ListTeams{PageToken: "garbage"})
	wantBadRequest(t, err, "invalid_page_token")
}

func TestGetTeamAndMembers(t *testing.T) {
	store := &mock.Teams{}
	_, err := queries.NewGetTeam(store).Execute(context.Background(), queries.GetTeam{ID: userID})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusNotFound || pe.Code != "team_not_found" {
		t.Fatalf("error = %v", err)
	}
	_, err = queries.NewListTeamMembers(store).Execute(context.Background(), queries.ListTeamMembers{TeamID: userID})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Code != "team_not_found" {
		t.Fatalf("error = %v", err)
	}
	store.GetFunc = func(context.Context, string) (domain.Team, error) { return domain.Team{ID: userID}, nil }
	store.MembersFunc = func(context.Context, string) ([]domain.TeamMember, error) {
		return []domain.TeamMember{{TeamID: userID, PrincipalID: userID}}, nil
	}
	items, err := queries.NewListTeamMembers(store).Execute(context.Background(), queries.ListTeamMembers{TeamID: userID})
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %v, error = %v", items, err)
	}
	store.GetFunc = func(context.Context, string) (domain.Team, error) { return domain.Team{}, teams.ErrUnavailable }
	_, err = queries.NewGetTeam(store).Execute(context.Background(), queries.GetTeam{ID: userID})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusServiceUnavailable {
		t.Fatalf("error = %v", err)
	}
}

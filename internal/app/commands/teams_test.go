package commands_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-platform-go/audit"
	"github.com/techorionai/constellation-platform-go/auth"
	platformmock "github.com/techorionai/constellation-platform-go/resources/test/mock"

	"github.com/techorionai/constellation-helpdesk/internal/app/commands"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

const (
	teamID      = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e20"
	otherTeamID = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e21"
	memberID    = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e30"
)

type teamFixture struct {
	teams    *mock.Teams
	tickets  *mock.Tickets
	tx       *platformmock.Transactor
	events   *platformmock.OutboxWriter
	audit    *platformmock.AuditWriter
	create   *commands.CreateTeamHandler
	update   *commands.UpdateTeamHandler
	del      *commands.DeleteTeamHandler
	add      *commands.AddTeamMemberHandler
	remove   *commands.RemoveTeamMemberHandler
	assign   *commands.AssignTicketHandler
	notified int
}

func newTeamFixture(t *testing.T) *teamFixture {
	t.Helper()
	f := &teamFixture{
		teams: &mock.Teams{}, tickets: &mock.Tickets{}, tx: &platformmock.Transactor{},
		events: &platformmock.OutboxWriter{}, audit: &platformmock.AuditWriter{},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 123456789, time.UTC) }
	refusals, err := commands.NewRefusals(commands.RefusalsDeps{
		Tx: f.tx, Writer: f.audit, Limiter: commands.NewRefusedLimiter(60, nil), Log: log, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	td := commands.TeamDeps{
		Teams: f.teams, Tx: f.tx, Audit: f.audit, Refusals: refusals, NotifyAudit: func() { f.notified++ }, Log: log, Now: now,
		NewID: func() (string, error) { return teamID, nil },
	}
	if f.create, err = commands.NewCreateTeam(td); err != nil {
		t.Fatal(err)
	}
	if f.update, err = commands.NewUpdateTeam(td); err != nil {
		t.Fatal(err)
	}
	if f.del, err = commands.NewDeleteTeam(td); err != nil {
		t.Fatal(err)
	}
	if f.add, err = commands.NewAddTeamMember(td); err != nil {
		t.Fatal(err)
	}
	if f.remove, err = commands.NewRemoveTeamMember(td); err != nil {
		t.Fatal(err)
	}
	if f.assign, err = commands.NewAssignTicket(commands.AssignDeps{
		Repo: f.tickets, Teams: f.teams, Tx: f.tx, Events: f.events, Audit: f.audit, Refusals: refusals, Log: log, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func existingTeam() domain.Team {
	return domain.Team{ID: teamID, Name: "Billing", Description: ptr("Money"), MemberCount: 3}
}

func lastEntry(t *testing.T, f *teamFixture) audit.Entry {
	t.Helper()
	entries := f.audit.Entries()
	if len(entries) == 0 {
		t.Fatal("no audit entry")
	}
	return entries[len(entries)-1]
}

func TestCreateTeam(t *testing.T) {
	f := newTeamFixture(t)
	got, err := f.create.Execute(context.Background(), commands.CreateTeam{
		Input: domain.TeamInput{Name: " Billing ", Description: ptr("Money")}, Principal: agent,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != teamID || got.Name != "Billing" || got.MemberCount != 0 {
		t.Fatalf("team = %+v", got)
	}
	e := lastEntry(t, f)
	if e.Action != commands.ActionTeamCreate || e.Result != audit.Success || e.Target == nil || e.Target.Type != "team" || e.Target.ID != teamID {
		t.Fatalf("entry = %+v", e)
	}
	// The details have no name and no description.
	if text := e.Summary + stringify(e.Details); strings.Contains(text, "Billing") || strings.Contains(text, "Money") {
		t.Fatalf("the entry has the text of the team: %q", text)
	}
	if len(f.events.Events()) != 0 {
		t.Fatalf("a team create writes events: %v", f.events.Events())
	}

	f = newTeamFixture(t)
	f.teams.InsertFunc = func(context.Context, domain.Team) error { return teams.ErrNameTaken }
	_, err = f.create.Execute(context.Background(), commands.CreateTeam{Input: domain.TeamInput{Name: "billing"}, Principal: agent})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusConflict || pe.Code != "team_name_taken" {
		t.Fatalf("error = %v", err)
	}
	if e := lastEntry(t, f); e.Result != audit.Invalid || e.Details["code"] != "team_name_taken" {
		t.Fatalf("entry = %+v", e)
	}
}

func stringify(m map[string]any) string {
	var b strings.Builder
	for k, v := range m {
		b.WriteString(k)
		if s, ok := v.(string); ok {
			b.WriteString(s)
		}
	}
	return b.String()
}

// U19: an update with the same values writes nothing. U17: an update with no
// field gives 400 empty_update.
func TestU19_UpdateTeamNoChange(t *testing.T) {
	f := newTeamFixture(t)
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
	got, err := f.update.Execute(context.Background(), commands.UpdateTeam{
		ID: teamID, Input: domain.TeamUpdateInput{Name: ptr(" Billing"), Description: ptr("Money")}, Principal: agent,
	})
	if err != nil || got.Name != "Billing" {
		t.Fatalf("team = %+v, error = %v", got, err)
	}
	if len(f.teams.Updated()) != 0 || len(f.audit.Entries()) != 0 {
		t.Fatalf("a no-change update wrote data: %v, %v", f.teams.Updated(), f.audit.Entries())
	}

	_, err = f.update.Execute(context.Background(), commands.UpdateTeam{ID: teamID, Principal: agent})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusBadRequest || pe.Code != "empty_update" {
		t.Fatalf("error = %v", err)
	}
	if e := lastEntry(t, f); e.Result != audit.Invalid || e.Details["code"] != "empty_update" {
		t.Fatalf("entry = %+v", e)
	}

	got, err = f.update.Execute(context.Background(), commands.UpdateTeam{
		ID: teamID, Input: domain.TeamUpdateInput{Description: ptr("New")}, Principal: agent,
	})
	if err != nil || got.Name != "Billing" || *got.Description != "New" || got.MemberCount != 3 {
		t.Fatalf("team = %+v, error = %v", got, err)
	}
	e := lastEntry(t, f)
	if e.Action != commands.ActionTeamUpdate || e.Result != audit.Success {
		t.Fatalf("entry = %+v", e)
	}
	if fields, _ := e.Details["changedFields"].([]string); len(fields) != 1 || fields[0] != "description" {
		t.Fatalf("details = %+v", e.Details)
	}
}

// U9: a delete with an open ticket gives 409 team_in_use and does not delete.
func TestU9_DeleteTeam(t *testing.T) {
	f := newTeamFixture(t)
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
	f.teams.OpenTicketCountFunc = func(context.Context, string) (int, error) { return 2, nil }
	err := f.del.Execute(context.Background(), commands.DeleteTeam{ID: teamID, Principal: agent})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusConflict || pe.Code != "team_in_use" {
		t.Fatalf("error = %v", err)
	}
	if len(f.teams.Deleted()) != 0 {
		t.Fatal("the team is deleted")
	}
	if e := lastEntry(t, f); e.Result != audit.Invalid || e.Details["code"] != "team_in_use" {
		t.Fatalf("entry = %+v", e)
	}

	f = newTeamFixture(t)
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
	f.teams.ClearClosedTicketsFunc = func(context.Context, string) (int, error) { return 4, nil }
	if err := f.del.Execute(context.Background(), commands.DeleteTeam{ID: teamID, Principal: agent}); err != nil {
		t.Fatal(err)
	}
	if got := f.teams.Deleted(); len(got) != 1 || got[0] != teamID {
		t.Fatalf("deleted = %v", got)
	}
	e := lastEntry(t, f)
	if e.Action != commands.ActionTeamDelete || e.Details["closedTicketsCleared"] != 4 {
		t.Fatalf("entry = %+v", e)
	}

	f = newTeamFixture(t)
	err = f.del.Execute(context.Background(), commands.DeleteTeam{ID: teamID, Principal: agent})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusNotFound || pe.Code != "team_not_found" {
		t.Fatalf("error = %v", err)
	}
}

// U10: a team with 200 members gives 409 team_member_limit. A principal with
// another type gives 409 team_member_type_conflict.
func TestU10_AddTeamMember(t *testing.T) {
	add := func(f *teamFixture, typ domain.TeamPrincipalType) (domain.TeamMember, error) {
		return f.add.Execute(context.Background(), commands.AddTeamMember{
			TeamID: teamID, PrincipalID: memberID, PrincipalType: typ, Principal: agent,
		})
	}
	wantConflict := func(t *testing.T, f *teamFixture, err error, code string) {
		t.Helper()
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusConflict || pe.Code != code {
			t.Fatalf("error = %v, want %s", err, code)
		}
		if len(f.teams.Added()) != 0 {
			t.Fatal("a member is added")
		}
		if e := lastEntry(t, f); e.Result != audit.Invalid || e.Details["code"] != code {
			t.Fatalf("entry = %+v", e)
		}
	}

	t.Run("limit", func(t *testing.T) {
		f := newTeamFixture(t)
		f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) {
			tm := existingTeam()
			tm.MemberCount = 200
			return tm, nil
		}
		_, err := add(f, domain.PrincipalUser)
		wantConflict(t, f, err, "team_member_limit")
	})
	t.Run("type conflict in another team", func(t *testing.T) {
		f := newTeamFixture(t)
		f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
		f.teams.PrincipalTypeFunc = func(context.Context, string) (domain.TeamPrincipalType, bool, error) {
			return domain.PrincipalAgent, true, nil
		}
		_, err := add(f, domain.PrincipalUser)
		wantConflict(t, f, err, "team_member_type_conflict")
	})
	t.Run("type conflict in this team", func(t *testing.T) {
		f := newTeamFixture(t)
		f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
		f.teams.MemberFunc = func(context.Context, string, string) (domain.TeamMember, error) {
			return domain.TeamMember{TeamID: teamID, PrincipalID: memberID, PrincipalType: domain.PrincipalAgent}, nil
		}
		_, err := add(f, domain.PrincipalUser)
		wantConflict(t, f, err, "team_member_type_conflict")
	})
	t.Run("member exists with the same type", func(t *testing.T) {
		f := newTeamFixture(t)
		f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) {
			tm := existingTeam()
			tm.MemberCount = 200
			return tm, nil
		}
		f.teams.MemberFunc = func(context.Context, string, string) (domain.TeamMember, error) {
			return domain.TeamMember{TeamID: teamID, PrincipalID: memberID, PrincipalType: domain.PrincipalUser}, nil
		}
		m, err := add(f, domain.PrincipalUser)
		if err != nil || m.PrincipalID != memberID {
			t.Fatalf("member = %+v, error = %v", m, err)
		}
		if len(f.teams.Added()) != 0 || len(f.audit.Entries()) != 0 {
			t.Fatal("a repeat wrote data")
		}
	})
	t.Run("new member", func(t *testing.T) {
		f := newTeamFixture(t)
		f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
		if _, err := add(f, domain.PrincipalAgent); err != nil {
			t.Fatal(err)
		}
		e := lastEntry(t, f)
		if e.Action != commands.ActionTeamAddMember || e.Target.Type != "team" || e.Target.ID != teamID || e.Details["principalType"] != "agent" {
			t.Fatalf("entry = %+v", e)
		}
	})
}

// U20: a principal type that is not user or agent gives 422 validation_failed
// and writes no member. The refusal has an audit entry.
func TestU20_AddTeamMemberType(t *testing.T) {
	f := newTeamFixture(t)
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
	_, err := f.add.Execute(context.Background(), commands.AddTeamMember{
		TeamID: teamID, PrincipalID: memberID, PrincipalType: "workflow", Principal: agent,
	})
	ve, ok := apperrors.AsValidationError(err)
	if !ok || ve.Code != "validation_failed" || len(ve.Fields) != 1 || ve.Fields[0].Field != "/principalType" {
		t.Fatalf("error = %v", err)
	}
	if len(f.teams.Added()) != 0 {
		t.Fatal("a member is added")
	}
	if e := lastEntry(t, f); e.Result != audit.Invalid || e.Details["code"] != "validation_failed" || e.Action != commands.ActionTeamAddMember {
		t.Fatalf("entry = %+v", e)
	}
}

func TestRemoveTeamMember(t *testing.T) {
	f := newTeamFixture(t)
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
	if err := f.remove.Execute(context.Background(), commands.RemoveTeamMember{TeamID: teamID, PrincipalID: memberID, Principal: agent}); err != nil {
		t.Fatal(err)
	}
	if e := lastEntry(t, f); e.Action != commands.ActionTeamRemoveMember || e.Target.ID != teamID {
		t.Fatalf("entry = %+v", e)
	}
	f.teams.RemoveMemberFunc = func(context.Context, string, string) error { return teams.ErrMemberNotFound }
	err := f.remove.Execute(context.Background(), commands.RemoveTeamMember{TeamID: teamID, PrincipalID: memberID, Principal: agent})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusNotFound || pe.Code != "team_member_not_found" {
		t.Fatalf("error = %v", err)
	}
	f = newTeamFixture(t)
	err = f.remove.Execute(context.Background(), commands.RemoveTeamMember{TeamID: teamID, PrincipalID: memberID, Principal: agent})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Code != "team_not_found" {
		t.Fatalf("error = %v", err)
	}
}

// userPrincipal is a user token principal with a UUID as sub.
var userPrincipal = auth.Principal{ID: memberID, Type: auth.PrincipalUser}

func assignable(f *teamFixture, a *domain.Assignment, status domain.TicketStatus) {
	f.tickets.GetForUpdateFunc = func(context.Context, string) (domain.Ticket, error) {
		t := existingTicket()
		t.Status, t.Assignment = status, a
		return t, nil
	}
	f.teams.TeamForShareFunc = func(_ context.Context, id string) (domain.Team, error) {
		if id == teamID || id == otherTeamID {
			return domain.Team{ID: id}, nil
		}
		return domain.Team{}, teams.ErrNotFound
	}
}

func wantAssignError(t *testing.T, err error, code string) {
	t.Helper()
	ve, ok := apperrors.AsValidationError(err)
	if !ok || ve.Code != code {
		t.Fatalf("error = %v, want 422 %s", err, code)
	}
}

func assertNoWrite(t *testing.T, f *teamFixture) {
	t.Helper()
	if len(f.tickets.AssignmentUpdated()) != 0 || len(f.events.Events()) != 0 {
		t.Fatalf("data written: %v, %v", f.tickets.AssignmentUpdated(), f.events.Events())
	}
}

// U7: the assignee is not a member, the team is unknown, the ticket is closed,
// and no real change.
func TestU7_AssignTicket(t *testing.T) {
	run := func(f *teamFixture, in domain.AssignmentInput) (domain.Ticket, error) {
		return f.assign.Execute(context.Background(), commands.AssignTicket{ID: ticketID, Input: in, Principal: userPrincipal})
	}
	t.Run("not a member", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		_, err := run(f, domain.AssignmentInput{TeamID: teamID, AssigneeID: memberID})
		wantAssignError(t, err, "assignee_not_member")
		assertNoWrite(t, f)
		if e := lastEntry(t, f); e.Result != audit.Invalid || e.Action != commands.ActionTicketAssign || e.Details["code"] != "assignee_not_member" {
			t.Fatalf("entry = %+v", e)
		}
	})
	t.Run("team unknown", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		_, err := run(f, domain.AssignmentInput{TeamID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9eff"})
		wantAssignError(t, err, "team_unknown")
		assertNoWrite(t, f)
	})
	t.Run("team unknown by the foreign key", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		f.tickets.UpdateAssignmentFunc = func(context.Context, string, *domain.Assignment) error { return ticketsErrTeamUnknown() }
		_, err := run(f, domain.AssignmentInput{TeamID: teamID})
		wantAssignError(t, err, "team_unknown")
		if len(f.events.Events()) != 0 {
			t.Fatal("an event is written")
		}
	})
	t.Run("closed", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusClosed)
		_, err := run(f, domain.AssignmentInput{TeamID: teamID})
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusConflict || pe.Code != "ticket_closed" {
			t.Fatalf("error = %v", err)
		}
		assertNoWrite(t, f)
	})
	t.Run("no ticket", func(t *testing.T) {
		f := newTeamFixture(t)
		_, err := run(f, domain.AssignmentInput{})
		if pe, ok := apperrors.AsProblem(err); !ok || pe.Status != http.StatusNotFound || pe.Code != "ticket_not_found" {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("no real change", func(t *testing.T) {
		f := newTeamFixture(t)
		cur := &domain.Assignment{TeamID: teamID, AssigneeID: memberID, AssigneeType: domain.PrincipalUser, AssignedAt: time.Now()}
		assignable(f, cur, domain.StatusOpen)
		got, err := run(f, domain.AssignmentInput{TeamID: teamID, AssigneeID: "me"})
		if err != nil || got.Assignment == nil || got.Assignment.AssigneeID != memberID {
			t.Fatalf("ticket = %+v, error = %v", got, err)
		}
		assertNoWrite(t, f)
		if len(f.audit.Entries()) != 0 {
			t.Fatalf("entries = %v", f.audit.Entries())
		}
	})
	t.Run("clear an empty assignment", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		if _, err := run(f, domain.AssignmentInput{}); err != nil {
			t.Fatal(err)
		}
		assertNoWrite(t, f)
	})
}

// U7a: the current assignee is not a member now. The same request gives 200 with
// no write. D3 step 3 comes before step 5.
func TestU7a_AssignSameAfterLeave(t *testing.T) {
	f := newTeamFixture(t)
	assignable(f, &domain.Assignment{TeamID: teamID, AssigneeID: memberID, AssigneeType: domain.PrincipalUser, AssignedAt: time.Now()}, domain.StatusPending)
	f.teams.MembersForFunc = func(context.Context, string, string) ([]domain.TeamMember, error) { return nil, nil }
	if _, err := f.assign.Execute(context.Background(), commands.AssignTicket{
		ID: ticketID, Input: domain.AssignmentInput{TeamID: teamID, AssigneeID: memberID}, Principal: agent,
	}); err != nil {
		t.Fatal(err)
	}
	assertNoWrite(t, f)
	if len(f.audit.Entries()) != 0 {
		t.Fatalf("entries = %v", f.audit.Entries())
	}
	// A different request still needs the membership.
	_, err := f.assign.Execute(context.Background(), commands.AssignTicket{
		ID: ticketID, Input: domain.AssignmentInput{TeamID: otherTeamID, AssigneeID: memberID}, Principal: agent,
	})
	wantAssignError(t, err, "assignee_not_member")
	// The body {} clears the assignment of a principal that left.
	got, err := f.assign.Execute(context.Background(), commands.AssignTicket{ID: ticketID, Principal: agent})
	if err != nil || got.Assignment != nil {
		t.Fatalf("ticket = %+v, error = %v", got, err)
	}
	evs := f.events.Events()
	if len(evs) != 1 {
		t.Fatalf("events = %v", evs)
	}
	data := evs[0].Data.(domain.TicketAssignedData)
	if data.TeamID != "" || data.AssigneeID != "" || data.PreviousTeamID != teamID || data.PreviousAssigneeID != memberID {
		t.Fatalf("data = %+v", data)
	}
}

// U7b: a closed ticket and an unknown team give 409 ticket_closed. D3 step 2
// comes before step 4.
func TestU7b_AssignClosedBeforeTeam(t *testing.T) {
	f := newTeamFixture(t)
	assignable(f, nil, domain.StatusClosed)
	_, err := f.assign.Execute(context.Background(), commands.AssignTicket{
		ID: ticketID, Input: domain.AssignmentInput{TeamID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9eff"}, Principal: agent,
	})
	if pe, ok := apperrors.AsProblem(err); !ok || pe.Code != "ticket_closed" {
		t.Fatalf("error = %v", err)
	}
}

// U7c: the assignee with no team, and the team with no assignee.
func TestU7c_AssignWithoutTeamOrAssignee(t *testing.T) {
	t.Run("member of 2 teams, no team", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		var gotTeam string
		f.teams.MembersForFunc = func(_ context.Context, _, team string) ([]domain.TeamMember, error) {
			gotTeam = team
			return []domain.TeamMember{
				{TeamID: teamID, PrincipalID: memberID, PrincipalType: domain.PrincipalAgent},
				{TeamID: otherTeamID, PrincipalID: memberID, PrincipalType: domain.PrincipalAgent},
			}, nil
		}
		got, err := f.assign.Execute(context.Background(), commands.AssignTicket{
			ID: ticketID, Input: domain.AssignmentInput{AssigneeID: memberID}, Principal: agent,
		})
		if err != nil || gotTeam != "" {
			t.Fatalf("error = %v, team filter = %q", err, gotTeam)
		}
		a := got.Assignment
		if a == nil || a.TeamID != "" || a.AssigneeID != memberID || a.AssigneeType != domain.PrincipalAgent || a.AssignedAt.IsZero() {
			t.Fatalf("assignment = %+v", a)
		}
		if !got.UpdatedAt.Equal(existingTicket().UpdatedAt) {
			t.Fatal("updated_at changed")
		}
		evs := f.events.Events()
		if len(evs) != 1 || evs[0].Type != domain.EventTicketAssigned {
			t.Fatalf("events = %v", evs)
		}
		data := evs[0].Data.(domain.TicketAssignedData)
		if data.AssigneeType != domain.PrincipalAgent || data.AssigneeID != memberID || data.PreviousTeamID != "" {
			t.Fatalf("data = %+v", data)
		}
		if e := lastEntry(t, f); e.Action != commands.ActionTicketAssign || e.Result != audit.Success || e.Target.ID != ticketID {
			t.Fatalf("entry = %+v", e)
		}
	})
	t.Run("principal of no team", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		_, err := f.assign.Execute(context.Background(), commands.AssignTicket{
			ID: ticketID, Input: domain.AssignmentInput{AssigneeID: memberID}, Principal: agent,
		})
		wantAssignError(t, err, "assignee_not_member")
	})
	t.Run("team only", func(t *testing.T) {
		f := newTeamFixture(t)
		assignable(f, nil, domain.StatusOpen)
		got, err := f.assign.Execute(context.Background(), commands.AssignTicket{
			ID: ticketID, Input: domain.AssignmentInput{TeamID: teamID}, Principal: agent,
		})
		a := got.Assignment
		if err != nil || a == nil || a.TeamID != teamID || a.AssigneeID != "" || a.AssigneeType != "" {
			t.Fatalf("assignment = %+v, error = %v", a, err)
		}
	})
}

// U8: me with a principal ID that is not a UUID gives 422 assignee_not_member.
func TestU8_AssignMeNotUUID(t *testing.T) {
	f := newTeamFixture(t)
	assignable(f, nil, domain.StatusOpen)
	f.teams.MembersForFunc = func(context.Context, string, string) ([]domain.TeamMember, error) {
		t.Fatal("the store is read for a principal that is not a UUID")
		return nil, nil
	}
	_, err := f.assign.Execute(context.Background(), commands.AssignTicket{
		ID: ticketID, Input: domain.AssignmentInput{TeamID: teamID, AssigneeID: "me"}, Principal: agent,
	})
	wantAssignError(t, err, "assignee_not_member")
	assertNoWrite(t, f)
}

func ticketsErrTeamUnknown() error { return tickets.ErrTeamUnknown }

// R7: a delete locks the tickets of the team, then the team (the order of AssignTicket), before it counts the open tickets,
// and a lock error stops the delete.
func TestR7_DeleteTeamLocksTickets(t *testing.T) {
	f := newTeamFixture(t)
	var order []string
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) {
		order = append(order, "team")
		return existingTeam(), nil
	}
	f.teams.LockTicketsFunc = func(context.Context, string) error { order = append(order, "lock"); return nil }
	f.teams.OpenTicketCountFunc = func(context.Context, string) (int, error) { order = append(order, "count"); return 0, nil }
	if err := f.del.Execute(context.Background(), commands.DeleteTeam{ID: teamID, Principal: agent}); err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 || order[0] != "lock" || order[1] != "team" || order[2] != "count" {
		t.Fatalf("order = %v", order)
	}

	f = newTeamFixture(t)
	f.teams.GetForUpdateFunc = func(context.Context, string) (domain.Team, error) { return existingTeam(), nil }
	f.teams.LockTicketsFunc = func(context.Context, string) error { return errors.New("lock failed") }
	if err := f.del.Execute(context.Background(), commands.DeleteTeam{ID: teamID, Principal: agent}); err == nil {
		t.Fatal("no error")
	}
	if len(f.teams.Deleted()) != 0 {
		t.Fatal("the team is deleted")
	}
}

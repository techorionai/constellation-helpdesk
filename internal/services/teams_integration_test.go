//go:build integration

package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/techorionai/constellation-platform-go/migrate"
	migratepg "github.com/techorionai/constellation-platform-go/migrate/postgres"
	"go.opentelemetry.io/otel/attribute"

	"github.com/techorionai/constellation-helpdesk/internal/handlers/mcp"
	"github.com/techorionai/constellation-helpdesk/migrations"
	"github.com/techorionai/constellation-helpdesk/resources/test/testserver"
)

// The integration tests of the teams and of the assignment use PostgreSQL, Valkey,
// the identity service, the events service, and the email service of the test
// environment. They use no mock.

const (
	eventTicketAssigned = "helpdesk.ticket.assigned"
	actionTicketAssign  = "helpdesk:ticket:assign"
	actionTeamCreate    = "helpdesk:team:create"
	actionTeamUpdate    = "helpdesk:team:update"
	actionTeamDelete    = "helpdesk:team:delete"
	actionTeamAdd       = "helpdesk:team:add_member"
	actionTeamRemove    = "helpdesk:team:remove_member"
	metricAssigned      = "constellation.helpdesk.tickets.assigned"
)

// team is the Team model of the contract.
type team struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	MemberCount int       `json:"memberCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type teamPage struct {
	Items         []team `json:"items"`
	NextPageToken string `json:"nextPageToken"`
}

type teamMember struct {
	PrincipalID   string    `json:"principalId"`
	PrincipalType string    `json:"principalType"`
	AddedAt       time.Time `json:"addedAt"`
}

// assignment is the TicketAssignment model of the contract.
type assignment struct {
	TeamID       *string   `json:"teamId"`
	AssigneeID   *string   `json:"assigneeId"`
	AssigneeType *string   `json:"assigneeType"`
	AssignedAt   time.Time `json:"assignedAt"`
}

type assignedData struct {
	TicketID           string `json:"ticketId"`
	Number             int64  `json:"number"`
	TeamID             string `json:"teamId"`
	AssigneeID         string `json:"assigneeId"`
	AssigneeType       string `json:"assigneeType"`
	PreviousTeamID     string `json:"previousTeamId"`
	PreviousAssigneeID string `json:"previousAssigneeId"`
}

// teamFixture is a service with an admin user. The token of the user is a
// personal API token, so its sub is a UUID: the ID of the user.
type teamFixture struct {
	srv    *testserver.Server
	events *testserver.StreamReader
	audits *testserver.StreamReader
	agent  string
	user   string
	userID string
}

func newTeamFixture(t *testing.T) teamFixture {
	t.Helper()
	events, audits := readers(t)
	srv := started(t)
	user, _, userID := env.APITokenUser(t, "helpdesk:admin")
	return teamFixture{srv: srv, events: events, audits: audits, agent: agentToken(t), user: user, userID: userID}
}

func (f teamFixture) do(t *testing.T, method, path string, body any) testserver.Response {
	t.Helper()
	var raw []byte
	if body != nil {
		raw = jsonBody(t, body)
	}
	return f.srv.Do(t, method, path, f.user, raw)
}

func (f teamFixture) newTeam(t *testing.T, name string) team {
	t.Helper()
	resp := f.do(t, http.MethodPost, "/v1/teams", map[string]any{"name": name})
	if resp.Status != http.StatusCreated {
		t.Fatalf("create team: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tm team
	resp.JSON(t, &tm)
	return tm
}

func (f teamFixture) addMember(t *testing.T, teamID, principalID, typ string) testserver.Response {
	t.Helper()
	return f.do(t, http.MethodPut, "/v1/teams/"+teamID+"/members/"+principalID, map[string]any{"principalType": typ})
}

func (f teamFixture) mustAdd(t *testing.T, teamID, principalID, typ string) teamMember {
	t.Helper()
	resp := f.addMember(t, teamID, principalID, typ)
	if resp.Status != http.StatusOK {
		t.Fatalf("add member: status = %d, body = %s", resp.Status, resp.Body)
	}
	var m teamMember
	resp.JSON(t, &m)
	return m
}

func (f teamFixture) newTicket(t *testing.T) ticket {
	t.Helper()
	c := mustCreate(t, f.srv, f.agent, "Customer", fmt.Sprintf("team-%s@customer.test", uuid.NewString()[:8]))
	return mustTicket(t, f.srv, f.agent, c.ID, "Printer "+uuid.NewString()[:8], nil)
}

func (f teamFixture) assign(t *testing.T, ticketID string, body map[string]any) testserver.Response {
	t.Helper()
	return f.do(t, http.MethodPut, "/v1/tickets/"+ticketID+"/assignment", body)
}

func (f teamFixture) mustAssign(t *testing.T, ticketID string, body map[string]any) ticket {
	t.Helper()
	resp := f.assign(t, ticketID, body)
	if resp.Status != http.StatusOK {
		t.Fatalf("assign: status = %d, body = %s", resp.Status, resp.Body)
	}
	assertSchema(t, "Ticket", resp.Body)
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

func (f teamFixture) getTicket(t *testing.T, id string) ticket {
	t.Helper()
	resp := f.do(t, http.MethodGet, "/v1/tickets/"+id, nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("get ticket: status = %d, body = %s", resp.Status, resp.Body)
	}
	var tk ticket
	resp.JSON(t, &tk)
	return tk
}

func (f teamFixture) assignedEvents(t *testing.T, ticketID string, n int) []assignedData {
	t.Helper()
	evs := waitEventsOf(t, f.events, eventTicketAssigned, "tickets/"+ticketID, n)
	out := make([]assignedData, 0, len(evs))
	for _, ev := range evs {
		var d assignedData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func wantProblem(t *testing.T, resp testserver.Response, status int, code string) {
	t.Helper()
	if resp.Status != status {
		t.Fatalf("status = %d, want %d, body = %s", resp.Status, status, resp.Body)
	}
	if got := problemOf(t, resp).Code; got != code {
		t.Fatalf("code = %q, want %q", got, code)
	}
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// I1: the migration 0007 on a database of v0.15.0 with tickets. The old tickets
// have no assignment. The down file and the up file run with no error.
func TestTeams_I1_Migration(t *testing.T) {
	db := env.NewDB(t)
	pool := db.Pool(t)
	ctx := context.Background()
	old := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "0007_") || e.Name() == "embed.go" {
			continue
		}
		data, err := fs.ReadFile(migrations.Files, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		old[e.Name()] = &fstest.MapFile{Data: data}
	}
	run := func(files fs.FS) {
		t.Helper()
		m, err := migratepg.NewMigrator(pool, files, migratepg.MigratorOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrate.Run(ctx, migratepg.NewLocker(pool, ""), m, migrate.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	run(old)
	const (
		cust = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e01"
		tk   = "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e02"
	)
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, name, email, email_lower, created_at, updated_at) VALUES ($1, 'A', 'a@example.com', 'a@example.com', now(), now())`, cust); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tickets (id, subject, status, priority, channel, customer_id, created_at, updated_at) VALUES ($1, 's', 'open', 'normal', 'api', $2, now(), now())`, tk, cust); err != nil {
		t.Fatal(err)
	}
	run(migrations.Files)
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tickets WHERE assignee_team_id IS NULL AND assignee_id IS NULL AND assignee_type IS NULL AND assigned_at IS NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tickets with no assignment = %d, err = %v", n, err)
	}
	// The down file and the up file run, and the tickets stay.
	for _, name := range []string{"0007_teams_assignment.down.sql", "0007_teams_assignment.up.sql"} {
		sql, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tickets`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("tickets after the down and the up = %d, err = %v", n, err)
	}
	// The service starts on the migrated database. The old ticket has no assignment.
	srv := started(t, testserver.WithDB(db))
	resp := srv.Do(t, http.MethodGet, "/v1/tickets/"+tk, agentToken(t), nil)
	if resp.Status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	if strings.Contains(string(resp.Body), "assignment") {
		t.Fatalf("the body has an assignment: %s", resp.Body)
	}
}

// I2: 2 teams with the names Billing and billing. The second gives 409
// team_name_taken, and the audit trail has a success entry and the refusals.
func TestTeams_I2_NameTaken(t *testing.T) {
	f := newTeamFixture(t)
	resp := f.do(t, http.MethodPost, "/v1/teams", map[string]any{"name": " Billing ", "description": "Money matters"})
	if resp.Status != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "create", resp)
	assertSchema(t, "Team", resp.Body)
	var tm team
	resp.JSON(t, &tm)
	if tm.Name != "Billing" || str(tm.Description) != "Money matters" || tm.MemberCount != 0 {
		t.Fatalf("team = %+v", tm)
	}
	wantProblem(t, f.do(t, http.MethodPost, "/v1/teams", map[string]any{"name": "billing"}), http.StatusConflict, "team_name_taken")
	wantProblem(t, f.do(t, http.MethodPost, "/v1/teams", map[string]any{"name": "   "}), http.StatusUnprocessableEntity, "validation_failed")
	entries := auditOf(t, f.audits, actionTeamCreate, 3)
	if got := joined(onlyActions(entries)); got != actionTeamCreate+"=success,"+actionTeamCreate+"=invalid,"+actionTeamCreate+"=invalid" {
		t.Fatalf("entries = %s", got)
	}
	first := entries[0].Entry
	if first.Target == nil || first.Target.Type != "team" || first.Target.ID != tm.ID {
		t.Fatalf("target = %+v", first.Target)
	}
	raw := string(jsonBody(t, first))
	if strings.Contains(raw, "Billing") || strings.Contains(raw, "Money") {
		t.Fatalf("the audit entry has the text of the team: %s", raw)
	}
	if entries[1].Entry.Details["code"] != "team_name_taken" {
		t.Fatalf("refusal = %+v", entries[1].Entry)
	}
}

// I3: a new name, a get, and a list in the order of the lower case name with 2
// pages. The pages have no duplicate and no gap.
func TestTeams_I3_UpdateGetList(t *testing.T) {
	f := newTeamFixture(t)
	a := f.newTeam(t, "delta")
	f.newTeam(t, "Bravo")
	f.newTeam(t, "alpha")
	resp := f.do(t, http.MethodPatch, "/v1/teams/"+a.ID, map[string]any{"name": "Charlie"})
	if resp.Status != http.StatusOK {
		t.Fatalf("update: status = %d, body = %s", resp.Status, resp.Body)
	}
	var upd team
	resp.JSON(t, &upd)
	if upd.Name != "Charlie" || !upd.UpdatedAt.After(a.UpdatedAt) {
		t.Fatalf("team = %+v", upd)
	}
	resp = f.do(t, http.MethodGet, "/v1/teams/"+a.ID, nil)
	assertSchema(t, "Team", resp.Body)
	var got team
	resp.JSON(t, &got)
	if got.Name != "Charlie" {
		t.Fatalf("get = %+v", got)
	}
	wantProblem(t, f.do(t, http.MethodGet, "/v1/teams/"+unknownID, nil), http.StatusNotFound, "team_not_found")

	var names []string
	token := ""
	for range 3 {
		path := "/v1/teams?pageSize=2"
		if token != "" {
			path += "&pageToken=" + token
		}
		resp := f.do(t, http.MethodGet, path, nil)
		if resp.Status != http.StatusOK {
			t.Fatalf("list: status = %d, body = %s", resp.Status, resp.Body)
		}
		assertSchema(t, "TeamPage", resp.Body)
		var p teamPage
		resp.JSON(t, &p)
		for _, tm := range p.Items {
			names = append(names, tm.Name)
		}
		if token = p.NextPageToken; token == "" {
			break
		}
	}
	if joined(names) != "alpha,Bravo,Charlie" {
		t.Fatalf("names = %v, want alpha,Bravo,Charlie", names)
	}
	// A token of the ticket list gives 400.
	f.newTicket(t)
	tickets := listTickets(t, f.srv, f.agent, "?pageSize=1")
	if tickets.NextPageToken != "" {
		wantProblem(t, f.do(t, http.MethodGet, "/v1/teams?pageToken="+tickets.NextPageToken, nil), http.StatusBadRequest, "invalid_page_token")
	}
	wantProblem(t, f.do(t, http.MethodGet, "/v1/teams?pageToken=bad", nil), http.StatusBadRequest, "invalid_page_token")
}

// I4: the members. 2 adds, 2 removes, the list in the order of addedAt, the
// audit entries, and the type rule: a principal has the same type in all teams.
func TestTeams_I4_Members(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Support")
	other := f.newTeam(t, "Sales")
	second := uuid.NewString()

	first := f.addMember(t, tm.ID, f.userID, "user")
	if first.Status != http.StatusOK {
		t.Fatalf("add: status = %d, body = %s", first.Status, first.Body)
	}
	assertSchema(t, "TeamMember", first.Body)
	again := f.addMember(t, tm.ID, f.userID, "user")
	if again.Status != http.StatusOK {
		t.Fatalf("add again: status = %d, body = %s", again.Status, again.Body)
	}
	var m1, m2 teamMember
	first.JSON(t, &m1)
	again.JSON(t, &m2)
	if !m1.AddedAt.Equal(m2.AddedAt) || m1.PrincipalType != "user" {
		t.Fatalf("members = %+v, %+v", m1, m2)
	}
	f.mustAdd(t, tm.ID, second, "agent")

	// The type rule: another type in the same team, and another type in another team.
	wantProblem(t, f.addMember(t, tm.ID, f.userID, "agent"), http.StatusConflict, "team_member_type_conflict")
	wantProblem(t, f.addMember(t, other.ID, f.userID, "agent"), http.StatusConflict, "team_member_type_conflict")
	f.mustAdd(t, other.ID, f.userID, "user")
	wantProblem(t, f.addMember(t, tm.ID, uuid.NewString(), "workflow"), http.StatusUnprocessableEntity, "validation_failed")
	wantProblem(t, f.addMember(t, unknownID, uuid.NewString(), "user"), http.StatusNotFound, "team_not_found")

	resp := f.do(t, http.MethodGet, "/v1/teams/"+tm.ID+"/members", nil)
	assertSchema(t, "TeamMemberList", resp.Body)
	var list struct {
		Items []teamMember `json:"items"`
	}
	resp.JSON(t, &list)
	if len(list.Items) != 2 || list.Items[0].PrincipalID != f.userID || list.Items[1].PrincipalID != second || list.Items[1].PrincipalType != "agent" {
		t.Fatalf("members = %+v", list.Items)
	}
	var got team
	f.do(t, http.MethodGet, "/v1/teams/"+tm.ID, nil).JSON(t, &got)
	if got.MemberCount != 2 {
		t.Fatalf("memberCount = %d", got.MemberCount)
	}

	// An open ticket of a member keeps its assignee after the remove.
	tk := f.newTicket(t)
	f.mustAssign(t, tk.ID, map[string]any{"teamId": tm.ID, "assigneeId": "me"})
	if r := f.do(t, http.MethodDelete, "/v1/teams/"+tm.ID+"/members/"+f.userID, nil); r.Status != http.StatusNoContent {
		t.Fatalf("remove: status = %d, body = %s", r.Status, r.Body)
	}
	wantProblem(t, f.do(t, http.MethodDelete, "/v1/teams/"+tm.ID+"/members/"+f.userID, nil), http.StatusNotFound, "team_member_not_found")
	wantProblem(t, f.do(t, http.MethodDelete, "/v1/teams/"+unknownID+"/members/"+f.userID, nil), http.StatusNotFound, "team_not_found")
	kept := f.getTicket(t, tk.ID)
	if kept.Assignment == nil || str(kept.Assignment.AssigneeID) != f.userID {
		t.Fatalf("assignment = %+v", kept.Assignment)
	}

	// 3 successful adds (the repeat writes no entry) and the refusals.
	adds := waitAudits(t, f.audits, actionTeamAdd, "", 7)
	success := 0
	for _, e := range adds {
		if e.Entry.Result == "success" {
			success++
			if e.Entry.Target.Type != "team" {
				t.Fatalf("add entry = %+v", e.Entry)
			}
		}
	}
	if success != 3 {
		t.Fatalf("successful add entries = %d, want 3 (%v)", success, onlyActions(adds))
	}
	removes := waitAudits(t, f.audits, actionTeamRemove, "", 3)
	if removes[0].Entry.Result != "success" || removes[0].Entry.Target.ID != tm.ID || removes[1].Entry.Result != "invalid" {
		t.Fatalf("remove entries = %v", onlyActions(removes))
	}
}

// I5: an assignment to a team, to a member with me, to another team, and the body
// {}. Each change has an event and an audit entry. updatedAt does not change. A
// close and a reopen keep the assignment.
func TestTeams_I5_Assign(t *testing.T) {
	f := newTeamFixture(t)
	a, b := f.newTeam(t, "Alpha"), f.newTeam(t, "Beta")
	f.mustAdd(t, a.ID, f.userID, "user")
	tk := f.newTicket(t)
	assignedBefore := counterValue(t, metricAssigned, attribute.String("outcome", "assigned"))
	unassignedBefore := counterValue(t, metricAssigned, attribute.String("outcome", "unassigned"))

	one := f.mustAssign(t, tk.ID, map[string]any{"teamId": a.ID})
	if one.Assignment == nil || str(one.Assignment.TeamID) != a.ID || one.Assignment.AssigneeID != nil || one.Assignment.AssigneeType != nil {
		t.Fatalf("assignment = %+v", one.Assignment)
	}
	two := f.mustAssign(t, tk.ID, map[string]any{"teamId": a.ID, "assigneeId": "me"})
	if two.Assignment == nil || str(two.Assignment.AssigneeID) != f.userID || str(two.Assignment.AssigneeType) != "user" || !two.Assignment.AssignedAt.After(one.Assignment.AssignedAt) {
		t.Fatalf("assignment = %+v", two.Assignment)
	}
	// The same request: no change, no event, no audit entry.
	same := f.mustAssign(t, tk.ID, map[string]any{"teamId": a.ID, "assigneeId": f.userID})
	if !same.Assignment.AssignedAt.Equal(two.Assignment.AssignedAt) {
		t.Fatalf("assignedAt changed: %v, %v", same.Assignment.AssignedAt, two.Assignment.AssignedAt)
	}
	three := f.mustAssign(t, tk.ID, map[string]any{"teamId": b.ID})
	if three.Assignment == nil || str(three.Assignment.TeamID) != b.ID || three.Assignment.AssigneeID != nil {
		t.Fatalf("assignment = %+v", three.Assignment)
	}
	four := f.mustAssign(t, tk.ID, map[string]any{})
	if four.Assignment != nil {
		t.Fatalf("assignment = %+v", four.Assignment)
	}
	// The same clear again: no change.
	f.mustAssign(t, tk.ID, map[string]any{})

	evs := f.assignedEvents(t, tk.ID, 4)
	want := []assignedData{
		{TeamID: a.ID},
		{TeamID: a.ID, AssigneeID: f.userID, AssigneeType: "user", PreviousTeamID: a.ID},
		{TeamID: b.ID, PreviousTeamID: a.ID, PreviousAssigneeID: f.userID},
		{PreviousTeamID: b.ID},
	}
	for i, w := range want {
		w.TicketID, w.Number = tk.ID, tk.Number
		if evs[i] != w {
			t.Errorf("event %d = %+v, want %+v", i, evs[i], w)
		}
	}
	time.Sleep(settle)
	if n := len(eventsOf(f.events.Events(), eventTicketAssigned)); n != 4 {
		t.Fatalf("events = %d, want 4", n)
	}
	entries := waitAudits(t, f.audits, actionTicketAssign, tk.ID, 4)
	for _, e := range entries {
		if e.Entry.Result != "success" || e.Entry.Target.Type != "ticket" {
			t.Fatalf("entry = %+v", e.Entry)
		}
	}
	if len(entries) != 4 {
		t.Fatalf("entries = %d, want 4", len(entries))
	}
	if got := counterValue(t, metricAssigned, attribute.String("outcome", "assigned")) - assignedBefore; got != 3 {
		t.Errorf("assigned = %d, want 3", got)
	}
	if got := counterValue(t, metricAssigned, attribute.String("outcome", "unassigned")) - unassignedBefore; got != 1 {
		t.Errorf("unassigned = %d, want 1", got)
	}
	if got := f.getTicket(t, tk.ID); !got.UpdatedAt.Equal(tk.UpdatedAt) {
		t.Errorf("updatedAt = %v, want %v", got.UpdatedAt, tk.UpdatedAt)
	}

	// A close and a reopen keep the assignment. A closed ticket refuses an assignment.
	f.mustAssign(t, tk.ID, map[string]any{"teamId": a.ID, "assigneeId": "me"})
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "closed"})
	if got := f.getTicket(t, tk.ID); got.Assignment == nil || str(got.Assignment.AssigneeID) != f.userID {
		t.Fatalf("assignment of a closed ticket = %+v", got.Assignment)
	}
	wantProblem(t, f.assign(t, tk.ID, map[string]any{"teamId": b.ID}), http.StatusConflict, "ticket_closed")
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "open"})
	if got := f.getTicket(t, tk.ID); got.Assignment == nil || str(got.Assignment.TeamID) != a.ID {
		t.Fatalf("assignment after the reopen = %+v", got.Assignment)
	}
	wantProblem(t, f.assign(t, unknownID, map[string]any{}), http.StatusNotFound, "ticket_not_found")
}

// I6: an assignee that is not a member, an unknown team, and a service principal
// with me. Each gives 422, no event, and an invalid audit entry.
func TestTeams_I6_AssignRefused(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Alpha")
	tk := f.newTicket(t)
	wantProblem(t, f.assign(t, tk.ID, map[string]any{"teamId": tm.ID, "assigneeId": f.userID}), http.StatusUnprocessableEntity, "assignee_not_member")
	wantProblem(t, f.assign(t, tk.ID, map[string]any{"assigneeId": uuid.NewString()}), http.StatusUnprocessableEntity, "assignee_not_member")
	wantProblem(t, f.assign(t, tk.ID, map[string]any{"teamId": unknownID}), http.StatusUnprocessableEntity, "team_unknown")
	wantProblem(t, f.assign(t, tk.ID, map[string]any{"assigneeId": "bob"}), http.StatusUnprocessableEntity, "validation_failed")
	// A client of a service has a sub that is not a UUID. It is never a member.
	f.mustAdd(t, tm.ID, f.userID, "user")
	resp := f.srv.Do(t, http.MethodPut, "/v1/tickets/"+tk.ID+"/assignment", adminToken(t), jsonBody(t, map[string]any{"teamId": tm.ID, "assigneeId": "me"}))
	wantProblem(t, resp, http.StatusUnprocessableEntity, "assignee_not_member")

	entries := waitAudits(t, f.audits, actionTicketAssign, tk.ID, 5)
	for _, e := range entries {
		if e.Entry.Result != "invalid" {
			t.Fatalf("entry = %+v", e.Entry)
		}
	}
	if got := entries[0].Entry.Details["code"]; got != "assignee_not_member" {
		t.Fatalf("code = %v", got)
	}
	if evs := eventsOf(f.events.Settle(settle), eventTicketAssigned); len(evs) != 0 {
		t.Fatalf("events = %d, want 0", len(evs))
	}
	if got := f.getTicket(t, tk.ID); got.Assignment != nil {
		t.Fatalf("assignment = %+v", got.Assignment)
	}
}

// I7: a delete with an open ticket gives 409 team_in_use. After the close of the
// ticket, the delete gives 204. The closed ticket has no assignment, and the audit
// entry has closedTicketsCleared.
func TestTeams_I7_Delete(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Alpha")
	f.mustAdd(t, tm.ID, f.userID, "user")
	tk := f.newTicket(t)
	f.mustAssign(t, tk.ID, map[string]any{"teamId": tm.ID, "assigneeId": "me"})
	wantProblem(t, f.do(t, http.MethodDelete, "/v1/teams/"+tm.ID, nil), http.StatusConflict, "team_in_use")
	if got := f.do(t, http.MethodGet, "/v1/teams/"+tm.ID, nil); got.Status != http.StatusOK {
		t.Fatalf("the team is gone: %d", got.Status)
	}
	closed := mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "closed"})
	resp := f.do(t, http.MethodDelete, "/v1/teams/"+tm.ID, nil)
	if resp.Status != http.StatusNoContent {
		t.Fatalf("delete: status = %d, body = %s", resp.Status, resp.Body)
	}
	assertNoStore(t, "delete", resp)
	got := f.getTicket(t, tk.ID)
	if got.Assignment != nil || !got.UpdatedAt.Equal(closed.UpdatedAt) {
		t.Fatalf("ticket = %+v", got)
	}
	wantProblem(t, f.do(t, http.MethodGet, "/v1/teams/"+tm.ID, nil), http.StatusNotFound, "team_not_found")
	wantProblem(t, f.do(t, http.MethodDelete, "/v1/teams/"+tm.ID, nil), http.StatusNotFound, "team_not_found")
	entries := auditOf(t, f.audits, actionTeamDelete, 3)
	if entries[0].Entry.Result != "invalid" || entries[0].Entry.Details["code"] != "team_in_use" {
		t.Fatalf("refusal = %+v", entries[0].Entry)
	}
	ok := entries[1].Entry
	if ok.Result != "success" || ok.Target.ID != tm.ID || ok.Details["closedTicketsCleared"] != float64(1) || ok.Details["memberCount"] != float64(1) {
		t.Fatalf("entry = %+v", ok)
	}
	// The delete writes no event for the closed ticket.
	f.assignedEvents(t, tk.ID, 1)
	time.Sleep(settle)
	if n := len(eventsOf(f.events.Events(), eventTicketAssigned)); n != 1 {
		t.Fatalf("assigned events = %d, want 1", n)
	}
}

// I8: the filters of the ticket list: assigneeId me, none, and a UUID, teamId, and
// a combination with status. A viewer with me gets an empty page. The token has the
// filters.
func TestTeams_I8_ListFilters(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Alpha")
	agentMember := uuid.NewString()
	f.mustAdd(t, tm.ID, f.userID, "user")
	f.mustAdd(t, tm.ID, agentMember, "agent")
	t1, t2, t3 := f.newTicket(t), f.newTicket(t), f.newTicket(t)
	f.mustAssign(t, t1.ID, map[string]any{"teamId": tm.ID, "assigneeId": "me"})
	two := f.mustAssign(t, t2.ID, map[string]any{"teamId": tm.ID, "assigneeId": agentMember})
	if str(two.Assignment.AssigneeType) != "agent" {
		t.Fatalf("assignment = %+v", two.Assignment)
	}
	mustPatchTicket(t, f.srv, f.agent, t2.ID, map[string]any{"status": "pending"})

	list := func(token, query string) []string {
		t.Helper()
		return ids(listTickets(t, f.srv, token, query).Items)
	}
	same := func(label string, got []string, want ...string) {
		t.Helper()
		if joined(got) != joined(want) {
			t.Errorf("%s = %v, want %v", label, got, want)
		}
	}
	same("me", list(f.user, "?assigneeId=me"), t1.ID)
	same("none", list(f.user, "?assigneeId=none"), t3.ID)
	same("uuid", list(f.user, "?assigneeId="+agentMember), t2.ID)
	same("team", list(f.user, "?teamId="+tm.ID), t2.ID, t1.ID)
	same("team and status", list(f.user, "?teamId="+tm.ID+"&status=pending"), t2.ID)
	same("unknown team", list(f.user, "?teamId="+unknownID))
	same("viewer me", list(viewerToken(t), "?assigneeId=me"))

	// The token has the filters.
	page := listTickets(t, f.srv, f.user, "?teamId="+tm.ID+"&pageSize=1")
	if page.NextPageToken == "" || len(page.Items) != 1 {
		t.Fatalf("page = %+v", page)
	}
	wantProblem(t, f.do(t, http.MethodGet, "/v1/tickets?pageSize=1&pageToken="+page.NextPageToken, nil), http.StatusBadRequest, "invalid_page_token")
	next := listTickets(t, f.srv, f.user, "?teamId="+tm.ID+"&pageSize=1&pageToken="+page.NextPageToken)
	if len(next.Items) != 1 || next.Items[0].ID != t1.ID {
		t.Fatalf("next = %+v", next)
	}
	wantProblem(t, f.do(t, http.MethodGet, "/v1/tickets?assigneeId=none&pageToken=bad", nil), http.StatusBadRequest, "invalid_page_token")
	wantProblem(t, f.do(t, http.MethodGet, "/v1/tickets?assigneeId=bob", nil), http.StatusBadRequest, "invalid_parameter")
	wantProblem(t, f.do(t, http.MethodGet, "/v1/tickets?teamId=bad", nil), http.StatusBadRequest, "invalid_parameter")
}

// I9: the scopes. A viewer cannot create a team or assign a ticket. A support agent
// cannot add a member. Both can read the teams and the members.
func TestTeams_I9_Scopes(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Alpha")
	tk := f.newTicket(t)
	viewer, agent := viewerToken(t), f.agent
	forbidden := func(label string, resp testserver.Response) {
		t.Helper()
		if resp.Status != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403, body = %s", label, resp.Status, resp.Body)
		}
	}
	forbidden("viewer create team", f.srv.Do(t, http.MethodPost, "/v1/teams", viewer, jsonBody(t, map[string]any{"name": "X"})))
	forbidden("agent add member", f.srv.Do(t, http.MethodPut, "/v1/teams/"+tm.ID+"/members/"+uuid.NewString(), agent, jsonBody(t, map[string]any{"principalType": "user"})))
	forbidden("agent update team", f.srv.Do(t, http.MethodPatch, "/v1/teams/"+tm.ID, agent, jsonBody(t, map[string]any{"name": "Y"})))
	forbidden("agent delete team", f.srv.Do(t, http.MethodDelete, "/v1/teams/"+tm.ID, agent, nil))
	forbidden("agent remove member", f.srv.Do(t, http.MethodDelete, "/v1/teams/"+tm.ID+"/members/"+uuid.NewString(), agent, nil))
	forbidden("viewer assign", f.srv.Do(t, http.MethodPut, "/v1/tickets/"+tk.ID+"/assignment", viewer, jsonBody(t, map[string]any{})))
	for _, token := range []string{viewer, agent} {
		if r := f.srv.Do(t, http.MethodGet, "/v1/teams", token, nil); r.Status != http.StatusOK {
			t.Errorf("list teams: status = %d", r.Status)
		}
		if r := f.srv.Do(t, http.MethodGet, "/v1/teams/"+tm.ID+"/members", token, nil); r.Status != http.StatusOK {
			t.Errorf("list members: status = %d", r.Status)
		}
	}
	denied := waitAudits(t, f.audits, actionTeamAdd, tm.ID, 1)
	if denied[0].Entry.Result != "denied" {
		t.Fatalf("entry = %+v", denied[0].Entry)
	}
	if got := waitAudits(t, f.audits, actionTicketAssign, tk.ID, 1); got[0].Entry.Result != "denied" {
		t.Fatalf("entry = %+v", got[0].Entry)
	}
	// The support agent has the scope ticket:write, so it can assign a ticket to a team.
	if r := f.srv.Do(t, http.MethodPut, "/v1/tickets/"+tk.ID+"/assignment", agent, jsonBody(t, map[string]any{"teamId": tm.ID})); r.Status != http.StatusOK {
		t.Errorf("agent assign: status = %d, body = %s", r.Status, r.Body)
	}
}

// I10: the MCP tools of the teams and of the assignment give the same results as the
// REST calls.
func TestTeams_I10_MCP(t *testing.T) {
	f := newTeamFixture(t)
	s := mcpConnect(t, f.srv, f.user)
	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 22 {
		t.Fatalf("tools = %d, want 22", len(list.Tools))
	}
	var tm team
	mcpOK(t, mcpCall(t, s, mcp.ToolCreateTeam, map[string]any{"name": "Support", "description": "First line"}), &tm)
	if tm.Name != "Support" || str(tm.Description) != "First line" {
		t.Fatalf("team = %+v", tm)
	}
	if e := mcpFail(t, mcpCall(t, s, mcp.ToolCreateTeam, map[string]any{"name": "support"})); e.Code != "team_name_taken" {
		t.Fatalf("error = %+v", e)
	}
	var m teamMember
	mcpOK(t, mcpCall(t, s, mcp.ToolAddTeamMember, map[string]any{"teamId": tm.ID, "principalId": f.userID, "principalType": "user"}), &m)
	if m.PrincipalID != f.userID || m.PrincipalType != "user" {
		t.Fatalf("member = %+v", m)
	}
	if e := mcpFail(t, mcpCall(t, s, mcp.ToolAddTeamMember, map[string]any{"teamId": tm.ID, "principalId": f.userID, "principalType": "agent"})); e.Code != "team_member_type_conflict" {
		t.Fatalf("error = %+v", e)
	}
	var members struct {
		Items []teamMember `json:"items"`
	}
	mcpOK(t, mcpCall(t, s, mcp.ToolListTeamMembers, map[string]any{"teamId": tm.ID}), &members)
	if len(members.Items) != 1 {
		t.Fatalf("members = %+v", members)
	}
	var got team
	mcpOK(t, mcpCall(t, s, mcp.ToolGetTeam, map[string]any{"teamId": tm.ID}), &got)
	var upd team
	mcpOK(t, mcpCall(t, s, mcp.ToolUpdateTeam, map[string]any{"teamId": tm.ID, "name": "Support team"}), &upd)
	if got.MemberCount != 1 || upd.Name != "Support team" {
		t.Fatalf("got = %+v, upd = %+v", got, upd)
	}
	var tp teamPage
	mcpOK(t, mcpCall(t, s, mcp.ToolListTeams, map[string]any{}), &tp)
	if len(tp.Items) != 1 {
		t.Fatalf("teams = %+v", tp)
	}

	tk := f.newTicket(t)
	var assigned ticket
	mcpOK(t, mcpCall(t, s, mcp.ToolAssignTicket, map[string]any{"ticketId": tk.ID, "teamId": tm.ID, "assigneeId": "me"}), &assigned)
	if assigned.Assignment == nil || str(assigned.Assignment.AssigneeID) != f.userID || str(assigned.Assignment.TeamID) != tm.ID {
		t.Fatalf("assignment = %+v", assigned.Assignment)
	}
	var mine ticketPage
	mcpOK(t, mcpCall(t, s, mcp.ToolListTickets, map[string]any{"assigneeId": "me"}), &mine)
	if len(mine.Items) != 1 || mine.Items[0].ID != tk.ID {
		t.Fatalf("tickets = %+v", mine)
	}
	var byTeam ticketPage
	mcpOK(t, mcpCall(t, s, mcp.ToolListTickets, map[string]any{"teamId": tm.ID}), &byTeam)
	if len(byTeam.Items) != 1 {
		t.Fatalf("tickets of the team = %+v", byTeam)
	}
	if e := mcpFail(t, mcpCall(t, s, mcp.ToolAssignTicket, map[string]any{"ticketId": tk.ID, "teamId": unknownID})); e.Code != "team_unknown" {
		t.Fatalf("error = %+v", e)
	}
	if e := mcpFail(t, mcpCall(t, s, mcp.ToolDeleteTeam, map[string]any{"teamId": tm.ID})); e.Code != "team_in_use" {
		t.Fatalf("error = %+v", e)
	}
	mustPatchTicket(t, f.srv, f.agent, tk.ID, map[string]any{"status": "closed"})

	var empty map[string]any
	mcpOK(t, mcpCall(t, s, mcp.ToolRemoveTeamMember, map[string]any{"teamId": tm.ID, "principalId": f.userID}), &empty)
	if len(empty) != 0 {
		t.Fatalf("remove result = %v", empty)
	}
	if e := mcpFail(t, mcpCall(t, s, mcp.ToolRemoveTeamMember, map[string]any{"teamId": tm.ID, "principalId": f.userID})); e.Code != "team_member_not_found" {
		t.Fatalf("error = %+v", e)
	}
	empty = nil
	mcpOK(t, mcpCall(t, s, mcp.ToolDeleteTeam, map[string]any{"teamId": tm.ID}), &empty)
	if len(empty) != 0 {
		t.Fatalf("delete result = %v", empty)
	}
	if r := f.do(t, http.MethodGet, "/v1/teams/"+tm.ID, nil); r.Status != http.StatusNotFound {
		t.Fatalf("the team exists after the delete: %d", r.Status)
	}
	// The audit entries have the channel mcp.
	entries := auditOf(t, f.audits, actionTeamCreate, 1)
	if entries[0].Entry.Details["channel"] != "mcp" {
		t.Fatalf("entry = %+v", entries[0].Entry)
	}

	// A viewer cannot call a write tool: the scope gate refuses it.
	v := mcpRaw(t, f.srv, viewerToken(t), mcp.ToolCreateTeam, map[string]any{"name": "Z"})
	if v.Status != http.StatusForbidden {
		t.Fatalf("viewer create_team: status = %d, body = %s", v.Status, v.Body)
	}
}

// I11: the service registers the 10 event types.
func TestTeams_I11_Registration(t *testing.T) {
	srv := started(t)
	if srv.Ready() != http.StatusOK {
		t.Fatalf("readiness = %d, want 200", srv.Ready())
	}
	catalog := env.DoEvents(t, "/v1/event-types?app=helpdesk")
	var page struct {
		Items []struct {
			Type string `json:"type"`
		} `json:"items"`
	}
	catalog.JSON(t, &page)
	seen := map[string]bool{}
	for _, it := range page.Items {
		seen[it.Type] = true
	}
	if len(seen) != 10 || !seen[eventTicketAssigned] {
		t.Fatalf("event types = %v", seen)
	}
}

// I12: an update with {} gives 400 empty_update. A new description keeps the name.
// The same values again give 200 and no new audit entry.
func TestTeams_I12_UpdateMerge(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Alpha")
	wantProblem(t, f.do(t, http.MethodPatch, "/v1/teams/"+tm.ID, map[string]any{}), http.StatusBadRequest, "empty_update")
	resp := f.do(t, http.MethodPatch, "/v1/teams/"+tm.ID, map[string]any{"description": "New"})
	var got team
	resp.JSON(t, &got)
	if resp.Status != http.StatusOK || got.Name != "Alpha" || str(got.Description) != "New" {
		t.Fatalf("status = %d, team = %+v", resp.Status, got)
	}
	again := f.do(t, http.MethodPatch, "/v1/teams/"+tm.ID, map[string]any{"name": "Alpha", "description": "New"})
	var same team
	again.JSON(t, &same)
	if again.Status != http.StatusOK || !same.UpdatedAt.Equal(got.UpdatedAt) {
		t.Fatalf("status = %d, team = %+v", again.Status, same)
	}
	wantProblem(t, f.do(t, http.MethodPatch, "/v1/teams/"+tm.ID, map[string]any{"description": ""}), http.StatusUnprocessableEntity, "validation_failed")
	f.newTeam(t, "Beta")
	wantProblem(t, f.do(t, http.MethodPatch, "/v1/teams/"+tm.ID, map[string]any{"name": "BETA"}), http.StatusConflict, "team_name_taken")
	wantProblem(t, f.do(t, http.MethodPatch, "/v1/teams/"+unknownID, map[string]any{"name": "X"}), http.StatusNotFound, "team_not_found")
	// 1 success entry and 4 refusals. The repeat writes no entry.
	auditOf(t, f.audits, actionTeamUpdate, 5)
	time.Sleep(settle)
	entries := auditOf(t, f.audits, actionTeamUpdate, 5)
	success := 0
	for _, e := range entries {
		if e.Entry.Result == "success" {
			success++
			if fields, _ := e.Entry.Details["changedFields"].([]any); len(fields) != 1 || fields[0] != "description" {
				t.Fatalf("details = %+v", e.Entry.Details)
			}
		}
	}
	if success != 1 || len(entries) != 5 {
		t.Fatalf("entries = %v", onlyActions(entries))
	}
}

// I13: a team with 199 members and 2 concurrent adds. One gives 200 and the other
// gives 409 team_member_limit. The member count is 200.
func TestTeams_I13_MemberLimit(t *testing.T) {
	f := newTeamFixture(t)
	tm := f.newTeam(t, "Big")
	if _, err := f.srv.Pool(t).Exec(context.Background(), `
		INSERT INTO team_members (team_id, principal_id, principal_type, added_at)
		SELECT $1, gen_random_uuid(), 'user', now() FROM generate_series(1, 199)`, tm.ID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]testserver.Response, 2)
	ids := []string{uuid.NewString(), uuid.NewString()}
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = f.addMember(t, tm.ID, ids[i], "user")
		}()
	}
	wg.Wait()
	ok, limit := 0, 0
	for _, r := range results {
		switch r.Status {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			limit++
			wantProblem(t, r, http.StatusConflict, "team_member_limit")
		default:
			t.Fatalf("status = %d, body = %s", r.Status, r.Body)
		}
	}
	if ok != 1 || limit != 1 {
		t.Fatalf("ok = %d, limit = %d, want 1 and 1", ok, limit)
	}
	var got team
	f.do(t, http.MethodGet, "/v1/teams/"+tm.ID, nil).JSON(t, &got)
	if got.MemberCount != 200 {
		t.Fatalf("memberCount = %d, want 200", got.MemberCount)
	}
	wantProblem(t, f.addMember(t, tm.ID, uuid.NewString(), "user"), http.StatusConflict, "team_member_limit")
}

// R7 (round 2): DeleteTeam, AssignTicket, and the reopen of a ticket by
// Tickets_update run at the same time. All commands lock the ticket before the
// team, so no request fails with a deadlock. After each round, no open ticket has
// an assignee and no team.
func TestTeams_R7_ConcurrentDeleteAssignReopen(t *testing.T) {
	f := newTeamFixture(t)
	for round := 0; round < 30; round++ {
		tm := f.newTeam(t, fmt.Sprintf("Race %d %s", round, uuid.NewString()[:8]))
		f.mustAdd(t, tm.ID, f.userID, "user")
		closedTicket := f.newTicket(t)
		f.mustAssign(t, closedTicket.ID, map[string]any{"teamId": tm.ID, "assigneeId": "me"})
		mustPatchTicket(t, f.srv, f.agent, closedTicket.ID, map[string]any{"status": "closed"})
		// The open ticket is in the team already. The assignment of a member
		// locks the ticket, then the team, while the delete locks the tickets
		// of the team.
		openTicket := f.newTicket(t)
		f.mustAssign(t, openTicket.ID, map[string]any{"teamId": tm.ID})

		var (
			wg                           sync.WaitGroup
			start                        = make(chan struct{})
			delResp, assignResp, reopenR testserver.Response
		)
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			delResp = f.do(t, http.MethodDelete, "/v1/teams/"+tm.ID, nil)
		}()
		go func() {
			defer wg.Done()
			<-start
			assignResp = f.assign(t, openTicket.ID, map[string]any{"teamId": tm.ID, "assigneeId": "me"})
		}()
		go func() {
			defer wg.Done()
			<-start
			reopenR = f.do(t, http.MethodPatch, "/v1/tickets/"+closedTicket.ID, map[string]any{"status": "open"})
		}()
		close(start)
		wg.Wait()

		for name, resp := range map[string]testserver.Response{"delete": delResp, "assign": assignResp, "reopen": reopenR} {
			body := strings.ToLower(string(resp.Body))
			if resp.Status >= 500 || strings.Contains(body, "deadlock") || strings.Contains(body, "40p01") {
				t.Fatalf("round %d: %s: status = %d, body = %s", round, name, resp.Status, resp.Body)
			}
		}
		if delResp.Status != http.StatusConflict {
			t.Fatalf("round %d: delete: status = %d, body = %s", round, delResp.Status, delResp.Body)
		}
		if assignResp.Status != http.StatusOK && assignResp.Status != http.StatusUnprocessableEntity {
			t.Fatalf("round %d: assign: status = %d, body = %s", round, assignResp.Status, assignResp.Body)
		}
		if reopenR.Status != http.StatusOK {
			t.Fatalf("round %d: reopen: status = %d, body = %s", round, reopenR.Status, reopenR.Body)
		}
		if n := count(t, f.srv, `SELECT count(*) FROM tickets WHERE id = ANY($1) AND status <> 'closed'
			AND assignee_id IS NOT NULL AND assignee_team_id IS NULL`, []string{closedTicket.ID, openTicket.ID}); n != 0 {
			t.Fatalf("round %d: %d open tickets have an assignee and no team", round, n)
		}
		// A team that is deleted has no ticket. A team that stays has the 409 reason.
		if delResp.Status == http.StatusNoContent {
			if n := count(t, f.srv, `SELECT count(*) FROM tickets WHERE assignee_team_id = $1`, tm.ID); n != 0 {
				t.Fatalf("round %d: %d tickets of a deleted team", round, n)
			}
		}
	}
}

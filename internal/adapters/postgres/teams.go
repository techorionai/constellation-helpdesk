package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/teams"
)

// teamNameIndex is the name of the unique index of the team name in lower case.
const teamNameIndex = "teams_name_lower_key"

// Teams is the PostgreSQL store of the teams and of their members.
type Teams struct {
	pool *pgxpool.Pool
}

var _ teams.Store = (*Teams)(nil)

// NewTeams makes the store.
func NewTeams(pool *pgxpool.Pool) *Teams { return &Teams{pool: pool} }

// wrapTeam maps an error of the driver. An unavailable store gives
// teams.ErrUnavailable. Each other error is a failure of the service.
func wrapTeam(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, teams.ErrUnavailable, err)
}

// nameTaken tells whether err is a violation of the unique index of the name.
func nameTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == teamNameIndex
}

// Unavailable tells whether err means that the store cannot serve requests.
func (r *Teams) Unavailable(err error) bool { return unavailable(err) }

const teamColumns = `t.id, t.name, t.description, t.created_at, t.updated_at,
	(SELECT count(*) FROM team_members m WHERE m.team_id = t.id)`

func scanTeam(row pgx.Row) (domain.Team, error) {
	var t domain.Team
	if err := row.Scan(&t.ID, &t.Name, &t.Description, &t.CreatedAt, &t.UpdatedAt, &t.MemberCount); err != nil {
		return domain.Team{}, err
	}
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, nil
}

func teamResult(t domain.Team, err error, op string) (domain.Team, error) {
	switch {
	case err == nil:
		return t, nil
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Team{}, teams.ErrNotFound
	default:
		return domain.Team{}, wrapTeam(op, err)
	}
}

// Insert adds a team.
func (r *Teams) Insert(ctx context.Context, t domain.Team) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx,
		`INSERT INTO teams (id, name, description, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)`,
		t.ID, t.Name, t.Description, t.CreatedAt, t.UpdatedAt)
	if nameTaken(err) {
		return teams.ErrNameTaken
	}
	return wrapTeam("insert team", err)
}

// Get returns a team with its member count.
func (r *Teams) Get(ctx context.Context, id string) (domain.Team, error) {
	t, err := scanTeam(clientpg.Conn(ctx, r.pool).QueryRow(ctx, `SELECT `+teamColumns+` FROM teams t WHERE t.id = $1`, id))
	return teamResult(t, err, "get team")
}

// GetForUpdate locks the row of a team, then reads the team with its member
// count. The lock and the read are two statements. A statement that waits for a
// lock keeps the snapshot of its start, so one statement with the lock and the
// count could give a count that is out of date after the wait.
func (r *Teams) GetForUpdate(ctx context.Context, id string) (domain.Team, error) {
	conn := clientpg.Conn(ctx, r.pool)
	var locked string
	if err := conn.QueryRow(ctx, `SELECT id FROM teams WHERE id = $1 FOR UPDATE`, id).Scan(&locked); err != nil {
		_, err = teamResult(domain.Team{}, err, "lock team")
		return domain.Team{}, err
	}
	t, err := scanTeam(conn.QueryRow(ctx, `SELECT `+teamColumns+` FROM teams t WHERE t.id = $1`, id))
	return teamResult(t, err, "read locked team")
}

// TeamForShare reads a team row with a share lock.
func (r *Teams) TeamForShare(ctx context.Context, id string) (domain.Team, error) {
	t, err := scanTeam(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+teamColumns+` FROM teams t WHERE t.id = $1 FOR SHARE OF t`, id))
	return teamResult(t, err, "share lock team")
}

// Update writes the changeable fields of a team.
func (r *Teams) Update(ctx context.Context, t domain.Team) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx,
		`UPDATE teams SET name = $2, description = $3, updated_at = $4 WHERE id = $1`,
		t.ID, t.Name, t.Description, t.UpdatedAt)
	if nameTaken(err) {
		return teams.ErrNameTaken
	}
	return wrapTeam("update team", err)
}

// Delete removes a team. The members go with it by the foreign key.
func (r *Teams) Delete(ctx context.Context, id string) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `DELETE FROM teams WHERE id = $1`, id)
	return wrapTeam("delete team", err)
}

// List returns a page of teams in the order of the name in lower case, compared
// by code point, then the ID.
func (r *Teams) List(ctx context.Context, after *teams.Cursor, limit int) ([]domain.Team, error) {
	query := `SELECT ` + teamColumns + ` FROM teams t`
	var args []any
	if after != nil {
		args = append(args, after.Name, after.ID)
		query += ` WHERE (lower(t.name) COLLATE "C", t.id) > (lower($1::text) COLLATE "C", $2::uuid)`
	}
	args = append(args, limit)
	query += ` ORDER BY lower(t.name) COLLATE "C", t.id LIMIT $` + strconv.Itoa(len(args))
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, wrapTeam("list teams", err)
	}
	defer rows.Close()
	out := []domain.Team{}
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, wrapTeam("scan team", err)
		}
		out = append(out, t)
	}
	return out, wrapTeam("list teams", rows.Err())
}

func scanMember(row pgx.Row) (domain.TeamMember, error) {
	var m domain.TeamMember
	var typ string
	if err := row.Scan(&m.TeamID, &m.PrincipalID, &typ, &m.AddedAt); err != nil {
		return domain.TeamMember{}, err
	}
	m.PrincipalType, m.AddedAt = domain.TeamPrincipalType(typ), m.AddedAt.UTC()
	return m, nil
}

func (r *Teams) memberRows(ctx context.Context, op, query string, args ...any) ([]domain.TeamMember, error) {
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, wrapTeam(op, err)
	}
	defer rows.Close()
	out := []domain.TeamMember{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, wrapTeam(op, err)
		}
		out = append(out, m)
	}
	return out, wrapTeam(op, rows.Err())
}

// Members returns all members of a team.
func (r *Teams) Members(ctx context.Context, teamID string) ([]domain.TeamMember, error) {
	return r.memberRows(ctx, "list team members",
		`SELECT team_id, principal_id, principal_type, added_at FROM team_members WHERE team_id = $1 ORDER BY added_at, principal_id`, teamID)
}

// Member returns one member of a team.
func (r *Teams) Member(ctx context.Context, teamID, principalID string) (domain.TeamMember, error) {
	m, err := scanMember(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT team_id, principal_id, principal_type, added_at FROM team_members WHERE team_id = $1 AND principal_id = $2`,
		teamID, principalID))
	switch {
	case err == nil:
		return m, nil
	case errors.Is(err, pgx.ErrNoRows):
		return domain.TeamMember{}, teams.ErrMemberNotFound
	default:
		return domain.TeamMember{}, wrapTeam("get team member", err)
	}
}

// PrincipalType locks the principal for the transaction with an advisory lock,
// so that two adds of the same principal to two teams run one after the other.
// Then it reads the type of the principal in any team.
func (r *Teams) PrincipalType(ctx context.Context, principalID string) (domain.TeamPrincipalType, bool, error) {
	conn := clientpg.Conn(ctx, r.pool)
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('team_member:' || $1::text, 0))`, principalID); err != nil {
		return "", false, wrapTeam("lock team principal", err)
	}
	var typ string
	err := conn.QueryRow(ctx, `SELECT principal_type FROM team_members WHERE principal_id = $1 LIMIT 1`, principalID).Scan(&typ)
	switch {
	case err == nil:
		return domain.TeamPrincipalType(typ), true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return "", false, nil
	default:
		return "", false, wrapTeam("read team principal type", err)
	}
}

// AddMember adds a member.
func (r *Teams) AddMember(ctx context.Context, m domain.TeamMember) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx,
		`INSERT INTO team_members (team_id, principal_id, principal_type, added_at) VALUES ($1, $2, $3, $4)`,
		m.TeamID, m.PrincipalID, string(m.PrincipalType), m.AddedAt)
	return wrapTeam("add team member", err)
}

// RemoveMember removes a member.
func (r *Teams) RemoveMember(ctx context.Context, teamID, principalID string) error {
	tag, err := clientpg.Conn(ctx, r.pool).Exec(ctx,
		`DELETE FROM team_members WHERE team_id = $1 AND principal_id = $2`, teamID, principalID)
	if err != nil {
		return wrapTeam("remove team member", err)
	}
	if tag.RowsAffected() == 0 {
		return teams.ErrMemberNotFound
	}
	return nil
}

// MembersFor returns the first member row of a principal, in the order
// added_at, team_id, with a share lock. A non-empty teamID limits the row to
// that team. It locks one row only. Without LIMIT 1, a call with no team
// would lock the rows of the principal in all teams.
func (r *Teams) MembersFor(ctx context.Context, principalID, teamID string) ([]domain.TeamMember, error) {
	query := `SELECT team_id, principal_id, principal_type, added_at FROM team_members WHERE principal_id = $1`
	args := []any{principalID}
	if teamID != "" {
		query += ` AND team_id = $2`
		args = append(args, teamID)
	}
	return r.memberRows(ctx, "read member rows", query+` ORDER BY added_at, team_id LIMIT 1 FOR SHARE`, args...)
}

// LockTickets locks the tickets of a team with FOR UPDATE. A concurrent
// change of one of these tickets waits until the transaction ends.
func (r *Teams) LockTickets(ctx context.Context, teamID string) error {
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx,
		`SELECT id FROM tickets WHERE assignee_team_id = $1 ORDER BY id FOR UPDATE`, teamID)
	if err != nil {
		return wrapTeam("lock tickets of a team", err)
	}
	rows.Close()
	return wrapTeam("lock tickets of a team", rows.Err())
}

// OpenTicketCount counts the tickets of a team that are not closed.
func (r *Teams) OpenTicketCount(ctx context.Context, teamID string) (int, error) {
	var n int
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT count(*) FROM tickets WHERE assignee_team_id = $1 AND status <> 'closed'`, teamID).Scan(&n)
	return n, wrapTeam("count open tickets of a team", err)
}

// ClearClosedTickets removes the assignment of the closed tickets of a team.
func (r *Teams) ClearClosedTickets(ctx context.Context, teamID string) (int, error) {
	tag, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE tickets SET assignee_team_id = NULL, assignee_id = NULL, assignee_type = NULL, assigned_at = NULL
		WHERE assignee_team_id = $1 AND status = 'closed'`, teamID)
	if err != nil {
		return 0, wrapTeam("clear closed tickets of a team", err)
	}
	return int(tag.RowsAffected()), nil
}

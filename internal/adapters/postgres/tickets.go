package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/tickets"
)

// foreignKeyViolation is the PostgreSQL error code of a foreign key violation.
const foreignKeyViolation = "23503"

// customerKey is the name of the foreign key from a ticket to its customer.
const customerKey = "tickets_customer_id_fkey"

// assigneeTeamKey is the name of the foreign key from a ticket to its team.
const assigneeTeamKey = "tickets_assignee_team_id_fkey"

// Tickets is the PostgreSQL repository of the tickets.
type Tickets struct {
	pool *pgxpool.Pool
}

var _ tickets.Repository = (*Tickets)(nil)

// NewTickets makes the repository.
func NewTickets(pool *pgxpool.Pool) *Tickets { return &Tickets{pool: pool} }

// wrapTicket maps an error of the driver. An unavailable store gives
// tickets.ErrUnavailable. Each other error is a failure of the service.
func wrapTicket(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, tickets.ErrUnavailable, err)
}

// teamUnknown tells whether err is a violation of the foreign key from the
// assignment of the ticket to the team.
func teamUnknown(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == assigneeTeamKey
}

// customerUnknown tells whether err is a violation of the foreign key from the
// ticket to the customer.
func customerUnknown(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == customerKey
}

// Unavailable tells whether err means that the store cannot serve requests.
func (r *Tickets) Unavailable(err error) bool { return unavailable(err) }

const ticketColumns = `id, number, subject, description, status, priority, channel, customer_id, created_at, updated_at,
	sla_tracked, first_response_due_at, first_responded_at, first_response_breached_at, resolution_due_at, resolved_at,
	resolution_breached_at, sla_paused_at, sla_paused_seconds, assignee_team_id, assignee_id, assignee_type, assigned_at`

func scanTicket(row pgx.Row) (domain.Ticket, error) {
	var t domain.Ticket
	var status, priority, channel string
	var teamID, assigneeID, assigneeType *string
	var assignedAt *time.Time
	s := &t.Sla
	if err := row.Scan(&t.ID, &t.Number, &t.Subject, &t.Description, &status, &priority, &channel, &t.CustomerID, &t.CreatedAt, &t.UpdatedAt,
		&s.Tracked, &s.FirstResponseDueAt, &s.FirstRespondedAt, &s.FirstResponseBreachedAt, &s.ResolutionDueAt, &s.ResolvedAt,
		&s.ResolutionBreachedAt, &s.PausedAt, &s.PausedSeconds, &teamID, &assigneeID, &assigneeType, &assignedAt); err != nil {
		return domain.Ticket{}, err
	}
	t.Status, t.Priority = domain.TicketStatus(status), domain.TicketPriority(priority)
	t.Channel = domain.TicketChannel(channel)
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	s.FirstResponseDueAt, s.FirstRespondedAt, s.FirstResponseBreachedAt = utcPtr(s.FirstResponseDueAt), utcPtr(s.FirstRespondedAt), utcPtr(s.FirstResponseBreachedAt)
	s.ResolutionDueAt, s.ResolvedAt, s.ResolutionBreachedAt = utcPtr(s.ResolutionDueAt), utcPtr(s.ResolvedAt), utcPtr(s.ResolutionBreachedAt)
	s.PausedAt = utcPtr(s.PausedAt)
	if assignedAt != nil {
		a := domain.Assignment{AssignedAt: assignedAt.UTC()}
		if teamID != nil {
			a.TeamID = *teamID
		}
		if assigneeID != nil {
			a.AssigneeID = *assigneeID
		}
		if assigneeType != nil {
			a.AssigneeType = domain.TeamPrincipalType(*assigneeType)
		}
		t.Assignment = &a
	}
	return t, nil
}

// Insert adds a ticket and returns its number. It joins the transaction in the
// context. The database sets the number.
func (r *Tickets) Insert(ctx context.Context, t domain.Ticket) (int64, error) {
	var number int64
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO tickets (id, subject, description, status, priority, channel, customer_id, created_at, updated_at,
			sla_tracked, first_response_due_at, first_responded_at, first_response_breached_at, resolution_due_at, resolved_at,
			resolution_breached_at, sla_paused_at, sla_paused_seconds)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING number`,
		t.ID, t.Subject, t.Description, string(t.Status), string(t.Priority), string(channelOrDefault(t.Channel)), t.CustomerID, t.CreatedAt, t.UpdatedAt,
		t.Sla.Tracked, t.Sla.FirstResponseDueAt, t.Sla.FirstRespondedAt, t.Sla.FirstResponseBreachedAt, t.Sla.ResolutionDueAt,
		t.Sla.ResolvedAt, t.Sla.ResolutionBreachedAt, t.Sla.PausedAt, t.Sla.PausedSeconds).Scan(&number)
	switch {
	case err == nil:
		return number, nil
	case customerUnknown(err):
		return 0, tickets.ErrCustomerUnknown
	default:
		return 0, wrapTicket("insert ticket", err)
	}
}

// GetForUpdate returns a ticket and locks its row.
func (r *Tickets) GetForUpdate(ctx context.Context, id string) (domain.Ticket, error) {
	t, err := scanTicket(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = $1 FOR UPDATE`, id))
	return ticketResult(t, err, "lock ticket")
}

// Update writes the changeable fields of a ticket and its SLA state.
func (r *Tickets) Update(ctx context.Context, t domain.Ticket) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE tickets SET subject = $2, description = $3, status = $4, priority = $5, updated_at = $6,
			first_response_due_at = $7, first_responded_at = $8, first_response_breached_at = $9, resolution_due_at = $10,
			resolved_at = $11, resolution_breached_at = $12, sla_paused_at = $13, sla_paused_seconds = $14
		WHERE id = $1`,
		t.ID, t.Subject, t.Description, string(t.Status), string(t.Priority), t.UpdatedAt,
		t.Sla.FirstResponseDueAt, t.Sla.FirstRespondedAt, t.Sla.FirstResponseBreachedAt, t.Sla.ResolutionDueAt,
		t.Sla.ResolvedAt, t.Sla.ResolutionBreachedAt, t.Sla.PausedAt, t.Sla.PausedSeconds)
	return wrapTicket("update ticket", err)
}

// UpdateSla writes the SLA state of a ticket. It does not change updated_at.
func (r *Tickets) UpdateSla(ctx context.Context, t domain.Ticket) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE tickets SET first_response_due_at = $2, first_responded_at = $3, first_response_breached_at = $4,
			resolution_due_at = $5, resolved_at = $6, resolution_breached_at = $7, sla_paused_at = $8, sla_paused_seconds = $9
		WHERE id = $1`,
		t.ID, t.Sla.FirstResponseDueAt, t.Sla.FirstRespondedAt, t.Sla.FirstResponseBreachedAt, t.Sla.ResolutionDueAt,
		t.Sla.ResolvedAt, t.Sla.ResolutionBreachedAt, t.Sla.PausedAt, t.Sla.PausedSeconds)
	return wrapTicket("update ticket SLA", err)
}

// UpdateAssignment writes the assignment of a ticket. It does not change
// updated_at. A foreign key violation on the team gives tickets.ErrTeamUnknown.
func (r *Tickets) UpdateAssignment(ctx context.Context, id string, a *domain.Assignment) error {
	var teamID, assigneeID, assigneeType *string
	var assignedAt *time.Time
	if a != nil {
		if a.TeamID != "" {
			teamID = &a.TeamID
		}
		if a.AssigneeID != "" {
			assigneeID = &a.AssigneeID
			t := string(a.AssigneeType)
			assigneeType = &t
		}
		at := a.AssignedAt
		assignedAt = &at
	}
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE tickets SET assignee_team_id = $2, assignee_id = $3, assignee_type = $4, assigned_at = $5
		WHERE id = $1`, id, teamID, assigneeID, assigneeType, assignedAt)
	if teamUnknown(err) {
		return tickets.ErrTeamUnknown
	}
	return wrapTicket("update ticket assignment", err)
}

// Get returns a ticket.
func (r *Tickets) Get(ctx context.Context, id string) (domain.Ticket, error) {
	t, err := scanTicket(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+ticketColumns+` FROM tickets WHERE id = $1`, id))
	return ticketResult(t, err, "get ticket")
}

// List returns a page of tickets, newest first. The filters combine with AND.
func (r *Tickets) List(ctx context.Context, f tickets.Filter, after *tickets.Cursor, limit int) ([]domain.Ticket, error) {
	query := `SELECT ` + ticketColumns + ` FROM tickets`
	var (
		conds []string
		args  []any
	)
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if f.Status != "" {
		add("status = $%d", string(f.Status))
	}
	if f.Priority != "" {
		add("priority = $%d", string(f.Priority))
	}
	if f.CustomerID != "" {
		add("customer_id = $%d", f.CustomerID)
	}
	if f.SlaBreached != nil {
		if *f.SlaBreached {
			conds = append(conds, "(first_response_breached_at IS NOT NULL OR resolution_breached_at IS NOT NULL)")
		} else {
			conds = append(conds, "(first_response_breached_at IS NULL AND resolution_breached_at IS NULL)")
		}
	}
	if f.TeamID != "" {
		add("assignee_team_id = $%d", f.TeamID)
	}
	if f.AssigneeID != "" {
		add("assignee_id = $%d", f.AssigneeID)
	}
	if f.Unassigned {
		conds = append(conds, "assignee_id IS NULL")
	}
	if after != nil {
		args = append(args, after.CreatedAt.UTC().Truncate(time.Microsecond), after.ID)
		conds = append(conds, "(created_at, id) < ($"+strconv.Itoa(len(args)-1)+", $"+strconv.Itoa(len(args))+")")
	}
	for i, c := range conds {
		if i == 0 {
			query += " WHERE " + c
		} else {
			query += " AND " + c
		}
	}
	args = append(args, limit)
	query += " ORDER BY created_at DESC, id DESC LIMIT $" + strconv.Itoa(len(args))
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, wrapTicket("list tickets", err)
	}
	defer rows.Close()
	out := []domain.Ticket{}
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, wrapTicket("scan ticket", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapTicket("list tickets", err)
	}
	return out, nil
}

func ticketResult(t domain.Ticket, err error, op string) (domain.Ticket, error) {
	switch {
	case err == nil:
		return t, nil
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Ticket{}, tickets.ErrNotFound
	default:
		return domain.Ticket{}, wrapTicket(op, err)
	}
}

// channelOrDefault returns the channel of a ticket, or api for a ticket that has
// no channel.
func channelOrDefault(c domain.TicketChannel) domain.TicketChannel {
	if c == "" {
		return domain.ChannelAPI
	}
	return c
}

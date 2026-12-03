package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/sla"
)

// SLA is the PostgreSQL store of the SLA policies and of the due targets.
type SLA struct {
	pool *pgxpool.Pool
}

var _ sla.Store = (*SLA)(nil)

// NewSLA makes the store.
func NewSLA(pool *pgxpool.Pool) *SLA { return &SLA{pool: pool} }

func wrapSLA(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, sla.ErrUnavailable, err)
}

// Unavailable tells whether err means that the store cannot serve requests.
func (r *SLA) Unavailable(err error) bool { return unavailable(err) }

const policyColumns = `priority, first_response_minutes, resolution_minutes, updated_at`

func scanPolicy(row pgx.Row) (domain.SlaPolicy, error) {
	var (
		p        domain.SlaPolicy
		priority string
		first    *int32
		res      *int32
	)
	if err := row.Scan(&priority, &first, &res, &p.UpdatedAt); err != nil {
		return domain.SlaPolicy{}, err
	}
	p.Priority = domain.TicketPriority(priority)
	p.FirstResponseMinutes, p.ResolutionMinutes = minutesPtr(first), minutesPtr(res)
	p.UpdatedAt = p.UpdatedAt.UTC()
	return p, nil
}

func minutesPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	m := int(*v)
	return &m
}

// minutesArg converts a target to a value for an int4 column.
func minutesArg(v *int) *int32 {
	if v == nil {
		return nil
	}
	m := int32(*v) //nolint:gosec // The domain limits the value to 525600.
	return &m
}

// List returns the 4 policies in the order urgent, high, normal, low.
func (r *SLA) List(ctx context.Context) ([]domain.SlaPolicy, error) {
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx, `
		SELECT `+policyColumns+` FROM sla_policies
		ORDER BY CASE priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 WHEN 'normal' THEN 2 ELSE 3 END`)
	if err != nil {
		return nil, wrapSLA("list SLA policies", err)
	}
	defer rows.Close()
	out := []domain.SlaPolicy{}
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, wrapSLA("scan SLA policy", err)
		}
		out = append(out, p)
	}
	return out, wrapSLA("list SLA policies", rows.Err())
}

// Get returns the policy of a priority.
func (r *SLA) Get(ctx context.Context, priority domain.TicketPriority) (domain.SlaPolicy, error) {
	p, err := scanPolicy(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+policyColumns+` FROM sla_policies WHERE priority = $1`, string(priority)))
	return policyResult(p, err, "get SLA policy")
}

// GetForUpdate returns the policy of a priority and locks its row.
func (r *SLA) GetForUpdate(ctx context.Context, priority domain.TicketPriority) (domain.SlaPolicy, error) {
	p, err := scanPolicy(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+policyColumns+` FROM sla_policies WHERE priority = $1 FOR UPDATE`, string(priority)))
	return policyResult(p, err, "lock SLA policy")
}

func policyResult(p domain.SlaPolicy, err error, op string) (domain.SlaPolicy, error) {
	switch {
	case err == nil:
		return p, nil
	case errors.Is(err, pgx.ErrNoRows):
		return domain.SlaPolicy{}, sla.ErrNotFound
	default:
		return domain.SlaPolicy{}, wrapSLA(op, err)
	}
}

// Update writes the targets and the time of a policy.
func (r *SLA) Update(ctx context.Context, p domain.SlaPolicy) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE sla_policies SET first_response_minutes = $2, resolution_minutes = $3, updated_at = $4
		WHERE priority = $1`,
		string(p.Priority), minutesArg(p.FirstResponseMinutes), minutesArg(p.ResolutionMinutes), p.UpdatedAt)
	return wrapSLA("update SLA policy", err)
}

// claimFirstResponse marks the due first response targets. A target is due if the
// ticket has no first response, no resolution, no breach mark, and no reply of an
// agent. The last check keeps a ticket that the previous version replied to from
// a false breach (plan 012 D8).
const claimFirstResponse = `
WITH due AS (
	SELECT id FROM tickets
	WHERE first_response_due_at <= $1 AND first_responded_at IS NULL AND resolved_at IS NULL
		AND first_response_breached_at IS NULL AND status NOT IN ('resolved', 'closed')
		AND NOT EXISTS (SELECT 1 FROM ticket_messages m WHERE m.ticket_id = tickets.id AND m.kind = 'agent_reply')
	ORDER BY first_response_due_at, id
	LIMIT $2
	FOR UPDATE SKIP LOCKED
)
UPDATE tickets t SET first_response_breached_at = $1
FROM due WHERE t.id = due.id
RETURNING t.id, t.number, t.priority, t.first_response_due_at`

// claimResolution marks the due resolution targets. A target is due if the
// ticket has no resolution, no pause, no breach mark, and a status that is not
// pending, resolved, or closed.
const claimResolution = `
WITH due AS (
	SELECT id FROM tickets
	WHERE resolution_due_at <= $1 AND resolved_at IS NULL AND sla_paused_at IS NULL
		AND resolution_breached_at IS NULL AND status NOT IN ('pending', 'resolved', 'closed')
	ORDER BY resolution_due_at, id
	LIMIT $2
	FOR UPDATE SKIP LOCKED
)
UPDATE tickets t SET resolution_breached_at = $1
FROM due WHERE t.id = due.id
RETURNING t.id, t.number, t.priority, t.resolution_due_at`

// ClaimDue marks at most limit due targets as breached and returns them. It
// runs in the transaction of the context.
func (r *SLA) ClaimDue(ctx context.Context, now time.Time, limit int) ([]sla.Due, error) {
	conn := clientpg.Conn(ctx, r.pool)
	out := []sla.Due{}
	for _, c := range []struct {
		query  string
		target domain.SlaTarget
	}{
		{claimFirstResponse, domain.SlaFirstResponse},
		{claimResolution, domain.SlaResolution},
	} {
		left := limit - len(out)
		if left <= 0 {
			break
		}
		rows, err := conn.Query(ctx, c.query, now, left)
		if err != nil {
			return nil, wrapSLA("claim due SLA targets", err)
		}
		for rows.Next() {
			d := sla.Due{Target: c.target}
			var priority string
			if err := rows.Scan(&d.TicketID, &d.Number, &priority, &d.DueAt); err != nil {
				rows.Close()
				return nil, wrapSLA("scan due SLA target", err)
			}
			d.Priority, d.DueAt = domain.TicketPriority(priority), d.DueAt.UTC()
			out = append(out, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, wrapSLA("claim due SLA targets", err)
		}
	}
	return out, nil
}

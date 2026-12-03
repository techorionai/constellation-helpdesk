package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	clientpg "github.com/techorionai/constellation-platform-go/clients/postgres"

	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/messages"
)

// lockNotAvailable is the PostgreSQL error code of a lock timeout.
const lockNotAvailable = "55P03"

// KeyLifetime is the time that the service keeps a key row of a reply.
const KeyLifetime = 24 * time.Hour

// Messages is the PostgreSQL repository of the ticket messages.
type Messages struct {
	pool *pgxpool.Pool
}

var _ messages.Repository = (*Messages)(nil)

// NewMessages makes the repository.
func NewMessages(pool *pgxpool.Pool) *Messages { return &Messages{pool: pool} }

func wrapMessage(op string, err error) error {
	if err == nil {
		return nil
	}
	if !unavailable(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	return fmt.Errorf("%s: %w: %w", op, messages.ErrUnavailable, err)
}

// Unavailable tells whether err means that the store cannot serve requests.
func (r *Messages) Unavailable(err error) bool { return unavailable(err) }

// LockTimeout tells whether err is a lock timeout.
func (r *Messages) LockTimeout(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == lockNotAvailable
}

const messageColumns = `id, ticket_id, kind, customer_id, author_id, author_type, act_id, body, body_truncated, sender_verified, attachments,
	message_id_header, delivery_status, failure_code, email_message_id, email_request, accepted_at, attempts,
	next_attempt_at, created_at, updated_at`

func scanMessage(row pgx.Row) (domain.TicketMessage, error) {
	var (
		m                         domain.TicketMessage
		kind                      string
		status, failure           *string
		authorType                *string
		attachments, emailRequest []byte
	)
	if err := row.Scan(&m.ID, &m.TicketID, &kind, &m.CustomerID, &m.AuthorID, &authorType, &m.ActID, &m.Body, &m.BodyTruncated, &m.SenderVerified,
		&attachments, &m.MessageIDHeader, &status, &failure, &m.EmailMessageID, &emailRequest, &m.AcceptedAt,
		&m.Attempts, &m.NextAttemptAt, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return domain.TicketMessage{}, err
	}
	m.Kind = domain.MessageKind(kind)
	if authorType != nil {
		m.AuthorType = domain.AuthorType(*authorType)
	}
	if status != nil {
		m.DeliveryStatus = domain.DeliveryStatus(*status)
	}
	if failure != nil {
		m.FailureCode = domain.FailureCode(*failure)
	}
	m.Attachments = []domain.Attachment{}
	if err := json.Unmarshal(attachments, &m.Attachments); err != nil {
		return domain.TicketMessage{}, fmt.Errorf("read the attachments: %w", err)
	}
	if emailRequest != nil {
		var req domain.EmailRequest
		if err := json.Unmarshal(emailRequest, &req); err != nil {
			return domain.TicketMessage{}, fmt.Errorf("read the email request: %w", err)
		}
		m.EmailRequest = &req
	}
	m.CreatedAt, m.UpdatedAt = m.CreatedAt.UTC(), m.UpdatedAt.UTC()
	m.AcceptedAt, m.NextAttemptAt = utcPtr(m.AcceptedAt), utcPtr(m.NextAttemptAt)
	return m, nil
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func statusArg(s domain.DeliveryStatus) *string {
	if s == "" {
		return nil
	}
	v := string(s)
	return &v
}

func authorTypeArg(a domain.AuthorType) *string {
	if a == "" {
		return nil
	}
	v := string(a)
	return &v
}

func failureArg(c domain.FailureCode) *string {
	if c == "" {
		return nil
	}
	v := string(c)
	return &v
}

// Insert adds a message.
func (r *Messages) Insert(ctx context.Context, m domain.TicketMessage) error {
	attachments, err := json.Marshal(nonNilAttachments(m.Attachments))
	if err != nil {
		return fmt.Errorf("write the attachments: %w", err)
	}
	var emailRequest []byte
	if m.EmailRequest != nil {
		if emailRequest, err = json.Marshal(m.EmailRequest); err != nil {
			return fmt.Errorf("write the email request: %w", err)
		}
	}
	_, err = clientpg.Conn(ctx, r.pool).Exec(ctx, `
		INSERT INTO ticket_messages (id, ticket_id, kind, customer_id, author_id, author_type, act_id, body, body_truncated,
			sender_verified, attachments, message_id_header, delivery_status, failure_code, email_message_id, email_request,
			accepted_at, attempts, next_attempt_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`,
		m.ID, m.TicketID, string(m.Kind), m.CustomerID, m.AuthorID, authorTypeArg(m.AuthorType), m.ActID, m.Body, m.BodyTruncated, m.SenderVerified,
		attachments, m.MessageIDHeader, statusArg(m.DeliveryStatus), failureArg(m.FailureCode), m.EmailMessageID,
		emailRequest, m.AcceptedAt, m.Attempts, m.NextAttemptAt, m.CreatedAt, m.UpdatedAt)
	return wrapMessage("insert message", err)
}

func nonNilAttachments(a []domain.Attachment) []domain.Attachment {
	if a == nil {
		return []domain.Attachment{}
	}
	return a
}

// Get returns a message.
func (r *Messages) Get(ctx context.Context, id string) (domain.TicketMessage, error) {
	m, err := scanMessage(clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT `+messageColumns+` FROM ticket_messages WHERE id = $1`, id))
	switch {
	case err == nil:
		return m, nil
	case errors.Is(err, pgx.ErrNoRows):
		return domain.TicketMessage{}, messages.ErrNotFound
	default:
		return domain.TicketMessage{}, wrapMessage("get message", err)
	}
}

// List returns a page of the messages of a ticket, oldest first.
func (r *Messages) List(ctx context.Context, ticketID string, after *messages.Cursor, limit int) ([]domain.TicketMessage, error) {
	query := `SELECT ` + messageColumns + ` FROM ticket_messages WHERE ticket_id = $1`
	args := []any{ticketID}
	if after != nil {
		args = append(args, after.CreatedAt.UTC().Truncate(time.Microsecond), after.ID)
		query += " AND (created_at, id) > ($2, $3)"
	}
	args = append(args, limit)
	query += " ORDER BY created_at ASC, id ASC LIMIT $" + strconv.Itoa(len(args))
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, wrapMessage("list messages", err)
	}
	defer rows.Close()
	out := []domain.TicketMessage{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, wrapMessage("scan message", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapMessage("list messages", err)
	}
	return out, nil
}

// ThreadHeaders returns the Message-ID header values of the messages of a
// ticket, oldest first.
func (r *Messages) ThreadHeaders(ctx context.Context, ticketID string) ([]domain.ThreadHeader, error) {
	rows, err := clientpg.Conn(ctx, r.pool).Query(ctx, `
		SELECT kind, message_id_header FROM ticket_messages
		WHERE ticket_id = $1 AND message_id_header IS NOT NULL
		ORDER BY created_at ASC, id ASC`, ticketID)
	if err != nil {
		return nil, wrapMessage("read the thread headers", err)
	}
	defer rows.Close()
	var out []domain.ThreadHeader
	for rows.Next() {
		var kind, value string
		if err := rows.Scan(&kind, &value); err != nil {
			return nil, wrapMessage("scan the thread header", err)
		}
		out = append(out, domain.ThreadHeader{Kind: domain.MessageKind(kind), Value: value})
	}
	if err := rows.Err(); err != nil {
		return nil, wrapMessage("read the thread headers", err)
	}
	return out, nil
}

// SetLockTimeout sets lock_timeout for the current transaction.
func (r *Messages) SetLockTimeout(ctx context.Context, d time.Duration) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", d.Milliseconds()))
	return wrapMessage("set the lock timeout", err)
}

// ReserveKey adds the key row. A key row that is older than 24 hours changes to
// the new request.
func (r *Messages) ReserveKey(ctx context.Context, principal, key string, hash []byte, replyID string, now time.Time) (bool, error) {
	tag, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		INSERT INTO reply_idempotency_keys (principal, key, request_hash, reply_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (principal, key) DO UPDATE
		SET request_hash = EXCLUDED.request_hash, reply_id = EXCLUDED.reply_id, created_at = EXCLUDED.created_at
		WHERE reply_idempotency_keys.created_at < $5 - $6::interval`,
		principal, key, hash, replyID, now, fmt.Sprintf("%d seconds", int(KeyLifetime.Seconds())))
	if err != nil {
		return false, wrapMessage("reserve the idempotency key", err)
	}
	return tag.RowsAffected() == 1, nil
}

// GetKey returns a key row.
func (r *Messages) GetKey(ctx context.Context, principal, key string) (messages.KeyRow, error) {
	var row messages.KeyRow
	err := clientpg.Conn(ctx, r.pool).QueryRow(ctx,
		`SELECT request_hash, reply_id FROM reply_idempotency_keys WHERE principal = $1 AND key = $2`,
		principal, key).Scan(&row.RequestHash, &row.ReplyID)
	switch {
	case err == nil:
		return row, nil
	case errors.Is(err, pgx.ErrNoRows):
		return messages.KeyRow{}, messages.ErrNotFound
	default:
		return messages.KeyRow{}, wrapMessage("get the idempotency key", err)
	}
}

// DeleteKeysBefore deletes the old key rows.
func (r *Messages) DeleteKeysBefore(ctx context.Context, t time.Time) (int64, error) {
	tag, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `DELETE FROM reply_idempotency_keys WHERE created_at < $1`, t)
	if err != nil {
		return 0, wrapMessage("delete the idempotency keys", err)
	}
	return tag.RowsAffected(), nil
}

// Claim takes due replies with a lease. FOR UPDATE SKIP LOCKED lets more than
// one worker claim at the same time with no overlap.
func (r *Messages) Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]domain.TicketMessage, error) {
	rows, err := r.pool.Query(ctx, `
		WITH due AS (
			SELECT id FROM ticket_messages
			WHERE delivery_status IN ('pending', 'accepted') AND next_attempt_at <= $1
			ORDER BY next_attempt_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE ticket_messages m
		SET attempts = m.attempts + 1, next_attempt_at = $3, updated_at = $1
		FROM due WHERE m.id = due.id
		RETURNING `+prefixed("m", messageColumns), now, limit, now.Add(lease))
	if err != nil {
		return nil, wrapMessage("claim replies", err)
	}
	defer rows.Close()
	out := []domain.TicketMessage{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, wrapMessage("scan reply", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, wrapMessage("claim replies", err)
	}
	return out, nil
}

// prefixed adds the table alias to each column of a column list.
func prefixed(alias, columns string) string {
	parts := strings.Split(columns, ",")
	for i, c := range parts {
		parts[i] = alias + "." + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}

// UpdateDelivery writes the delivery state of a reply.
func (r *Messages) UpdateDelivery(ctx context.Context, id string, u messages.Update) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE ticket_messages
		SET delivery_status = $2, failure_code = $3, email_message_id = $4, message_id_header = $5,
			accepted_at = $6, attempts = $7, next_attempt_at = $8, updated_at = $9
		WHERE id = $1 AND delivery_status IN ('pending', 'accepted')`,
		id, string(u.Status), failureArg(u.FailureCode), u.EmailMessageID, u.MessageIDHeader, u.AcceptedAt,
		u.Attempts, u.NextAttemptAt, u.UpdatedAt)
	return wrapMessage("update the delivery state", err)
}

// Release gives a claimed reply back.
func (r *Messages) Release(ctx context.Context, id string, now time.Time) error {
	_, err := clientpg.Conn(ctx, r.pool).Exec(ctx, `
		UPDATE ticket_messages
		SET attempts = GREATEST(attempts - 1, 0), next_attempt_at = $2, updated_at = $2
		WHERE id = $1 AND delivery_status IN ('pending', 'accepted')`, id, now)
	return wrapMessage("release the reply", err)
}

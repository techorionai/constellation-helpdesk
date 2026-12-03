ALTER TABLE ticket_messages
    DROP COLUMN act_id,
    DROP COLUMN author_type;

DROP INDEX tickets_sla_breached_created_at_id_idx;
DROP INDEX tickets_resolution_due_idx;
DROP INDEX tickets_first_response_due_idx;

ALTER TABLE tickets
    DROP COLUMN sla_tracked,
    DROP COLUMN sla_paused_seconds,
    DROP COLUMN sla_paused_at,
    DROP COLUMN resolution_breached_at,
    DROP COLUMN resolved_at,
    DROP COLUMN resolution_due_at,
    DROP COLUMN first_response_breached_at,
    DROP COLUMN first_responded_at,
    DROP COLUMN first_response_due_at;

DROP TABLE sla_policies;

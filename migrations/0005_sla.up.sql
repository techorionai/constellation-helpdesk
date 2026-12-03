CREATE TABLE sla_policies (
    priority               text        PRIMARY KEY CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    first_response_minutes integer     NULL CHECK (first_response_minutes BETWEEN 1 AND 525600),
    resolution_minutes     integer     NULL CHECK (resolution_minutes BETWEEN 1 AND 525600),
    updated_at             timestamptz NOT NULL
);

INSERT INTO sla_policies (priority, first_response_minutes, resolution_minutes, updated_at) VALUES
    ('urgent', 60, 480, now()),
    ('high', 240, 1440, now()),
    ('normal', 480, 4320, now()),
    ('low', 1440, 10080, now())
ON CONFLICT (priority) DO NOTHING;

ALTER TABLE tickets
    ADD COLUMN first_response_due_at      timestamptz NULL,
    ADD COLUMN first_responded_at         timestamptz NULL,
    ADD COLUMN first_response_breached_at timestamptz NULL,
    ADD COLUMN resolution_due_at          timestamptz NULL,
    ADD COLUMN resolved_at                timestamptz NULL,
    ADD COLUMN resolution_breached_at     timestamptz NULL,
    ADD COLUMN sla_paused_at              timestamptz NULL,
    ADD COLUMN sla_paused_seconds         bigint      NOT NULL DEFAULT 0,
    ADD COLUMN sla_tracked                boolean     NOT NULL DEFAULT false;

CREATE INDEX tickets_first_response_due_idx ON tickets (first_response_due_at)
    WHERE first_responded_at IS NULL AND resolved_at IS NULL AND first_response_breached_at IS NULL
      AND first_response_due_at IS NOT NULL;

CREATE INDEX tickets_resolution_due_idx ON tickets (resolution_due_at)
    WHERE resolved_at IS NULL AND sla_paused_at IS NULL AND resolution_breached_at IS NULL
      AND resolution_due_at IS NOT NULL;

CREATE INDEX tickets_sla_breached_created_at_id_idx ON tickets (created_at DESC, id DESC)
    WHERE first_response_breached_at IS NOT NULL OR resolution_breached_at IS NOT NULL;

ALTER TABLE ticket_messages
    ADD COLUMN author_type text NULL CHECK (author_type IN ('user', 'agent', 'service', 'workflow')),
    ADD COLUMN act_id      text NULL;

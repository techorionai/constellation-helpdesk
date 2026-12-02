ALTER TABLE tickets ADD COLUMN channel text NOT NULL DEFAULT 'api'
    CONSTRAINT tickets_channel_check CHECK (channel IN ('api', 'email'));

CREATE TABLE ticket_messages (
    id                uuid        PRIMARY KEY,
    ticket_id         uuid        NOT NULL REFERENCES tickets (id),
    kind              text        NOT NULL CHECK (kind IN ('customer_email', 'agent_reply')),
    customer_id       uuid        NULL REFERENCES customers (id),
    author_id         text        NULL,
    body              text        NOT NULL,
    body_truncated    boolean     NOT NULL DEFAULT false,
    sender_verified   boolean     NULL,
    attachments       jsonb       NOT NULL DEFAULT '[]',
    message_id_header text        NULL,
    delivery_status   text        NULL CHECK (delivery_status IN ('pending', 'accepted', 'sent', 'failed')),
    failure_code      text        NULL,
    email_message_id  uuid        NULL,
    email_request     jsonb       NULL,
    accepted_at       timestamptz NULL,
    attempts          integer     NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz NULL,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL,
    CONSTRAINT ticket_messages_customer_email_check CHECK (
        kind <> 'customer_email' OR (customer_id IS NOT NULL AND delivery_status IS NULL)),
    CONSTRAINT ticket_messages_agent_reply_check CHECK (
        kind <> 'agent_reply' OR (author_id IS NOT NULL AND delivery_status IS NOT NULL AND email_request IS NOT NULL))
);

CREATE INDEX ticket_messages_ticket_idx ON ticket_messages (ticket_id, created_at, id);

CREATE INDEX ticket_messages_message_id_header_idx ON ticket_messages (message_id_header)
    WHERE message_id_header IS NOT NULL;

CREATE INDEX ticket_messages_due_idx ON ticket_messages (next_attempt_at)
    WHERE delivery_status IN ('pending', 'accepted');

CREATE TABLE reply_idempotency_keys (
    principal    text        NOT NULL,
    key          text        NOT NULL,
    request_hash bytea       NOT NULL,
    reply_id     uuid        NOT NULL REFERENCES ticket_messages (id) DEFERRABLE INITIALLY DEFERRED,
    created_at   timestamptz NOT NULL,
    PRIMARY KEY (principal, key)
);

CREATE INDEX reply_idempotency_keys_created_idx ON reply_idempotency_keys (created_at);

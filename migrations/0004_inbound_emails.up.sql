CREATE TABLE inbound_emails (
    inbound_message_id uuid        PRIMARY KEY,
    event_id           text        NOT NULL,
    outcome            text        NOT NULL,
    ticket_id          uuid        NULL,
    message_id         uuid        NULL,
    processed_at       timestamptz NOT NULL
);

CREATE INDEX inbound_emails_processed_at_idx ON inbound_emails (processed_at);

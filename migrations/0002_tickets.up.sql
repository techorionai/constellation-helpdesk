CREATE TABLE tickets (
    id          uuid        PRIMARY KEY,
    number      bigint      GENERATED ALWAYS AS IDENTITY,
    subject     text        NOT NULL,
    description text        NULL,
    status      text        NOT NULL,
    priority    text        NOT NULL,
    customer_id uuid        NOT NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    CONSTRAINT tickets_number_key UNIQUE (number),
    CONSTRAINT tickets_status_check CHECK (status IN ('open', 'pending', 'resolved', 'closed')),
    CONSTRAINT tickets_priority_check CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    CONSTRAINT tickets_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers (id)
);

CREATE INDEX tickets_created_at_id_idx ON tickets (created_at DESC, id DESC);

CREATE INDEX tickets_status_created_at_id_idx ON tickets (status, created_at DESC, id DESC);

CREATE INDEX tickets_priority_created_at_id_idx ON tickets (priority, created_at DESC, id DESC);

CREATE INDEX tickets_customer_id_created_at_id_idx ON tickets (customer_id, created_at DESC, id DESC);

CREATE TABLE customers (
    id          uuid        PRIMARY KEY,
    name        text        NOT NULL,
    email       text        NOT NULL,
    email_lower text        NOT NULL,
    phone       text        NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL
);

CREATE UNIQUE INDEX customers_email_lower_key ON customers (email_lower);

CREATE INDEX customers_created_at_id_idx ON customers (created_at DESC, id DESC);

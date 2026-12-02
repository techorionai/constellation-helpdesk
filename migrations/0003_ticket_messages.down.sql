DROP TABLE reply_idempotency_keys;

DROP TABLE ticket_messages;

ALTER TABLE tickets DROP COLUMN channel;

ALTER TABLE tickets DROP CONSTRAINT tickets_channel_check,
    ADD CONSTRAINT tickets_channel_check CHECK (channel IN ('api', 'email', 'web'));
ALTER TABLE ticket_messages DROP CONSTRAINT ticket_messages_kind_check,
    ADD CONSTRAINT ticket_messages_kind_check CHECK (kind IN ('customer_email', 'agent_reply', 'customer_web'));
ALTER TABLE ticket_messages ADD CONSTRAINT ticket_messages_customer_web_check CHECK (
    kind <> 'customer_web' OR (customer_id IS NOT NULL AND delivery_status IS NULL AND sender_verified = false
        AND author_id IS NULL AND email_request IS NULL AND author_type IS NULL AND act_id IS NULL));
CREATE INDEX tickets_channel_created_at_idx ON tickets (channel, created_at);

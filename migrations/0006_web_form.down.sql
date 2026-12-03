DROP INDEX tickets_channel_created_at_idx;
ALTER TABLE ticket_messages DROP CONSTRAINT ticket_messages_customer_web_check;
ALTER TABLE ticket_messages DROP CONSTRAINT ticket_messages_kind_check,
    ADD CONSTRAINT ticket_messages_kind_check CHECK (kind IN ('customer_email', 'agent_reply'));
ALTER TABLE tickets DROP CONSTRAINT tickets_channel_check,
    ADD CONSTRAINT tickets_channel_check CHECK (channel IN ('api', 'email'));

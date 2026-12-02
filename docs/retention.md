# Retention

The service runs 5 retention jobs with the runner of platform-go. A job takes an advisory lock, so only one instance runs a tick at a time.

| Job | Deletes | Default period | Variables |
| --- | ------- | -------------- | --------- |
| `outbox` | Published rows of `platform_outbox`. | `72h` | `HELPDESK_RETENTION__OUTBOX__*` |
| `event_stream` | Entries of `events.stream:helpdesk` that are older than the period. | `72h` | `HELPDESK_RETENTION__EVENT_STREAM__*` |
| `audit_outbox` | Published rows of `platform_audit_outbox`. | `168h` (7 days) | `HELPDESK_RETENTION__AUDIT_OUTBOX__*` |
| `audit_stream` | Entries of `audit.stream:helpdesk` that are older than the period. | `168h` (7 days) | `HELPDESK_RETENTION__AUDIT_STREAM__*` |
| `inbound_log` | Rows of the table `inbound_emails` (the processed log of the inbound email path) that are older than the period. | `168h` (7 days) | `HELPDESK_RETENTION__INBOUND_LOG__*` |

Each job has the variables `PERIOD`, `INTERVAL` (default `1h`, `1m` or more), and `BATCH_SIZE` (default `1000`, `1` to `100000`). A `PERIOD` of `0` uses the default period of the job.

A table job keeps the rows that the relay did not publish. The outbox lag gauge `constellation.outbox.lag` shows them.

A stream trim also removes entries that a consumer did not read. Use a period that is longer than the longest stop of a consumer. The audit period is longer than the event period, so an operator has more time to fix a stopped audit service.

The period of `inbound_log` must be `72h` or more. The service does not start with a smaller value. The stream of the email service keeps an event for 72 hours, and the stream can deliver the event again while it keeps it. A log row must stay while this is possible. Else a second delivery makes a second ticket. The default of 7 days gives a safe margin.

## Business data

The service does not delete business data. The customer rows stay until a later version gives a rule for them (VISION section 15).

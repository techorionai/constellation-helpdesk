# Architecture

The helpdesk service keeps customers, tickets, and the messages of tickets. It sends the replies of agents by email through the email service. A person, an agent, or a script calls the API of the contract in `constellation-contracts`. See sections 4, 5.1, 6, 7, and 9 of `VISION.md` in the planner repository.

## Layout

The code follows the hexagonal architecture guide of the planner repository.

| Folder | Content |
| ------ | ------- |
| `cmd/helpdesk/` | `main.go` (`serve`) and `healthcheck.go`. |
| `api/openapi/` | Copy of the OpenAPI file, of the permission manifest, and of the event type file from `constellation-contracts`. `CONTRACTS_VERSION` gives the release tag. |
| `internal/domain/` | The rules of a customer, of a ticket, and of a message (the reply checks, the subject and the thread rules, and the delivery rules), the rules of an inbound email (`inbound.go`: the sender checks, the thread search, the limits, and the body rules), the converter from HTML to text (`htmltext.go`), the SLA rules (`sla.go`), the changed fields, and the event data. It imports the standard library and the HTML tokenizer of `golang.org/x/net/html`. |
| `internal/ports/customers/` | The port of the customer store. |
| `internal/ports/tickets/` | The port of the ticket store. |
| `internal/ports/sla/` | The port of the store of the SLA policies and of the claim of the due SLA targets. |
| `internal/ports/messages/` | The port of the store of the messages and of the idempotency keys of the replies. |
| `internal/ports/inboundmail/` | The port that reads an inbound message of the email service (`Get`) and its errors. |
| `internal/ports/inbound/` | The port of the store of the inbound path: the processed log, the thread lookups, and the counts of the limits. |
| `internal/ports/mailer/` | The port of the email service (`Send` and `Get`). The domain does not import the email client. |
| `internal/adapters/postgres/` | The PostgreSQL adapter of the customer port, the ticket port, the message port, the SLA store, and the inbound store. |
| `internal/adapters/emailservice/` | The adapter of the mailer port. It uses two clients of `clients/email` of platform-go: one with the scope `email:message:send` and one with the scope `email:message:read`. A reader of inbound messages (`inbound.go`) implements the port `inboundmail` with a third client that has only the scope `email:inbound:read`. |
| `internal/app/commands/` | The use cases `CreateCustomer`, `UpdateCustomer`, `CreateTicket`, `UpdateTicket`, `ReplyToTicket`, `UpdateSlaPolicy`, and `ReceiveInboundEmail`, and the writer of the audit entries of refused requests. |
| `internal/app/queries/` | The use cases `GetCustomer`, `LookupCustomer`, `ListCustomers`, `GetTicket`, `ListTickets`, `ListTicketMessages`, and `ListSlaPolicies`, and the page token. |
| `internal/handlers/worker/inbound/` | The handler of the consumer of the stream of the email service. It decodes the event `email.inbound.received`, calls `ReceiveInboundEmail`, and maps the errors of the read. |
| `internal/app/workers/` | The reply worker. It sends the pending replies through the email service and reads the `Message-ID` of the sent emails. The SLA worker (`sla.go`) marks the SLA targets that are late and writes the event `helpdesk.sla.breached`. See `sla.md`. |
| `internal/handlers/http/` | The HTTP handlers, the scope table, and the error map. |
| `internal/handlers/http/gen/` | The generated server code. |
| `internal/handlers/web/` | The handler that serves the web UI: the files, the fallback to `index.html`, `/config.json`, and the security headers. It does not call the application layer. |
| `web/` | The single-page app (npm project) and the embed of its build with the build tag `webui`. See `web-ui.md`. |
| `internal/handlers/mcp/` | The MCP tools, the schemas of the tools from the OpenAPI file, the error map, the hooks for refused calls, and the link templates. |
| `internal/services/` | The composition root: startup, shutdown, readiness. |
| `internal/config/` | The configuration. |
| `migrations/` | The SQL migrations. |
| `resources/test/` | The test helpers (the mock of the port, the test server, the test environment) and the lint and image tests. |

The depguard rules of `.golangci.yml` check the layers. The lint test in `resources/test/lint` tests the rules.

## Routes

| Route | Operation | Scope |
| ----- | --------- | ----- |
| `GET /v1/customers` | `Customers_list` | `helpdesk:customer:read` |
| `POST /v1/customers` | `Customers_create` | `helpdesk:customer:write` |
| `GET /v1/customers/{customerId}` | `Customers_get` | `helpdesk:customer:read` |
| `PATCH /v1/customers/{customerId}` | `Customers_update` | `helpdesk:customer:write` |
| `POST /v1/customers:lookup` | `Customers_lookup` | `helpdesk:customer:read` |
| `GET /v1/tickets` | `Tickets_list` | `helpdesk:ticket:read` |
| `POST /v1/tickets` | `Tickets_create` | `helpdesk:ticket:write` |
| `GET /v1/tickets/{ticketId}` | `Tickets_get` | `helpdesk:ticket:read` |
| `PATCH /v1/tickets/{ticketId}` | `Tickets_update` | `helpdesk:ticket:write` |
| `GET /v1/tickets/{ticketId}/messages` | `TicketMessages_list` | `helpdesk:ticket:read` |
| `POST /v1/tickets/{ticketId}/replies` | `TicketMessages_reply` | `helpdesk:ticket:reply` |
| `GET /v1/sla-policies` | `SlaPolicies_list` | `helpdesk:ticket:read` |
| `PUT /v1/sla-policies/{priority}` | `SlaPolicies_update` | `helpdesk:sla_policy:write` |
| `PUT /v1/tickets/{ticketId}/assignment` | `Tickets_assign` | `helpdesk:ticket:write` |
| `GET /v1/teams` | `Teams_list` | `helpdesk:ticket:read` |
| `POST /v1/teams` | `Teams_create` | `helpdesk:team:write` |
| `GET /v1/teams/{teamId}` | `Teams_get` | `helpdesk:ticket:read` |
| `PATCH /v1/teams/{teamId}` | `Teams_update` | `helpdesk:team:write` |
| `DELETE /v1/teams/{teamId}` | `Teams_delete` | `helpdesk:team:write` |
| `GET /v1/teams/{teamId}/members` | `TeamMembers_list` | `helpdesk:ticket:read` |
| `PUT /v1/teams/{teamId}/members/{principalId}` | `TeamMembers_add` | `helpdesk:team:write` |
| `DELETE /v1/teams/{teamId}/members/{principalId}` | `TeamMembers_remove` | `helpdesk:team:write` |

The public listener has these other routes: `/mcp` and `/.well-known/oauth-protected-resource/mcp` (MCP), and `/` (the web UI). The REST handler owns `/v1/` and `/v1`. A path under `/.well-known/` that has no handler gives a 404 of the UI handler, not HTML. See `web-ui.md`.

The scope table reads the `x-required-scopes` value of each operation from the embedded OpenAPI file. A `/v1` route with no entry gives 500 (fail closed). A route that changes data is a route with a scope of the write scope list: `helpdesk:ticket:write`, `helpdesk:customer:write`, `helpdesk:ticket:reply`, `helpdesk:sla_policy:write`, and `helpdesk:team:write`. Each such route has audit data. The start fails if one has none.

## The public routes

The 2 operations of the web form have no token. The REST handler gives them a route of their own, `/v1/public/web-form/`, before the token check. See `web-form.md`.

| Route | Operation |
| ----- | --------- |
| `POST /v1/public/web-form/challenges` | `WebForm_createChallenge` |
| `POST /v1/public/web-form/submissions` | `WebForm_submit` |

These operations are not in the scope table and not in the audit routes. The scope table skips an operation with `x-public-operation: true` only if its ID is in a list in the code (`WebForm_createChallenge` and `WebForm_submit`). The start fails for another operation with the extension. The start also fails for an operation with `x-public-operation` and `x-required-scopes`, or with `x-public-operation` and a security requirement (an empty requirement `{}` is allowed), or with a path that is not under `/v1/public/`. All other `/v1/` routes keep the token check. The chain of the public route is `otelhttp`, `requestid`, and `clientinfo`, then the security headers (`Cache-Control: no-store`, `Pragma: no-cache`, `X-Content-Type-Options: nosniff`), then CORS, then the handler. The IP limit and the audit entries use the client IP address of `clientinfo`. The operations have no MCP tool.

## The MCP route

The route `/mcp` and the route `/.well-known/oauth-protected-resource/mcp` are on the public listener. They are outside the scope table of the REST server. The package `mcpserver` of platform-go checks the token and the scopes of each tool. Each tool calls the same command or query as the REST handler. The chain is `otelhttp`, `requestid`, `clientinfo`, and then the `mcpserver` handler. See `mcp.md`.

## Tokens

The service accepts JWT access tokens and personal API tokens. `auth.ByFormat` selects the verifier. A token with the prefix `cpat_` goes to introspection at the identity service (the revocation listener removes a revoked token from the cache within seconds, and the cache time of 60 seconds or less is the upper limit only). Each other token goes to the JWT verifier. Both verifiers require the audience `helpdesk`. The code sets this audience. The operator cannot change it.

## Startup order

1. Load the config. Set up telemetry with the service name `helpdesk`. Build the scope table from the embedded OpenAPI file. Load the manifest and the event type file. A wrong file stops the start.
2. Connect PostgreSQL and Valkey. Start the admin server. `/readyz` is 503.
3. Run the migrations with the advisory lock. The order is the outbox set (table `platform_outbox`), the audit outbox set (table `platform_audit_outbox`), and then the own set.
4. Start the event relay, the audit relay, the retention runner, and the revocation listener in goroutines. The listener reads `events.stream:identity` and removes the cached result of a revoked API token. The readiness does not depend on the listener. If the listener cannot read the stream, it logs a warning and tries again.
5. Publish the manifest to identity, and register the event types with the events service, in the background. The two checks are part of `/readyz`.
6. Make the email clients, the writers, the commands, and the queries with their decorators (logging and tracing). Start the reply worker. It stops with the relays. If `HELPDESK_INBOUND__ADDRESSES` has an address, make the client that reads inbound messages, the audit writer with the actor `system`, and the consumer of `events.stream:email` (the consumer group `helpdesk`, the start ID `0`, and no drop of a message), and start the consumer. It stops with the relays. An empty address list gives no consumer and no group. Make the MCP server with its tools and the link templates. Make the web UI handler. If the binary has no UI, write the log record `the binary has no web UI`. Start the public server with the REST routes, the MCP routes, and the UI route. Mark the service as started.
7. At shutdown: drain the admin server, stop the public server, stop the publishers, the relays, the retention runner, and the revocation listener, stop the verifier, close the clients, and stop the admin server last.

The service does not wait for identity, for the events service, or for the email service. It stays not ready, and it tries again with a backoff. A registry response that is larger than the size limit is different. The manifest publisher and the event type publisher stop with an error and do not try again. `/readyz` stays 503 until the operator restarts the service. The tests of the helpdesk do not send an oversized registry response. The tests of the size limit are in `constellation-platform-go` v0.16.0.

## Data model

Migration `0001_customers` makes the table `customers`. Migration `0002_tickets` makes the table `tickets`. Migration `0003_ticket_messages` adds the column `tickets.channel` and the tables `ticket_messages` and `reply_idempotency_keys`. Migration `0004_inbound_emails` adds the table `inbound_emails`. Migration `0005_sla` adds the table `sla_policies`, the SLA columns of `tickets`, and the columns `author_type` and `act_id` of `ticket_messages`. It only adds tables, nullable columns, columns with a default, check constraints on the new columns, and indexes, so the previous version of the service runs with it. See `sla.md`.

Migration `0006_web_form` (expand only) adds the value `web` to the check constraint `tickets_channel_check`, and the value `customer_web` to the check constraint `ticket_messages_kind_check`. It adds the check constraint `ticket_messages_customer_web_check` (a `customer_web` message has a customer, `sender_verified` `false`, and no delivery data, no author, and no act ID). It adds the index `tickets_channel_created_at_idx` on `(channel, created_at)` for the limits of the web form. The earlier version of the service reads a `web` ticket and a `customer_web` message through the open unions of the contract.

| Column of `tickets` | Type | Note |
| ------------------- | ---- | ---- |
| `id` | `uuid` | Primary key. A UUIDv7. |
| `number` | `bigint` | `GENERATED ALWAYS AS IDENTITY`, unique. The service never sets it. |
| `subject` | `text` | Not null. |
| `description` | `text` | Null if the ticket has no description. |
| `status` | `text` | `open`, `pending`, `resolved`, or `closed`. A check constraint keeps the values. |
| `priority` | `text` | `low`, `normal`, `high`, or `urgent`. A check constraint keeps the values. |
| `channel` | `text` | `api`, `email`, or `web`. The default is `api`. A check constraint keeps the values. |
| `customer_id` | `uuid` | Not null. Foreign key to `customers(id)`. |
| `created_at`, `updated_at` | `timestamptz` | Not null. |
| `sla_tracked` | `boolean` | Not null, default `false`. `true` only for a ticket that was created with the timers. |
| `first_response_due_at`, `first_responded_at`, `first_response_breached_at` | `timestamptz` | Null until the event happens. The state of the first response timer. |
| `resolution_due_at`, `resolved_at`, `resolution_breached_at` | `timestamptz` | Null until the event happens. The state of the resolution timer. |
| `sla_paused_at` | `timestamptz` | Start of the current pause of the resolution timer, or null. |
| `sla_paused_seconds` | `bigint` | Not null, default 0. The sum of the ended pauses. |

The table `ticket_messages` has a message of a ticket: a `customer_email` (written by the inbound path), a `customer_web` (written by the web form), or an `agent_reply`. A reply has the delivery state (`delivery_status`, `failure_code`, `email_message_id`, `message_id_header`, `accepted_at`, `attempts`, and `next_attempt_at`) and the data of the email request (`email_request`: `to`, `subject`, `inReplyTo`, and `references`). Check constraints keep the columns of each kind. The index `(ticket_id, created_at, id)` serves the list. The partial index on `next_attempt_at` serves the worker. The partial index on `message_id_header` serves the inbound path. The table `reply_idempotency_keys` has the principal, the key, the hash of the ticket ID and the text, the reply ID, and the time. The migration only adds, so the previous version of the service runs with it.

The table `sla_policies` has one row for each priority (`priority`, `first_response_minutes`, `resolution_minutes`, and `updated_at`). The partial indexes `tickets_first_response_due_idx` and `tickets_resolution_due_idx` serve the SLA worker. The partial index `tickets_sla_breached_created_at_id_idx` serves the filter `slaBreached`. The columns `ticket_messages.author_type` (`user`, `agent`, `service`, or `workflow`) and `ticket_messages.act_id` have the author data of a reply. They are null for a reply from before the release.

Migration `0007_teams_assignment` (expand only) adds the table `teams` (`id`, `name`, `description`, `created_at`, `updated_at`) with the unique index `teams_name_lower_key` on `lower(name)`. It adds the table `team_members` (`team_id` with a foreign key to `teams` and `ON DELETE CASCADE`, `principal_id`, `principal_type`, `added_at`, primary key `(team_id, principal_id)`) with an index on `principal_id`. It adds 4 nullable columns to `tickets`: `assignee_team_id` (foreign key `tickets_assignee_team_id_fkey` to `teams` with `ON DELETE SET NULL`), `assignee_id`, `assignee_type`, and `assigned_at`. It adds the indexes `(assignee_id, created_at desc, id desc)` and `(assignee_team_id, created_at desc, id desc)` for the filters of the ticket list. The previous version of the service runs with the new schema. The service stores no name of a principal. The rows of `team_members` have the ID and the type only.

The indexes of `tickets` are `(created_at desc, id desc)`, `(status, created_at desc, id desc)`, `(priority, created_at desc, id desc)`, and `(customer_id, created_at desc, id desc)`. They serve the list and its filters.

## Transactions

A change of a customer, of a ticket, or of a team runs in one database transaction. The transaction has the business row, the event in the outbox, and the audit entry in the audit outbox. After the commit, a hook tells both relays that new rows exist. If any step fails, the transaction rolls back, and nothing is written. The relays publish the rows to the Valkey streams `events.stream:helpdesk` and `audit.stream:helpdesk`.

`Tickets_assign` locks the ticket row, reads the team row with `FOR SHARE`, and reads the member rows with `FOR SHARE`. A delete of a team, an add of a member, and a remove of a member lock the team row with `FOR UPDATE`. So an assignment cannot use a team or a member that changes at the same time, and two adds at 199 members cannot give 201 members. An add of a member also takes an advisory lock for the principal, so a principal cannot get two types in two teams at the same time. A delete of a team gives 409 `team_in_use` while an open ticket has the team. A team write writes the audit entry only. The assignment of a ticket writes the event `helpdesk.ticket.assigned` and the audit entry.

An update of a ticket locks the row with `SELECT ... FOR UPDATE` before it computes the changes. Parallel updates of one ticket compute their changes one after the other. A create gives the number from the database and writes the event with it in the same transaction.

## The reply

A reply runs in one transaction with `lock_timeout` of 5 seconds. The steps are in this order: (a) if the request has an `Idempotency-Key`, add the key row (a key row that is older than 24 hours changes to the new request), (b) if a current key row exists, return the first reply for the same hash or give 422 for another hash, (c) lock the ticket row with `SELECT ... FOR UPDATE`, (d) refuse a `closed` ticket, (e) write the reply row, the event `helpdesk.reply.created`, and the audit entry `helpdesk:ticket:reply`. The lock on the ticket row stops a reply and a change to `closed` from committing in the wrong order. The foreign key from the key row to the reply row is deferred, because step (a) runs before step (e).

The reply worker claims due rows with `FOR UPDATE SKIP LOCKED` and a lease (`next_attempt_at` is the time plus `HELPDESK_REPLIES__LEASE`), so more instances can run. For a `pending` row it calls `Messages_send` of the email service with `Idempotency-Key` equal to the reply ID. A second call after a crash gives the first message and no second email. For an `accepted` row it calls `Messages_get` until the status is final, and keeps the `Message-ID` header. A temporary error retries with a backoff of 5 seconds to 5 minutes with full jitter, or with the `Retry-After` value of the email service (a maximum of 5 minutes). A pending row that is older than `HELPDESK_REPLIES__MAX_AGE` fails with `expired`. An accepted row fails with `expired` 24 hours after its first accepted send. A stop of the service gives the claimed rows back. The loop of the worker also deletes the key rows that are older than 24 hours. The status changes of the worker write no event and no audit entry. They write a log record with the reply ID and the result. The email service writes its own audit entry and events. The logs have no address, no subject, and no text.

The reply command also sets the first response of the ticket (`first_responded_at`) in the same transaction, if the ticket has a timer and no first response, and it writes the event `helpdesk.sla.breached` if the reply is after the due time. The reply row has `author_type` and `act_id`. See `sla.md`.

A refused request has no change. A refused write (`denied` or `invalid`) writes its audit entry in a short transaction of its own with a time limit of 2 seconds. See `events-and-audit.md`.

The database pool has 8 or more connections. The migrations take 2 connections. Each retention tick takes 2. The two relays, the API, and the checks need others.

## The SLA data

The commands `CreateTicket`, `UpdateTicket`, `ReplyToTicket`, and `ReceiveInboundEmail` change the SLA state of a ticket in the transaction that already locks the ticket row. A new ticket reads the policy of its priority. An update that changes the status or the priority applies the rules of `sla.md`. The SLA worker claims the due targets with `FOR UPDATE SKIP LOCKED`, sets the mark, and writes the event in one transaction for each batch. `UpdateSlaPolicy` locks the policy row, and writes the row, the event `helpdesk.sla_policy.updated`, and the audit entry `helpdesk:sla_policy:update` in one transaction. A refused update writes the refused entry with the same action and the target `{type: "sla_policy", id: <priority>}`. A priority that is not valid never goes into the audit trail.

## The inbound email

The consumer reads the stream `events.stream:email` with the consumer group `helpdesk` and the start ID `0`. At the first start it reads the retained events of up to 3 days. The consumer never drops a message (`NeverDrop`). A message that fails stays pending, and a claim gives it again after `HELPDESK_INBOUND__CLAIM_IDLE`. An email is not lost while PostgreSQL is not available. The handler ignores each event type except `email.inbound.received`, and it acknowledges an event that does not match the schema of the event type, after an `error` log record with the stream ID and no event data. See `inbound-email.md` for the rules and the outcomes.

The table `inbound_emails` is the processed log. The primary key is the ID of the inbound message. A row has the event ID, the outcome, the ticket ID, the message ID, and the time. The row is in the transaction of the change, so a message makes its change one time only. The stream delivers at least once. A call checks the log first, and it does not read the message again if a row exists.

The steps of one message (the command `ReceiveInboundEmail`):

1. Read the message with `InboundMessages_get`. A 404 gives the outcome `expired`. Apply the checks that need no database: the recipient, the sender, the spam verdict, and the DMARC verdict. A failed check gives an outcome with no ticket.
2. Start one transaction. Find the customer by `email_lower`.
3. If no customer exists: an auto reply gives `ignored_auto_submitted`. An unverified sender over the unverified limit gives `limited`. Else create the customer with `INSERT ... ON CONFLICT DO NOTHING`, and read it.
4. Lock the customer row with `SELECT ... FOR UPDATE`. The checks of the duplicate and of the limits then run one after the other for one sender.
5. A message with the same `Message-ID` and the same customer as an earlier customer message gives `duplicate`.
6. If the sender is verified (the DMARC verdict is `pass`), look for a ticket of the customer: by `In-Reply-To`, then by `References` from the newest value to the oldest, then by the subject token `[#<number>]`. Lock the ticket row with `SELECT ... FOR UPDATE`. Check the status and the customer of the ticket again. If the ticket is not `closed`, add the message. A `pending` or `resolved` ticket opens again, unless the email is an auto reply.
7. With no usable ticket: an auto reply gives `ignored_auto_submitted`. Then the limit of the sender and the unverified limit apply. Then create a ticket with the channel `email`, the priority `normal`, and the first message.
8. Write the events, the audit entries, and the row of the log. If the row exists already, another call processed the message first, and the transaction rolls back.

The locks have this order: the customer row, the ticket row, and the advisory lock of the unverified limit (only for an unverified sender). The unverified limit takes `pg_advisory_xact_lock` with a fixed key before it counts, so 2 instances cannot pass the limit at the same time. A close of a ticket and an inbound message to the same ticket lock the same ticket row, so a closed ticket never gets a customer message.

## The web form

The use cases are in `internal/app/commands/webform.go`. The handlers are in `internal/handlers/http/webform.go`. The Valkey adapters are in `internal/adapters/valkey/`. The PostgreSQL store is `internal/adapters/postgres/webform.go`.

The Valkey keys (with the key prefix `helpdesk`):

| Key | Use |
| --- | --- |
| `helpdesk:rl:webform_challenge:<SHA-256 of the client key>` | The counter of the challenge limit. A fixed window of 1 minute (`INCR`, `PEXPIRE NX`, and `PTTL` in `MULTI`/`EXEC`). |
| `helpdesk:rl:webform_submit:<SHA-256 of the client key>` | The counter of the submit limit. A fixed window of 1 hour. |
| `helpdesk:webform:used:<challenge>` | The mark of a used challenge. `SET ... NX PX <time left>`. The key expires with the challenge. |

The client key is the IPv4 address, or the `/64` prefix of an IPv6 address. The key in Valkey has the hash only, so Valkey keeps no address. If Valkey does not answer, the 2 operations give 503 `unavailable` (fail closed).

The transaction of a request (the command `WebForm.Submit`) does these steps after the proof and the hidden field:

1. Find the customer by `email_lower`. If none exists, `INSERT ... ON CONFLICT DO NOTHING` with the name of the form, and read it again. A new customer writes `helpdesk.customer.created` and the audit entry `helpdesk:customer:create`.
2. Lock the customer row with `SELECT ... FOR UPDATE`. Count the `web` tickets of the customer in the last hour. A count at the limit gives 429.
3. Take `pg_advisory_xact_lock` with the fixed key of the web form. Count all `web` tickets in the last hour. A count at the limit gives 429. A 429 rolls back the transaction, so it leaves no customer.
4. Read the policy `normal`, and make the ticket with the channel `web`, the priority `normal`, `sla_tracked` `true`, and the due times. Write the message of the kind `customer_web`.
5. Write `helpdesk.ticket.created`, `helpdesk.message.received` (`channel` `web`, `ticketCreated` `true`), and the audit entry `helpdesk:ticket:create`. The actor of the events is the service client. The audit actor is `system`. The audit entry has the client IP address and the user agent of the request.

The lock order is the customer row, then the advisory lock of the web form. The inbound email path takes the advisory lock of the unverified limit before the customer row, and it never takes the lock of the web form.

## Telemetry

- Spans for each request and each command. The MCP server makes the span `mcp.tool` for each tool call. The decorators of platform-go make the spans of the commands and the queries.
- Logs have no email, no phone, no name, and no token.
- Metric `constellation.helpdesk.customers.created` (counter). Metric `constellation.helpdesk.tickets.created` (counter, attributes `priority` and `channel`: `api`, `email`, or `web`). Metric `constellation.helpdesk.tickets.status_changed` (counter, attributes `from` and `to`). Metric `constellation.helpdesk.tickets.assigned` (counter, unit `{ticket}`, attribute `outcome`: `assigned` or `unassigned`). It counts the real changes of an assignment, and it has no ID. Metric `constellation.helpdesk.replies.created` (counter, attributes `channel`: `api` or `mcp`, and `author_type`: `user`, `agent`, `service`, `workflow`, or `unknown`). Metric `constellation.helpdesk.tickets.first_response_time` and metric `constellation.helpdesk.tickets.resolution_time` (histograms, unit `s`, see `sla.md`). Metric `constellation.helpdesk.sla.breaches` (counter, attributes `target` and `priority`). The histograms `first_response_time` and `resolution_time` have the attribute `channel` with the value `web` for a web ticket. Metric `constellation.helpdesk.webform.challenges` (counter, attribute `outcome`: `issued` or `limited`). Metric `constellation.helpdesk.webform.submissions` (counter, attribute `outcome`: `created`, `honeypot`, `invalid_proof`, `invalid`, `limited_ip`, `limited_sender`, or `limited_global`). The logs of the web form have no address, no name, no subject, no text, and no proof. Metric `constellation.helpdesk.replies.delivery` (counter, attribute `result`: `accepted`, `sent`, or `failed`). Metric `constellation.helpdesk.replies.failed` (counter, attribute `code`). Metric `constellation.helpdesk.inbound.messages` (counter, attribute `outcome`) counts the inbound messages by outcome. Metric `constellation.helpdesk.inbound.read_errors` (counter, attribute `kind`: `denied`, `rejected`, `invalid`, or `conflict`) counts the reads that fail with an error that an operator must fix. The counters `customers.created`, `tickets.created`, and `tickets.status_changed` also count the changes of an inbound email and of a web form request. Metric `constellation.helpdesk.audit.refused_dropped` (counter) counts the audit entries that the limit of each principal dropped. The `mcpserver` package makes the counter `constellation.mcp.tool.calls` with the attributes `tool` and `outcome`.

## Response headers

Each response of the REST handler has `Cache-Control: no-store` and `Pragma: no-cache`. A middleware sets them before the token check, so all REST responses have them: the success responses and all Problem responses.

The UI handler sets its own headers: the cache headers of each file kind, the CSP, `X-Content-Type-Options`, `Referrer-Policy`, and `Cross-Origin-Opener-Policy`. See `web-ui.md`.

## The cursor of a list

The list of teams has its own order: the name in lower case (compared by code point), then `id`. Its token has the operation, the lower case name of the last team, and its ID. 
The list order is `createdAt` descending, then `id` descending. A page token has the operation, the filters of the request (also `slaBreached`, `teamId`, and `assigneeId` as the caller sent it, for example `me`), the position of the last item, and a short check value. A token of another operation, a token with other filters, or a token that was changed, gives 400 `invalid_page_token`. The check value finds an error in a token. It is no protection against a caller that makes a token of its own. Such a token moves the position in the list that the caller can already read.

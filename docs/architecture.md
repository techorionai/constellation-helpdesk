# Architecture

The helpdesk service keeps customers and tickets. A person, an agent, or a script calls the API of the contract in `constellation-contracts`. See sections 4, 5.1, 6, 7, and 9 of `VISION.md` in the planner repository.

## Layout

The code follows the hexagonal architecture guide of the planner repository.

| Folder | Content |
| ------ | ------- |
| `cmd/helpdesk/` | `main.go` (`serve`) and `healthcheck.go`. |
| `api/openapi/` | Copy of the OpenAPI file, of the permission manifest, and of the event type file from `constellation-contracts`. `CONTRACTS_VERSION` gives the release tag. |
| `internal/domain/` | The rules of a customer and of a ticket, the changed fields, and the event data. It imports the standard library only. |
| `internal/ports/customers/` | The port of the customer store. |
| `internal/ports/tickets/` | The port of the ticket store. |
| `internal/adapters/postgres/` | The PostgreSQL adapter of the customer port and of the ticket port. |
| `internal/app/commands/` | The use cases `CreateCustomer`, `UpdateCustomer`, `CreateTicket`, and `UpdateTicket`, and the writer of the audit entries of refused requests. |
| `internal/app/queries/` | The use cases `GetCustomer`, `LookupCustomer`, `ListCustomers`, `GetTicket`, and `ListTickets`, and the page token. |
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

The public listener has these other routes: `/mcp` and `/.well-known/oauth-protected-resource/mcp` (MCP), and `/` (the web UI). The REST handler owns `/v1/` and `/v1`. A path under `/.well-known/` that has no handler gives a 404 of the UI handler, not HTML. See `web-ui.md`.

The scope table reads the `x-required-scopes` value of each operation from the embedded OpenAPI file. A `/v1` route with no entry gives 500 (fail closed).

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
6. Make the writers, the commands, and the queries with their decorators (logging and tracing). Make the MCP server with its tools and the link templates. Make the web UI handler. If the binary has no UI, write the log record `the binary has no web UI`. Start the public server with the REST routes, the MCP routes, and the UI route. Mark the service as started.
7. At shutdown: drain the admin server, stop the public server, stop the publishers, the relays, the retention runner, and the revocation listener, stop the verifier, close the clients, and stop the admin server last.

The service does not wait for identity or for the events service. It stays not ready, and it tries again with a backoff. A registry response that is larger than the size limit is different. The manifest publisher and the event type publisher stop with an error and do not try again. `/readyz` stays 503 until the operator restarts the service. The tests of the helpdesk do not send an oversized registry response. The tests of the size limit are in `constellation-platform-go` v0.16.0.

## Data model

Migration `0001_customers` makes the table `customers`. Migration `0002_tickets` makes the table `tickets`.

| Column of `tickets` | Type | Note |
| ------------------- | ---- | ---- |
| `id` | `uuid` | Primary key. A UUIDv7. |
| `number` | `bigint` | `GENERATED ALWAYS AS IDENTITY`, unique. The service never sets it. |
| `subject` | `text` | Not null. |
| `description` | `text` | Null if the ticket has no description. |
| `status` | `text` | `open`, `pending`, `resolved`, or `closed`. A check constraint keeps the values. |
| `priority` | `text` | `low`, `normal`, `high`, or `urgent`. A check constraint keeps the values. |
| `customer_id` | `uuid` | Not null. Foreign key to `customers(id)`. |
| `created_at`, `updated_at` | `timestamptz` | Not null. |

The indexes are `(created_at desc, id desc)`, `(status, created_at desc, id desc)`, `(priority, created_at desc, id desc)`, and `(customer_id, created_at desc, id desc)`. They serve the list and its filters. The migration adds a new table only, so the previous version of the service runs with it.

## Transactions

A change of a customer or of a ticket runs in one database transaction. The transaction has the business row, the event in the outbox, and the audit entry in the audit outbox. After the commit, a hook tells both relays that new rows exist. If any step fails, the transaction rolls back, and nothing is written. The relays publish the rows to the Valkey streams `events.stream:helpdesk` and `audit.stream:helpdesk`.

An update of a ticket locks the row with `SELECT ... FOR UPDATE` before it computes the changes. Parallel updates of one ticket compute their changes one after the other. A create gives the number from the database and writes the event with it in the same transaction.

A refused request has no change. A refused write (`denied` or `invalid`) writes its audit entry in a short transaction of its own with a time limit of 2 seconds. See `events-and-audit.md`.

The database pool has 8 or more connections. The migrations take 2 connections. Each retention tick takes 2. The two relays, the API, and the checks need others.

## Telemetry

- Spans for each request and each command. The MCP server makes the span `mcp.tool` for each tool call. The decorators of platform-go make the spans of the commands and the queries.
- Logs have no email, no phone, no name, and no token.
- Metric `constellation.helpdesk.customers.created` (counter). Metric `constellation.helpdesk.tickets.created` (counter, attribute `priority`). Metric `constellation.helpdesk.tickets.status_changed` (counter, attributes `from` and `to`). Metric `constellation.helpdesk.audit.refused_dropped` (counter) counts the audit entries that the limit of each principal dropped. The `mcpserver` package makes the counter `constellation.mcp.tool.calls` with the attributes `tool` and `outcome`.

## Response headers

Each response of the REST handler has `Cache-Control: no-store` and `Pragma: no-cache`. A middleware sets them before the token check, so all REST responses have them: the success responses and all Problem responses.

The UI handler sets its own headers: the cache headers of each file kind, the CSP, `X-Content-Type-Options`, `Referrer-Policy`, and `Cross-Origin-Opener-Policy`. See `web-ui.md`.

## The cursor of a list

The list order is `createdAt` descending, then `id` descending. A page token has the operation, the filters of the request, the position of the last item, and a short check value. A token of another operation, a token with other filters, or a token that was changed, gives 400 `invalid_page_token`. The check value finds an error in a token. It is no protection against a caller that makes a token of its own. Such a token moves the position in the list that the caller can already read.

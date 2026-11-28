# Architecture

The helpdesk service keeps customers and tickets. A person, an agent, or a script calls the API of the contract in `constellation-contracts`. See sections 4, 5.1, 6, 7, and 9 of `VISION.md` in the planner repository.

## Layout

The code follows the hexagonal architecture guide of the planner repository.

| Folder | Content |
| ------ | ------- |
| `cmd/helpdesk/` | `main.go` (`serve`) and `healthcheck.go`. |
| `api/openapi/` | Copy of the OpenAPI file, of the permission manifest, and of the event type file from `constellation-contracts`. `CONTRACTS_VERSION` gives the release tag. |
| `internal/domain/` | The rules of a customer, the changed fields, and the event data. It imports the standard library only. |
| `internal/ports/customers/` | The port of the customer store. |
| `internal/adapters/postgres/` | The PostgreSQL adapter of the customer port. |
| `internal/app/commands/` | The use cases `CreateCustomer` and `UpdateCustomer`, and the writer of the audit entries of refused requests. |
| `internal/app/queries/` | The use cases `GetCustomer`, `LookupCustomer`, and `ListCustomers`, and the page token. |
| `internal/handlers/http/` | The HTTP handlers, the scope table, and the error map. |
| `internal/handlers/http/gen/` | The generated server code. |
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

The scope table reads the `x-required-scopes` value of each operation from the embedded OpenAPI file. A `/v1` route with no entry gives 500 (fail closed). The four ticket operations answer `501 not_implemented` after the token check and the scope check.

## Tokens

The service accepts JWT access tokens and personal API tokens. `auth.ByFormat` selects the verifier. A token with the prefix `cpat_` goes to introspection at the identity service (the cache time is 60 seconds or less). Each other token goes to the JWT verifier. Both verifiers require the audience `helpdesk`. The code sets this audience. The operator cannot change it.

## Startup order

1. Load the config. Set up telemetry with the service name `helpdesk`. Build the scope table from the embedded OpenAPI file. Load the manifest and the event type file. A wrong file stops the start.
2. Connect PostgreSQL and Valkey. Start the admin server. `/readyz` is 503.
3. Run the migrations with the advisory lock. The order is the outbox set (table `platform_outbox`), the audit outbox set (table `platform_audit_outbox`), and then the own set.
4. Start the event relay, the audit relay, and the retention runner in goroutines.
5. Publish the manifest to identity, and register the event types with the events service, in the background. The two checks are part of `/readyz`.
6. Make the writers, the commands, and the queries with their decorators (logging and tracing). Start the public server. Mark the service as started.
7. At shutdown: drain the admin server, stop the public server, stop the publishers, the relays, and the retention runner, stop the verifier, close the clients, and stop the admin server last.

The service does not wait for identity or for the events service. It stays not ready, and it tries again with a backoff.

## Transactions

A change of a customer runs in one database transaction. The transaction has the business row, the event in the outbox, and the audit entry in the audit outbox. After the commit, a hook tells both relays that new rows exist. If any step fails, the transaction rolls back, and nothing is written. The relays publish the rows to the Valkey streams `events.stream:helpdesk` and `audit.stream:helpdesk`.

A refused request has no change. A refused write (`denied` or `invalid`) writes its audit entry in a short transaction of its own with a time limit of 2 seconds. See `events-and-audit.md`.

The database pool has 8 or more connections. The migrations take 2 connections. Each retention tick takes 2. The two relays, the API, and the checks need others.

## Telemetry

- Spans for each request and each command. The decorators of platform-go make the spans of the commands and the queries.
- Logs have no email, no phone, no name, and no token.
- Metric `constellation.helpdesk.customers.created` (counter). Metric `constellation.helpdesk.audit.refused_dropped` (counter) counts the audit entries that the limit of each principal dropped.

## Response headers

Each response has `Cache-Control: no-store` and `Pragma: no-cache`. A middleware sets them before the token check, so all responses have them: the success responses and all Problem responses.

## The cursor of a list

The list order is `createdAt` descending, then `id` descending. A page token has the operation, the position of the last customer, and a short check value. A token of another operation, or a token that was changed, gives 400 `invalid_page_token`. The check value finds an error in a token. It is no protection against a caller that makes a token of its own. Such a token moves the position in the list that the caller can already read.

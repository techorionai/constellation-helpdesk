# API

The API is the contract `Constellation.Helpdesk.openapi.yaml` in `api/openapi/`. This page gives the rules that the service follows. The contract is the source of truth.

## Scopes and roles

| Scope | Gives |
| ----- | ----- |
| `helpdesk:customer:read` | List, get, and lookup customers. |
| `helpdesk:customer:write` | Create and change customers. |
| `helpdesk:ticket:read` | List and get tickets. |
| `helpdesk:ticket:write` | Create and change tickets. |
| `helpdesk:ticket:reply` | Send a reply by email to the customer of a ticket. |
| `helpdesk:sla_policy:write` | Replace an SLA policy. |

| Role | Scopes |
| ---- | ------ |
| `admin` | All 6 scopes. |
| `support_agent` | The 5 scopes for the customers and the tickets. It has no `helpdesk:sla_policy:write`. |
| `viewer` | `helpdesk:customer:read` and `helpdesk:ticket:read`. |

A token needs the audience `helpdesk`. A token of another audience gives 401. A token with too few scopes gives 403 with the list `missingScopes`.

## Customer operations

| Operation | Route | Result |
| --------- | ----- | ------ |
| `Customers_create` | `POST /v1/customers` | 201 with the customer. |
| `Customers_update` | `PATCH /v1/customers/{customerId}` | 200 with the customer. |
| `Customers_get` | `GET /v1/customers/{customerId}` | 200 with the customer. |
| `Customers_list` | `GET /v1/customers` | 200 with a page. |
| `Customers_lookup` | `POST /v1/customers:lookup` | 200 with the one customer. |

A customer has `id` (UUIDv7), `name`, `email`, `phone` (optional), `createdAt`, and `updatedAt`.

- `name` has 1 to 200 characters and at least one character that is not a space. `phone` has 1 to 32 characters. `email` is one plain address with a maximum of 254 characters. A display name, a comment, or spaces around the address are not valid. A control character in a text is not valid.
- The service keeps the email as given. The email is unique with no case. A second customer with the same address in other case gives 409 `customer_email_taken`.
- An update changes only the fields that are in the body. The service cannot delete the phone number. A body with no field gives 400 `empty_update`. An update with no real change gives 200 with the current customer, and it writes no event and no audit entry. A new email that differs in case only is a change.
- The lookup finds the one customer with an email address. The address is in the body, because logs and traces keep a URL. The match is exact and has no case. An unknown address gives 404 `customer_not_found`. A body that is not JSON, and an address that is not a plain address, give 400 `invalid_request`. The rules of the address are the rules of the email of a customer. The error has no value of the request. The lookup is a read. It writes no event and no audit entry.
- The list has no filter. The order is `createdAt` descending, then `id` descending. `pageSize` is 1 to 200 (default 50). A page size out of range gives 400 `invalid_parameter`. A page token that is not valid, that was changed, or that has more than 1024 characters gives 400 `invalid_page_token`.

## Ticket operations

| Operation | Route | Scope | Result |
| --------- | ----- | ----- | ------ |
| `Tickets_create` | `POST /v1/tickets` | `helpdesk:ticket:write` | 201 with the ticket. |
| `Tickets_update` | `PATCH /v1/tickets/{ticketId}` | `helpdesk:ticket:write` | 200 with the ticket. |
| `Tickets_get` | `GET /v1/tickets/{ticketId}` | `helpdesk:ticket:read` | 200 with the ticket. |
| `Tickets_list` | `GET /v1/tickets` | `helpdesk:ticket:read` | 200 with a page. |

A ticket has `id` (UUIDv7), `number`, `subject`, `description` (optional), `status`, `priority`, `channel`, `customerId`, `sla` (optional), `createdAt`, and `updatedAt`. `sla` has the state of the SLA timers. See `sla.md`. The `channel` is `api`, `email`, or `web`. A ticket that the API creates has the channel `api`. The inbound email path makes tickets with the channel `email`. The web form makes tickets with the channel `web`.

- `subject` has 1 to 200 characters and at least one character that is not a space. `description` has 1 to 10000 characters. A control character in the subject is not valid. The description can have line breaks and tabs. A field that is not valid gives 422 `validation_failed` with a JSON Pointer for each field. The error has no value of the request.
- The status is `open`, `pending`, `resolved`, or `closed`. The priority is `low`, `normal`, `high`, or `urgent`. A new ticket has the status `open`. The default priority is `normal`. Each status can change to each other status.
- The `number` is set by the database. It is unique. A rollback can leave a gap in the numbers.
- A create needs the scope `helpdesk:ticket:write` only. The service checks that the customer exists. An unknown `customerId` gives 422 `customer_unknown`.
- An update changes only the fields that are in the body. The service cannot delete the description. A body with no field gives 400 `empty_update`. An unknown ticket gives 404 `ticket_not_found`. An update with no real change gives 200 with the current ticket, and it writes no event and no audit entry. Parallel updates of one ticket run one after the other, because the update locks the row.
- The list has the filters `status`, `priority`, `customerId`, and `slaBreached`. The filters combine with AND. `slaBreached=true` returns the tickets with a breached SLA target. `slaBreached=false` returns the tickets with no breached target. A filter value that is not valid gives 400 `invalid_parameter`. The order is `createdAt` descending, then `id` descending. `pageSize` is 1 to 200 (default 50). A page token has the operation and the filters. A token of another operation, a token with other filters, a token that was changed, and a token with more than 1024 characters give 400 `invalid_page_token`.

## Ticket messages and replies

| Operation | Route | Scope | Result |
| --------- | ----- | ----- | ------ |
| `TicketMessages_list` | `GET /v1/tickets/{ticketId}/messages` | `helpdesk:ticket:read` | 200 with a page. |
| `TicketMessages_reply` | `POST /v1/tickets/{ticketId}/replies` | `helpdesk:ticket:reply` | 202 with the new message. |

A message has `id`, `ticketId`, `kind` (`customer_email`, `customer_web`, or `agent_reply`), `text`, `textTruncated`, `attachments`, and `createdAt`. The model has no email address and no header value. A message of the kind `customer_email` also has `customerId` and `senderVerified`. A message of the kind `customer_web` has `customerId` and `senderVerified` with the value `false`, because the service does not verify the address of a web form. It has no delivery field and no author. The service always sends `senderVerified` for this kind. A client shows a warning unless the value is `true`. The `text` of an email with no text body is `(no text)`. The `text` of a customer message is content from an unknown sender. A message of the kind `agent_reply` has `authorId` (the `sub` of the principal), `authorType` (`user`, `agent`, `service`, or `workflow`), `actId` (the `sub` of the agent that acted for the user), `deliveryStatus`, and `failureCode` (only for the status `failed`).

- The list order is `createdAt` ascending, then `id` ascending. `pageSize` is 1 to 50 (default 20), because each text can have 262144 characters. A page token has the operation and the ticket ID. A token of another operation or of another ticket gives 400 `invalid_page_token`. An unknown ticket gives 404 `ticket_not_found`.
- A reply has the text `text` with 1 to 65536 characters. A control character is not valid, but line breaks and tabs are valid. A text that is not valid gives 422 `validation_failed`. A reply to a ticket with the status `closed` gives 409 `ticket_closed`. A reply does not change the status of the ticket.
- The service keeps the reply in the database, writes the event `helpdesk.reply.created` and the audit entry `helpdesk:ticket:reply` in the same transaction, and answers 202 with the `deliveryStatus` `pending`. A worker sends the email later through the email service, with retries. The request does not wait for the email service.
- The delivery status is `pending` (not sent yet), `accepted` (the email service has the email), `sent` (the provider accepted the email), or `failed`. The failure code is `sender_not_allowed` (no sender rule of the app `helpdesk` allows the sender address), `recipient_suppressed` (the email service does not send to this address), `rejected` (the email service refused the email), or `expired` (the email was not sent in the time limit). A client must accept an unknown value.
- The email has the subject `Re: <ticket subject> [#<number>]`. The token `[#<number>]` lets the inbound path find the ticket when a mail client drops the headers. `In-Reply-To` is the `Message-ID` of the newest customer message of the ticket. `References` has the known `Message-ID` values of the ticket in time order, with a maximum of 100 values (the first value and the 99 newest values). The worker sends the same body at each attempt. A change of the ticket or of the customer after the reply does not change it.
- After the provider accepted the email, the worker reads the `Message-ID` header that the provider sent, and keeps it for the thread of the next replies. If the provider gives no header, the reply is `sent` with no header, and a `warn` log record names the reply ID.
- The header `Idempotency-Key` is optional (1 to 255 printable ASCII characters). The service keeps a key for each principal (the `sub` of the token) for 24 hours. The same key with the same ticket and body returns the first 202 response, also when the ticket is `closed` now. The same key with another ticket or another body gives 422 `idempotency_key_reused`. A request with the same key while the first request runs gives 409 `idempotency_request_in_progress` with `Retry-After: 1` after the lock timeout of 5 seconds. A lock timeout on the ticket row gives 503 `unavailable` with `Retry-After: 1`.

## SLA policy operations

| Operation | Route | Scope | Result |
| --------- | ----- | ----- | ------ |
| `SlaPolicies_list` | `GET /v1/sla-policies` | `helpdesk:ticket:read` | 200 with the 4 policies in the order `urgent`, `high`, `normal`, `low`. |
| `SlaPolicies_update` | `PUT /v1/sla-policies/{priority}` | `helpdesk:sla_policy:write` | 200 with the policy. |

A policy has `priority`, `firstResponseMinutes` (optional), `resolutionMinutes` (optional), and `updatedAt`. A target is 1 to 525600 minutes. A target that is not present has no timer. The update replaces the policy: a target that is not in the body has no timer after the change. A priority that is not valid gives 404 `sla_policy_not_found`. A target out of range gives 422 `validation_failed`. An update with no real change gives 200 with the current policy, and it writes no event and no audit entry. A change applies only to new tickets and to later priority changes. See `sla.md`.

## Public operations

The 2 operations of the web form need no token. They are not in the scope table. See `web-form.md`.

| Operation | Route | Result |
| --------- | ----- | ------ |
| `WebForm_createChallenge` | `POST /v1/public/web-form/challenges` | 200 with a proof-of-work challenge in the ALTCHA format. |
| `WebForm_submit` | `POST /v1/public/web-form/submissions` | 202 with no body. The body has no ticket number. |

A reply email to a `web` ticket does not copy the subject of the ticket. It has the fixed subject `Re: Your support request [#<number>]`. The ticket keeps the subject that the customer typed. The agent client shows a warning that the address is not verified.

## Errors

Each error is a Problem document (`application/problem+json`) with a stable `code`.

| Status | Code | Case |
| ------ | ---- | ---- |
| 400 | `invalid_request` | The body is not JSON, a path or query value has the wrong type, or the address of a lookup is not a plain address. |
| 400 | `invalid_parameter` | A `pageSize` that is not valid, a filter value of the ticket list that is not valid (also `slaBreached`), or an `Idempotency-Key` that is not valid. |
| 400 | `invalid_page_token` | A page token that is not valid. |
| 400 | `empty_update` | An update with no field. |
| 401 | `unauthorized` | The token is missing or not valid, or it has another audience. |
| 503 | `auth_unavailable` | The identity service cannot check a personal API token. The response has `Retry-After`. |
| 403 | `insufficient_scope` | The token lacks a scope. The body has `missingScopes`. |
| 404 | `customer_not_found` | The customer does not exist. |
| 404 | `ticket_not_found` | The ticket does not exist. |
| 404 | `sla_policy_not_found` | The priority of an SLA policy is not valid. |
| 409 | `customer_email_taken` | Another customer has the address. |
| 409 | `ticket_closed` | A reply to a ticket with the status `closed`. The response has no `Retry-After`. |
| 409 | `idempotency_request_in_progress` | A request with the same `Idempotency-Key` is in progress. The response has `Retry-After: 1`. |
| 422 | `validation_failed` | A field is not valid. The body has `errors` with a JSON Pointer for each field. |
| 422 | `customer_unknown` | The customer of a new ticket does not exist. |
| 422 | `idempotency_key_reused` | The `Idempotency-Key` has another ticket or another body. |
| 500 | `internal_error` | An error of the service. The body has no internal data. |
| 503 | `unavailable` | The database is not available. The response has `Retry-After: 5`. |

A path parameter that is not a UUID gives 400 `invalid_request` before the token check, because the generated code reads the path first. A `customerId` filter of the ticket list that is not a UUID gives 400 `invalid_parameter` before the token check for the same reason.

Each response has `Cache-Control: no-store` and `Pragma: no-cache`.

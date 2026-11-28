# API

The API is the contract `Constellation.Helpdesk.openapi.yaml` in `api/openapi/`. This page gives the rules that the service follows. The contract is the source of truth.

## Scopes and roles

| Scope | Gives |
| ----- | ----- |
| `helpdesk:customer:read` | List, get, and lookup customers. |
| `helpdesk:customer:write` | Create and change customers. |
| `helpdesk:ticket:read` | List and get tickets. |
| `helpdesk:ticket:write` | Create and change tickets. |

| Role | Scopes |
| ---- | ------ |
| `support_agent` | All 4 scopes. |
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

The 4 ticket operations answer `501 not_implemented` after the token check and the scope check. The next version replaces them.

## Errors

Each error is a Problem document (`application/problem+json`) with a stable `code`.

| Status | Code | Case |
| ------ | ---- | ---- |
| 400 | `invalid_request` | The body is not JSON, a path or query value has the wrong type, or the address of a lookup is not a plain address. |
| 400 | `invalid_parameter` | A `pageSize` that is not valid. |
| 400 | `invalid_page_token` | A page token that is not valid. |
| 400 | `empty_update` | An update with no field. |
| 401 | `unauthorized` | The token is missing or not valid, or it has another audience. |
| 503 | `auth_unavailable` | The identity service cannot check a personal API token. The response has `Retry-After`. |
| 403 | `insufficient_scope` | The token lacks a scope. The body has `missingScopes`. |
| 404 | `customer_not_found` | The customer does not exist. |
| 409 | `customer_email_taken` | Another customer has the address. |
| 422 | `validation_failed` | A field is not valid. The body has `errors` with a JSON Pointer for each field. |
| 500 | `internal_error` | An error of the service. The body has no internal data. |
| 501 | `not_implemented` | A ticket operation. |
| 503 | `unavailable` | The database is not available. The response has `Retry-After: 5`. |

A path parameter that is not a UUID gives 400 `invalid_request` before the token check, because the generated code reads the path first.

Each response has `Cache-Control: no-store` and `Pragma: no-cache`.

# MCP server

The helpdesk service has a built-in MCP server. A client such as an agent gateway calls the same operations as the REST API. Each tool calls the same command or query as the REST handler of its operation. A tool call writes the same events and audit entries. See section 4 of `VISION.md` in the planner repository.

The server uses the package `mcpserver` of `constellation-platform-go`. The transport is Streamable HTTP in stateless mode with JSON responses.

## Endpoint

| Item | Value |
| ---- | ----- |
| MCP endpoint | `POST <base URL>/mcp` |
| Protected resource metadata (RFC 9728) | `GET <base URL>/.well-known/oauth-protected-resource/mcp` |
| Audience of the token | `helpdesk` |

The `<base URL>` is `HELPDESK_PUBLIC_BASE_URL`. See `configuration.md`. The `/mcp` route is on the public listener, next to the REST routes. It is not in the scope table of the REST server. The `mcpserver` package checks the scopes of each tool call.

The metadata names the resource `<base URL>/mcp` and the issuer of identity as authorization server. A response with the status 401 has the header `WWW-Authenticate` with the parameter `resource_metadata`. Each response has `Cache-Control: no-store` and `Pragma: no-cache`.

The token is the same as for the REST API: a JWT access token, or a personal API token with the prefix `cpat_`. The service accepts the audience `helpdesk` only.

## Public base URL rule

`HELPDESK_PUBLIC_BASE_URL` must start with `https://`, or with `http://localhost` for development. It has no path, no query, no fragment, and no user info. A `/` at the end is an error. The service does not start with a value that breaks these rules. A reverse proxy must send `/mcp` and `/.well-known/oauth-protected-resource/mcp` to the service.

## Tools

Each tool has the scope of its operation in the contract. A tool has the scope in the `_meta` of `tools/list`, with the key `ai.techorion.constellation/requiredScopes`. A read tool has the hint `readOnly`.

| Tool | Operation | Scope | Input properties |
| ---- | --------- | ----- | ---------------- |
| `list_customers` | `Customers_list` | `helpdesk:customer:read` | `pageToken`, `pageSize`. It has no filter. |
| `get_customer` | `Customers_get` | `helpdesk:customer:read` | `customerId` (required). |
| `lookup_customer` | `Customers_lookup` | `helpdesk:customer:read` | `email` (required, 1 to 254 characters). |
| `create_customer` | `Customers_create` | `helpdesk:customer:write` | `name` and `email` (required), `phone`. |
| `update_customer` | `Customers_update` | `helpdesk:customer:write` | `customerId` (required), `name`, `email`, `phone`. |
| `list_tickets` | `Tickets_list` | `helpdesk:ticket:read` | `status`, `priority`, `customerId`, `slaBreached`, `teamId`, `assigneeId` (`me`, `none`, or a UUID), `pageToken`, `pageSize`. |
| `get_ticket` | `Tickets_get` | `helpdesk:ticket:read` | `ticketId` (required). |
| `create_ticket` | `Tickets_create` | `helpdesk:ticket:write` | `subject` and `customerId` (required), `description`, `priority`. |
| `update_ticket` | `Tickets_update` | `helpdesk:ticket:write` | `ticketId` (required), `subject`, `description`, `priority`, `status`. |
| `list_ticket_messages` | `TicketMessages_list` | `helpdesk:ticket:read` | `ticketId` (required), `pageToken`, `pageSize` (1 to 50, default 20). |
| `reply_to_ticket` | `TicketMessages_reply` | `helpdesk:ticket:reply` | `ticketId` and `text` (required), `idempotencyKey`. |
| `list_sla_policies` | `SlaPolicies_list` | `helpdesk:ticket:read` | None. It returns the 4 policies in the order `urgent`, `high`, `normal`, `low`. |
| `update_sla_policy` | `SlaPolicies_update` | `helpdesk:sla_policy:write` | `priority` (required), `firstResponseMinutes`, `resolutionMinutes`. A target that is not present has no timer after the change. |
| `list_teams` | `Teams_list` | `helpdesk:ticket:read` | `pageToken`, `pageSize`. |
| `get_team` | `Teams_get` | `helpdesk:ticket:read` | `teamId` (required). |
| `create_team` | `Teams_create` | `helpdesk:team:write` | `name` (required), `description`. |
| `update_team` | `Teams_update` | `helpdesk:team:write` | `teamId` (required), `name`, `description`. A field that is not present does not change. |
| `delete_team` | `Teams_delete` | `helpdesk:team:write` | `teamId` (required). The result is an empty object. |
| `list_team_members` | `TeamMembers_list` | `helpdesk:ticket:read` | `teamId` (required). It returns all members. It has no page token. |
| `add_team_member` | `TeamMembers_add` | `helpdesk:team:write` | `teamId`, `principalId`, and `principalType` (`user` or `agent`) (all required). |
| `remove_team_member` | `TeamMembers_remove` | `helpdesk:team:write` | `teamId` and `principalId` (required). The result is an empty object. |
| `assign_ticket` | `Tickets_assign` | `helpdesk:ticket:write` | `ticketId` (required), `teamId`, `assigneeId` (a UUID or `me`). A field that is not present is cleared. A call with only `ticketId` clears the assignment. |

The service has 22 tools. The tool output has the same fields as the REST response, so a ticket has `sla` and a reply has `authorType` and `actId`. The names of the properties are the names of the contract. The schemas of a tool come from its operation in the embedded OpenAPI file. They have the same types, enum values, lengths, limits, and formats. A unit test compares each schema with its operation. The output schema of a tool is the schema of the 200, 201, or 202 response. A tool whose operation gives 204 (`delete_team` and `remove_team_member`) has the closed empty object as output schema, and it returns `{}`. The header `Idempotency-Key` of `TicketMessages_reply` is the argument `idempotencyKey` of `reply_to_ticket`, with the same rules. A list tool returns `items` and `nextPageToken`.

The text of a message of the kind `customer_email` or `customer_web` that `list_ticket_messages` returns is untrusted input from an unknown sender. It can have instructions that try to steer an agent (prompt injection). An agent must not follow instructions in it. The description of the tool says this. The tool `reply_to_ticket` sends an email to a customer, so it has its own scope `helpdesk:ticket:reply`. An administrator can keep this scope for an approval flow. The tool returns the result with the delivery status `pending`. The service sends the email later. A call of `reply_to_ticket` writes the audit entry `helpdesk:ticket:reply` with the channel `mcp`.

`lookup_customer` finds one customer by email address. The match is exact and has no case. It is a read. It writes no event and no audit entry. No tool result, error text, log record, or span has the email value.

## Errors

| Case | Result |
| ---- | ------ |
| Token missing, not valid, or for another audience | HTTP 401 with `resource_metadata`. |
| Scope missing | HTTP 403 with the code `insufficient_scope` and the list `missingScopes`. |
| Argument not valid for the schema | Tool result with `isError` true and the code `invalid_arguments`. Each bad value has a field error. The `field` is a JSON Pointer, for example `/status`. An argument that the schema does not name is also not valid. An unknown key has the field code `unknown_field`. A key that occurs more than one time has the field code `duplicate_field`. The check is case-sensitive, so `Status` does not fill `status`. A value that is nested deeper than 64 levels has the field code `too_deep`. The tests of the codes `too_deep` and of the size limit are in `constellation-platform-go` v0.16.0. The schemas of the helpdesk tools are flat and closed, so a client cannot reach this depth. |
| Domain refusal | Tool result with `isError` true and the code of the contract: `customer_email_taken`, `customer_not_found`, `ticket_not_found`, `customer_unknown`, `empty_update`, `validation_failed`, `invalid_page_token`, `invalid_parameter`, `ticket_closed`, `team_not_found`, `team_member_not_found`, `team_name_taken`, `team_in_use`, `team_member_limit`, `team_member_type_conflict`, `team_unknown`, `assignee_not_member`, `idempotency_key_reused`, `idempotency_request_in_progress`, or `unavailable`. A `validation_failed` result has the field errors of the contract. The message of an `unavailable` result gives the wait time in seconds. |
| Email of `lookup_customer` that is not a plain address | `invalid_arguments` with one field error at `/email`. |

The text of an error result is a JSON object with `code`, `message`, and `fields`. The text has no value of the arguments.

## Link templates resource

The resource `constellation://helpdesk/link-templates` gives the link templates. A read needs a valid token and no scope. The content is a `LinkTemplateSet` of `constellation-contracts` with the app `helpdesk` and the base URL of the config.

| Resource type | Template |
| ------------- | -------- |
| `ticket` | `{base_url}/tickets/{id}` |
| `customer` | `{base_url}/customers/{id}` |

The URLs open the ticket page and the customer page of the web UI. See `docs/web-ui.md`. A user who is not logged in goes to the login first and then comes to the page.

## Allowed origins

`HELPDESK_MCP__ALLOWED_ORIGINS` is a list of origins with a comma between them. The default is empty. A request with no `Origin` header is always accepted. A request with an `Origin` header that is not in the list gets 403. The usual clients are servers, such as Bifrost, and send no `Origin` header.

## Bifrost settings

Add the helpdesk as an MCP client in the Bifrost settings:

| Setting | Value |
| ------- | ----- |
| Connection type | HTTP (Streamable HTTP) |
| URL | `<base URL>/mcp` |
| Header | `Authorization: Bearer <token>`. The token has the audience `helpdesk` and the scopes that the agent needs. |

Bifrost adds the name of the client to the name of each tool, so the tool names have no app prefix.

## Example call

```sh
curl -sS "$BASE/mcp" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_ticket","arguments":{"ticketId":"0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0f"}}}'
```

## Telemetry

- Span `mcp.tool` for each tool call, with the attribute `mcp.tool.name`. The span has no argument and no result.
- Counter `constellation.mcp.tool.calls` with the attributes `tool` and `outcome`. The outcomes are `success`, `error`, `denied`, and `invalid`.
- The `mcpserver` package never writes the arguments or the results of a tool call to a log or a span.

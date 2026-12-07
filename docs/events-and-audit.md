# Events and audit

## Event types

The service registers the 10 event types of `api/openapi/helpdesk-event-types.json` with the events service at start. The inbound email path writes `helpdesk.message.received`. See `inbound-email.md`.

| Type | Written when | Data |
| ---- | ------------ | ---- |
| `helpdesk.customer.created` | A customer is created. | `customerId` |
| `helpdesk.customer.updated` | A real change of a customer. | `customerId` and `changedFields` (`name`, `email`, or `phone`) |
| `helpdesk.ticket.created` | A ticket is created. | `ticketId`, `number`, `status`, `priority`, and `customerId` |
| `helpdesk.ticket.updated` | A real change of the subject, the description, or the priority of a ticket. | `ticketId`, `number`, and `changedFields` (`subject`, `description`, or `priority`) |
| `helpdesk.ticket.status_changed` | A real change of the status of a ticket. | `ticketId`, `number`, `from`, and `to` |
| `helpdesk.reply.created` | An agent makes a reply (the reply is accepted for delivery). | `ticketId`, `number`, and `messageId` |
| `helpdesk.sla.breached` | An SLA target of a ticket breached. The SLA worker, the reply command, or the update command writes it. The actor is the service. | `ticketId`, `number`, `target` (`first_response` or `resolution`), `priority`, and `dueAt` |
| `helpdesk.sla_policy.updated` | A real change of an SLA policy. The subject is `sla-policies/<priority>`. | `priority` and `changedFields` (`first_response_minutes` or `resolution_minutes`) |
| `helpdesk.ticket.assigned` | A real change of the team or of the assignee of a ticket, also a clear. The status change of a ticket and the delete of a team write no such event. | `ticketId`, `number`, `teamId`, `assigneeId`, and `assigneeType` (the values after the change), and `previousTeamId` and `previousAssigneeId` (the values before the change). A value that is empty is not in the data. |
| `helpdesk.message.received` | A message of a customer comes in on a ticket, from an inbound email. `ticketCreated` is `true` if the email made the ticket, and `channel` is `email`. | `ticketId`, `number`, `messageId`, `channel`, and `ticketCreated` |

The subject of an event is `customers/<id>` for a customer and `tickets/<id>` for a ticket or a reply. The source is `/helpdesk`. The actor is the verified principal. The event data has no email, no phone, and no name. It has the ID of the customer and the names of the changed fields only. The data of a ticket event has no subject and no description of the ticket. A consumer reads the customer or the ticket through the API.

An update of a ticket that changes the status writes `helpdesk.ticket.status_changed`. An update that changes the subject, the description, or the priority writes `helpdesk.ticket.updated` with the changed fields. An update that changes both writes both events in the same transaction. The status is never in `changedFields`. An update with no real change writes no event.

The outbox writer does not check the data against the `dataSchema`. A unit test builds each event data value and checks it against the `dataSchema` of the contract file. The test finds a difference between the Go type and the contract.

## Audit entries

Each change writes an audit entry in the transaction of the change. The target is `{type: "customer", id}` for a customer, `{type: "ticket", id}` for a ticket, and `{type: "team", id}` for a team and for a change of its members. A team write has no event, except the assignment of a ticket.

| Action | Written when |
| ------ | ------------ |
| `helpdesk:customer:create` | A customer is created (`success`). |
| `helpdesk:customer:update` | A real change of a customer (`success`). The details have `changedFields`. |
| `helpdesk:ticket:create` | A ticket is created (`success`). |
| `helpdesk:ticket:update` | A real change of a ticket (`success`). The details have `changedFields` with the names of all changed fields, also `status`. A change of the status also gives `from` and `to`. |
| `helpdesk:sla_policy:update` | A real change of an SLA policy (`success`). The target is `{type: "sla_policy", id: <priority>}`. The details have `priority`, `changedFields`, and the values `from` and `to` in minutes. |
| `helpdesk:ticket:assign` | A real change of the team or of the assignee of a ticket (`success`). The target is the ticket. The details have `teamId`, `assigneeId`, `previousTeamId`, and `previousAssigneeId` (the IDs that are not empty). A repeat of the same assignment writes no entry. |
| `helpdesk:team:create` | A team is created (`success`). The target is `{type: "team", id}`. The details have no name and no description. |
| `helpdesk:team:update` | A real change of a team (`success`). The details have `changedFields` (`name` or `description`). |
| `helpdesk:team:delete` | A team is deleted (`success`). The details have `memberCount` and `closedTicketsCleared` (the number of closed tickets that lost the assignment). The delete writes no event and no audit entry for each closed ticket. |
| `helpdesk:team:add_member` | A principal becomes a member (`success`). The target is the team. The details have `teamId`, `principalId`, and `principalType`. An add of a member that exists writes no entry. |
| `helpdesk:team:remove_member` | A member is removed (`success`). The target is the team. The details have `teamId` and `principalId`. |
| `helpdesk:ticket:reply` | A reply is accepted for delivery (`success`). The target is the ticket. The details have `messageId` and `channel` (`api` or `mcp`). The entry has no text. |

The breach marking of a timer and the pause bookkeeping write no audit entry. A breach is a state of the time and not a change by a principal. The event `helpdesk.sla.breached`, a log record with the ticket ID and the target, and the metric `constellation.helpdesk.sla.breaches` keep the trail. The reply worker has the same rule for its status changes.

The summary and the details have no email, no phone, no name, no subject, and no description. The text of a customer stays in the helpdesk database.

## Refused requests

A refused write also writes an audit entry, in a short transaction of its own with a time limit of 2 seconds. The request has no change, so the entry cannot be part of one.

| Result | Case | Target |
| ------ | ---- | ------ |
| `denied` | The token lacks the scope of a write route (403). The step runs before the scope check, and for write routes only. | The customer or the ticket of the path, if the path has a valid ID. |
| `invalid` | A create or update with a field that is not valid (422), a ticket with an unknown customer (422), an email that is taken (409), an update of an unknown customer or ticket (404), or an update with no field (400). | The customer or the ticket of the path for an update. No target for a create. |

The details have the `code` of the refusal. A read writes no audit entry, also when the scope is missing. The lookup of a customer is a `POST`, but it is a read, so it writes no entry. The service finds a write route from the scope of the route. A route is a write route if its scope is in the write scope list: `helpdesk:ticket:write`, `helpdesk:customer:write`, `helpdesk:ticket:reply`, `helpdesk:sla_policy:write`, and `helpdesk:team:write`. It does not use the HTTP method. At the start, the service checks that each write route has audit data. A body that is not JSON writes no entry.

The refused entries of the ticket write routes have the actions `helpdesk:ticket:create`, `helpdesk:ticket:update`, and `helpdesk:ticket:reply` and the target type `ticket`. A refused update of an SLA policy has the action `helpdesk:sla_policy:update` and the target `{type: "sla_policy", id: <priority>}`. It is `denied` (the token has no write scope) or `invalid` (a priority that is not valid, a target out of range, or a body that is not JSON). A priority that is not valid gives no target ID. A refused assignment has the action `helpdesk:ticket:assign` and the target `ticket`. It is `denied` or `invalid` (`ticket_not_found`, `ticket_closed`, `team_unknown`, `assignee_not_member`, or `validation_failed`). A refused team or member change has the actions of the table above and the target `team`. A refused reply is `denied` (the token has no reply scope) or `invalid`. The `invalid` cases are a text that is not valid, an unknown ticket, a closed ticket (`ticket_closed`), an `Idempotency-Key` that is not valid, a key with another request (`idempotency_key_reused`), and a body that is not JSON. A repeat of a request in progress (`idempotency_request_in_progress`) writes no entry.

## The channel

A change that a tool call of the MCP server makes writes the same events and audit entries as the REST call. The details of each audit entry have one more value: `{"channel": "mcp"}`. This is true for the `success` entries and for the `denied` and `invalid` entries. An entry of a REST call has no `channel` value.

The MCP server writes refused entries for the write tools only, with the same actions, the same limit for each principal, and the same short transaction as for REST:

| Result | Case | Target |
| ------ | ---- | ------ |
| `denied` | The token lacks the scope of a write tool (HTTP 403). | For `update_customer` and `update_ticket`, the ID in the argument `customerId` or `ticketId`, if it is a valid UUID in text form. Else the entry has no target ID. No target ID for a create tool. |
| `invalid` | An argument is not valid for the schema (`invalid_arguments`, also an unknown key or a duplicate key), or a domain refusal of the command. | The same rule. A call with a duplicate ID key has no target ID, because the ID that the caller selected is not clear. |

The hooks do not write the arguments to the entry or to a log. A value that is not a valid ID never goes into the audit trail. The details of an `invalid_arguments` entry have the code `invalid_arguments`. A read tool writes no audit entry, also `lookup_customer`, and also when the scope is missing.

### The limit

A limit for each principal stops a caller that fills the audit trail. `HELPDESK_AUDIT__REFUSED_LIMIT_PER_MINUTE` (default 60) gives the largest number of refused entries of one principal in one minute. A request over the limit still gets its error response. It writes no entry. The first dropped request in a window writes a `warn` log record with the principal ID. The counter `constellation.helpdesk.audit.refused_dropped` counts the dropped entries. The limit is in each process.

## Inbound email

The inbound email path (see `inbound-email.md`) has no request principal. The actor of its events is the service client (`helpdesk`, type `service`). Its audit writer has the actor `system`. Each entry has the details `channel` with the value `email` and `inboundMessageId` with the ID of the inbound message. The entries have no address, no subject, and no text.

| Case | Events | Audit entries |
| ---- | ------ | ------------- |
| A new sender with a new ticket | `helpdesk.customer.created`, `helpdesk.ticket.created`, and `helpdesk.message.received` (`ticketCreated` is `true`) | `helpdesk:customer:create` and `helpdesk:ticket:create` (the details also have `messageId`) |
| A known sender with a new ticket | `helpdesk.ticket.created` and `helpdesk.message.received` (`ticketCreated` is `true`) | `helpdesk:ticket:create` |
| A message on a ticket | `helpdesk.message.received` (`ticketCreated` is `false`), and `helpdesk.ticket.status_changed` if a `pending` or `resolved` ticket opens again | `helpdesk:ticket:update` with `messageId` and `changedFields` (`["status"]` if the status changed, else `[]`). A change of the status also gives `from` and `to`. |

An email with an outcome that has no ticket (`ignored_*`, `rejected_*`, `limited`, `duplicate`, and `expired`) writes no event and no audit entry. It writes one row in the processed log and counts the metric `constellation.helpdesk.inbound.messages`.

## Web form

A request of the public web form (see `web-form.md`) has no principal. The actor of its events is the service client (`helpdesk`, type `service`). Its audit writer has the actor `system`. Each entry has the details `channel` with the value `web`. The entry `helpdesk:ticket:create` also has `messageId`. Each entry has the client IP address and the user agent of the request.

| Case | Events | Audit entries |
| ---- | ------ | ------------- |
| A new address | `helpdesk.customer.created`, `helpdesk.ticket.created`, and `helpdesk.message.received` (`channel` `web`, `ticketCreated` is `true`) | `helpdesk:customer:create` and `helpdesk:ticket:create` |
| The address of an existing customer | `helpdesk.ticket.created` and `helpdesk.message.received` | `helpdesk:ticket:create` |

A request with a filled hidden field, a request over a limit, and a request with a proof that is not valid write no event and no audit entry. A request never adds a message to an existing ticket.

## The Valkey streams

The relay of the outbox writes the events to `events.stream:helpdesk`. The relay of the audit outbox writes the entries to `audit.stream:helpdesk`. See `configuration.md` for the ACL of the Valkey user and for `audit.apps`.

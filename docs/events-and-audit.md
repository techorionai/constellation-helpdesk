# Events and audit

## Event types

The service registers the 5 event types of `api/openapi/helpdesk-event-types.json` with the events service at start. This version writes 2 of them. The ticket types come with the ticket operations.

| Type | Written when | Data |
| ---- | ------------ | ---- |
| `helpdesk.customer.created` | A customer is created. | `customerId` |
| `helpdesk.customer.updated` | A real change of a customer. | `customerId` and `changedFields` (`name`, `email`, or `phone`) |

The subject of an event is `customers/<id>`. The source is `/helpdesk`. The actor is the verified principal. The event data has no email, no phone, and no name. It has the ID of the customer and the names of the changed fields only. A consumer reads the customer through the API.

The outbox writer does not check the data against the `dataSchema`. A unit test builds each event data value and checks it against the `dataSchema` of the contract file. The test finds a difference between the Go type and the contract.

## Audit entries

Each change writes an audit entry in the transaction of the change. The target is `{type: "customer", id}`.

| Action | Written when |
| ------ | ------------ |
| `helpdesk:customer:create` | A customer is created (`success`). |
| `helpdesk:customer:update` | A real change of a customer (`success`). The details have `changedFields`. |

The summary and the details have no email, no phone, and no name.

## Refused requests

A refused write also writes an audit entry, in a short transaction of its own with a time limit of 2 seconds. The request has no change, so the entry cannot be part of one.

| Result | Case | Target |
| ------ | ---- | ------ |
| `denied` | The token lacks the scope of a write route (403). The step runs before the scope check, and for write routes only. | The customer or the ticket of the path, if the path has a valid ID. |
| `invalid` | A create or update with a field that is not valid (422), an email that is taken (409), an update of an unknown customer (404), or an update with no field (400). | The customer of the path for an update. No target for a create. |

The details have the `code` of the refusal. A read writes no audit entry, also when the scope is missing. The lookup of a customer is a `POST`, but it is a read, so it writes no entry. The service finds a write route from the scope of the route, a scope that ends with `:write`. It does not use the HTTP method. At the start, the service checks that each write route has audit data. A body that is not JSON writes no entry.

The `denied` entries of the ticket write routes have the actions `helpdesk:ticket:create` and `helpdesk:ticket:update` and the target type `ticket`. The next version of the service writes the same action keys.

### The limit

A limit for each principal stops a caller that fills the audit trail. `HELPDESK_AUDIT__REFUSED_LIMIT_PER_MINUTE` (default 60) gives the largest number of refused entries of one principal in one minute. A request over the limit still gets its error response. It writes no entry. The first dropped request in a window writes a `warn` log record with the principal ID. The counter `constellation.helpdesk.audit.refused_dropped` counts the dropped entries. The limit is in each process.

## The Valkey streams

The relay of the outbox writes the events to `events.stream:helpdesk`. The relay of the audit outbox writes the entries to `audit.stream:helpdesk`. See `configuration.md` for the ACL of the Valkey user and for `audit.apps`.

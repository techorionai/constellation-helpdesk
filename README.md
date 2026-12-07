# constellation-helpdesk

The helpdesk service of the Constellation platform. It keeps customers, tickets, and the messages of tickets. An agent sends a reply to the customer by email through the email service. It publishes its permission manifest to the identity service, and it registers its event types with the events service at start. It writes an event for each change through the outbox, and an audit entry for each change and for each refused change through the audit outbox.

The service also serves a web UI. See [Web UI](docs/web-ui.md).

This version has the customer operations: create, change, get, list, and lookup by email address. It has the ticket operations: create, change, get, and list.

## Docs

- [Using the help desk](docs/user-guide.md)
- [Architecture](docs/architecture.md)
- [Configuration](docs/configuration.md)
- [API](docs/api.md)
- [MCP server](docs/mcp.md)
- [Events and audit](docs/events-and-audit.md)
- [Inbound email](docs/inbound-email.md)
- [Web form](docs/web-form.md)
- [SLA timers](docs/sla.md)
- [Retention](docs/retention.md)
- [Web UI](docs/web-ui.md)
- [Development](docs/development.md)

## Quick start

```sh
go test ./...
go test -tags=integration -timeout 40m ./...
docker build -t constellation-helpdesk .
```

Add `-race` to the test commands where the machine has a C compiler. The CI runs them with `-race`.

The API contract is in `constellation-contracts`. This repository has a copy of the OpenAPI file, of the permission manifest, and of the event type file in `api/openapi/`. The file `api/openapi/CONTRACTS_VERSION` gives the release tag of the copy.

## License

MIT. See `LICENSE`.

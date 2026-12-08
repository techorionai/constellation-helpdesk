# Configuration

The service reads its settings from environment variables with the prefix `HELPDESK_`. A double underscore `__` separates the levels of a nested name. A variable with a `_FILE` form reads its value from a file where the platform-go package says so.

## Names in the Compose install

The service reads only the names of this page, with `__` between the levels. The Compose install of [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/configuration.md#names) uses other names in the `.env` file, and `compose.yaml` maps them to the names of this page. For example, the deploy name `HELPDESK_INBOUND_ADDRESSES` is the service name `HELPDESK_INBOUND__ADDRESSES`. A container that gets a deploy name directly ignores it and gives no error. For example, a container with `HELPDESK_INBOUND_ADDRESSES` keeps the inbound path off. See the names table in the deploy page for all names.

## Variables

| Variable | Default | Rule | Use |
| -------- | ------- | ---- | --- |
| `HELPDESK_LOG_LEVEL` | `INFO` | `DEBUG`, `INFO`, `WARN`, or `ERROR` | Log level. |
| `HELPDESK_HTTP__ADDR` | `:8080` | | Public listener. |
| `HELPDESK_HTTP__TRUSTED_PROXIES` | empty | Comma list of CIDR prefixes, for example `10.0.0.0/8,192.168.1.5/32` | The own reverse proxies. Only a request from these addresses can set the client IP address with `X-Forwarded-For`. The audit entries have the client IP address and the user agent. Set only proxies that you control. |
| `HELPDESK_PUBLIC_BASE_URL` | required | `https://`, or `http://localhost` for development. No path, no query, no fragment, no user info, and no `/` at the end | Public URL of the service. The MCP resource URL is `<base URL>/mcp`. The link templates use it. See `mcp.md`. |
| `HELPDESK_MCP__ALLOWED_ORIGINS` | empty | Comma list of origins. Each item has a scheme and a host and has no path | Values of the `Origin` header that the MCP endpoint accepts. A request with no `Origin` header is always accepted. |
| `HELPDESK_ADMIN__ADDR` | `:9090` | | Listener for `/livez` and `/readyz`. Do not publish it at the edge. |
| `HELPDESK_ADMIN__CHECK_TIMEOUT` | `2s` | | Time limit of the readiness checks. |
| `HELPDESK_ADMIN__DRAIN_DELAY` | `5s` | | Time that `/readyz` is 503 before the public server stops. |
| `HELPDESK_DATABASE__URL`, `HELPDESK_DATABASE__NAME` | required | platform-go `clients/postgres` rules | PostgreSQL. Also `HELPDESK_DATABASE__URL_FILE`. |
| `HELPDESK_DATABASE__MAX_CONNS` | `10` | `8` or more | Size of the pool. The migrations take 2 connections. Each retention tick takes 2. The two relays, the API, and the checks need others. |
| `HELPDESK_VALKEY__ADDRESS`, `HELPDESK_VALKEY__KEY_PREFIX` | required | platform-go `clients/valkey` rules | Valkey. Use the key prefix `helpdesk`. The service uses Valkey for the readiness check, for the event stream, and for the audit stream. |
| `HELPDESK_AUTH__ISSUER` | required | An absolute `http` or `https` URL. `https`, or `http` with `HELPDESK_AUTH__ALLOW_INSECURE_HTTP`, for the verifier | Issuer of the identity service. It is the `iss` claim that the verifier requires. It is also the issuer in `/config.json` and the origin in `connect-src` of the CSP of the web UI. |
| `HELPDESK_UI__CLIENT_ID` | `helpdesk-ui` | | ID of the public client of the web UI in identity. It goes into `/config.json`. See `web-ui.md`. |
| `HELPDESK_AUTH__JWKS_URL` | `<issuer>/.well-known/jwks.json` | | URL of the key set of identity. |
| `HELPDESK_AUTH__REFRESH_INTERVAL`, `HELPDESK_AUTH__MIN_REFETCH_INTERVAL`, `HELPDESK_AUTH__LEEWAY`, `HELPDESK_AUTH__HTTP_TIMEOUT` | `10m`, `30s`, `30s`, `5s` | Same as `auth/jwt.Config` of platform-go | Verifier settings. |
| `HELPDESK_AUTH__ALLOW_INSECURE_HTTP` | `false` | | Allows `http` for the issuer. Use it only for local compose and tests. |
| `HELPDESK_AUTH__INTROSPECT__ISSUER` | the value of `HELPDESK_AUTH__ISSUER` | `https`, or `http` with the insecure variable | Issuer for the introspection verifier of personal API tokens. |
| `HELPDESK_AUTH__INTROSPECT__URL` | `<issuer>/oauth/introspect` | | Introspection endpoint. In Compose it is the internal URL, for example `http://identity:8080/oauth/introspect`. |
| `HELPDESK_AUTH__INTROSPECT__CACHE_TTL` | `30s` | `1s` to `60s` | Longest time that an active result stays in the cache. A revoked token works for at most this time only when the revocation listener cannot read the identity stream. With the listener, a revoked token stops within seconds. |
| `HELPDESK_AUTH__INTROSPECT__REVOCATION__POLL_INTERVAL` | `1s` | `200ms` to `10s` | Time between two reads of the stream `events.stream:identity` by the revocation listener. The listener removes a revoked API token from the cache. |
| `HELPDESK_AUTH__INTROSPECT__INACTIVE_TTL`, `..._CACHE_SIZE`, `..._INACTIVE_CACHE_SIZE`, `..._MAX_CONCURRENT`, `..._MAX_CALLS_PER_SECOND`, `..._HTTP_TIMEOUT`, `..._ALLOW_INSECURE_HTTP` | `5s`, `10000`, `1000`, `16`, `20`, `5s`, `false` | Same as `auth/introspect.Config` of platform-go | Introspection settings. The calls of all instances must stay below the limits `introspect_client` and `introspect_ip` of identity. |
| `HELPDESK_CLIENT__*` | required | `auth/clientcred.Config` of platform-go | The service client `helpdesk` of identity: `ID`, `KEY_ID`, `PRIVATE_KEY` (or `PRIVATE_KEY_FILE`), `ISSUER`, `TOKEN_URL`. The service uses it to publish its manifest, to register its event types, and to call introspection. |
| `HELPDESK_IDENTITY__URL` | required | `clients/identity.Config` of platform-go | Internal URL of identity. Also `HELPDESK_IDENTITY__ALLOW_INSECURE_HTTP`. |
| `HELPDESK_EVENTS__URL` | required | `clients/events.Config` of platform-go | Internal URL of the events service. Also `HELPDESK_EVENTS__TIMEOUT` and `HELPDESK_EVENTS__ALLOW_INSECURE_HTTP`. |
| `HELPDESK_EMAIL__URL` | required | `clients/email.Config` of platform-go | Internal URL of the email service. Also `HELPDESK_EMAIL__ALLOW_INSECURE_HTTP` (default `false`, use it for local tests only). |
| `HELPDESK_EMAIL__TIMEOUT` | `10s` | `1s` to `60s` | Time limit of one request to the email service. It includes the token request. |
| `HELPDESK_EMAIL__FROM` | required | One email address, with no name | Sender address of each reply. A sender rule of the app `helpdesk` in the email service must allow it. Else each reply fails with `sender_not_allowed`. |
| `HELPDESK_EMAIL__FROM_NAME` | `Support` | 1 to 100 characters, no control character | Display name of the sender. |
| `HELPDESK_REPLIES__POLL_INTERVAL` | `2s` | `100ms` to `1m` | Time between two claims of due replies. A new reply wakes the worker at once. |
| `HELPDESK_REPLIES__MAX_AGE` | `2h` | `10m` to `24h` | Age of a pending reply after which it fails with `expired`. |
| `HELPDESK_REPLIES__LEASE` | `60s` | `30s` to `10m`, and larger than `HELPDESK_EMAIL__TIMEOUT` | Time that a claimed reply stays hidden from other instances. |
| `HELPDESK_REPLIES__BATCH_SIZE` | `10` | `1` to `100` | Largest number of replies of one claim. |
| `HELPDESK_SLA__POLL_INTERVAL` | `30s` | `5s` to `5m` | Time between two claims of due SLA targets by the SLA worker. A value out of range stops the start with an error that names the variable. See `sla.md`. |
| `HELPDESK_SLA__BATCH_SIZE` | `100` | `1` to `1000` | Largest number of SLA targets of one claim. |
| `HELPDESK_INBOUND__ADDRESSES` | empty | Comma list of email addresses, each with no name | The support addresses. An empty list turns the inbound email path off, and the consumer does not start. The service processes a message only if an envelope recipient is in the list. The compare ignores case. See `inbound-email.md`. |
| `HELPDESK_INBOUND__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR` | `20` | `1` to `1000` | Largest number of new tickets that one sender makes in one hour. |
| `HELPDESK_INBOUND__MAX_NEW_UNVERIFIED_TICKETS_PER_HOUR` | `200` | `1` to `100000` | Largest number of new tickets of all unverified senders in one hour. A sender is verified only if the DMARC verdict is `pass`. |
| `HELPDESK_INBOUND__READ_TIMEOUT` | `60s` | `5s` to `5m` | Time limit of one read of an inbound message from the email service. |
| `HELPDESK_INBOUND__CLAIM_IDLE` | `10m` | `10s` to `1h`, and 2 times `HELPDESK_INBOUND__READ_TIMEOUT` or more | Idle time after which another instance can claim an event that is not acknowledged. It must be longer than the read and the transaction. Else a second instance claims a message that the first instance still processes. |
| `HELPDESK_WEBFORM__ENABLED` | `false` | `true` or `false` | Turns the public web form on. When it is `false`, both public operations give 404 `web_form_disabled`. See `web-form.md`. |
| `HELPDESK_WEBFORM__CHALLENGE_KEY` or `HELPDESK_WEBFORM__CHALLENGE_KEY_FILE` | none | 32 bytes or more. Required when the web form is on | The key of the HMAC of the challenges. It is a secret. All instances use the same key. The value is never in a log or in an error text. |
| `HELPDESK_WEBFORM__CHALLENGE_MAX_NUMBER` | `100000` | `1000` to `10000000` | The highest number that a client tries. 100000 takes about 1 second in a browser. |
| `HELPDESK_WEBFORM__CHALLENGE_TTL` | `10m` | `1m` to `1h` | The life of a challenge. |
| `HELPDESK_WEBFORM__CHALLENGE_IP_LIMIT_PER_MINUTE` | `30` | `1` to `10000` | The largest number of challenge requests of one client IP address in one minute. |
| `HELPDESK_WEBFORM__SUBMIT_IP_LIMIT_PER_HOUR` | `10` | `1` to `10000` | The largest number of submissions of one client IP address in one hour. An IPv6 address counts by its `/64` prefix. |
| `HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR` | `5` | `1` to `1000` | The largest number of new `web` tickets for one email address in one hour. |
| `HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_HOUR` | `200` | `1` to `100000` | The largest number of new `web` tickets in one hour. |
| `HELPDESK_WEBFORM__ORG_NAME` | empty. The page uses `HELPDESK_EMAIL__FROM_NAME`. | 1 to 100 characters, no control character | The organization name that the public page `/support` shows above the title. The operator must set it, because the default is the sender name of the email. |
| `HELPDESK_WEBFORM__ALLOWED_ORIGINS` | empty | Comma list of origins with a scheme and a host, no path | The origins that CORS allows for the 2 public operations. The hosted page is on the same origin and needs no CORS. |
| `HELPDESK_AUDIT__REFUSED_LIMIT_PER_MINUTE` | `60` | `1` to `10000` | Largest number of audit entries of the results `invalid` and `denied` that one principal writes in one minute. The limit is in each process. |
| `HELPDESK_RETENTION__<JOB>__PERIOD`, `__INTERVAL`, `__BATCH_SIZE` | see `retention.md` | Same as `retention.Config` of platform-go | The 5 retention jobs `OUTBOX`, `EVENT_STREAM`, `AUDIT_OUTBOX`, `AUDIT_STREAM`, and `INBOUND_LOG`. The period of `INBOUND_LOG` must be `72h` or more. |

## The audiences

The audience of the service is the constant `helpdesk`. It is the audience for the JWT verifier and for the introspection verifier. The service does not read `HELPDESK_AUTH__AUDIENCE` or `HELPDESK_AUTH__INTROSPECT__AUDIENCE`. A value in these variables has no effect. A wrong audience would let tokens of another service in.

The service stops at start with a message that names the variable when a rule fails. These checks include the 3 start checks of the inbound path: each address of `HELPDESK_INBOUND__ADDRESSES` must be one plain email address, `HELPDESK_INBOUND__CLAIM_IDLE` must be 2 times `HELPDESK_INBOUND__READ_TIMEOUT` or more, and `HELPDESK_RETENTION__INBOUND_LOG__PERIOD` must be `72h` or more (an empty period is `168h`).

## The roles and the permissions

The manifest of the service (`api/openapi/helpdesk-manifest.json`) has 7 permissions and 3 default roles. The role `admin` has all 7 permissions, also `helpdesk:sla_policy:write` and `helpdesk:team:write`. The role `support_agent` has the 5 permissions for the customers and the tickets. The role `viewer` has the 2 read permissions. Only an admin can replace an SLA policy, and only an admin can create, change, or delete a team and change its members. A support agent can read the teams and assign a ticket.

## The Valkey user

The Valkey user of the helpdesk service needs the key pattern `~helpdesk:*`, the selectors from `ACLSelectors("helpdesk", ReadStreams("identity"), ConsumeStreams("email"))`, and the audit producer selector from `AuditProducerSelectors("helpdesk")` of `platform-go`:

```txt
(~events.stream:helpdesk +xadd +xtrim)
(~events.stream:email +xreadgroup +xack +xautoclaim +xpending +xinfo|groups +xinfo|stream +xinfo|consumers +xgroup|create +xgroup|createconsumer +xgroup|delconsumer +xrange)
(%R~events.stream:identity +xrange +xinfo|stream)
(~audit.stream:helpdesk +xadd +xtrim)
```

The revocation listener reads `events.stream:identity` with `XRANGE` and `XINFO STREAM`. The reader selector gives read access to this stream only. If the user has no read right on this stream, the listener logs a warning and tries again. Then `CACHE_TTL` stays the upper limit for a revoked API token.

The inbound consumer reads `events.stream:email` with the consumer group `helpdesk`. The consumer selector gives the group commands on this stream only. The service has no group command on any other stream. If the user has no such right, the consumer logs an error and tries again with a backoff, and no email becomes a ticket.

The Compose install of [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/operations.md#valkey) gives these selectors. Give them before you start the image. The service cannot read any audit stream. The service sends no command to an audit index.

The audit service reads only the audit streams of the apps in the trusted set `audit.apps`. Only the provisioner writes this set. As the Valkey admin, register the helpdesk service:

```txt
SADD audit.apps helpdesk
```

If `helpdesk` is not in `audit.apps`, the audit service does not read the audit stream of the helpdesk service. The entries stay in the stream until the retention job trims them.

## The service client

The service needs a client in the clients file of identity:

```yaml
clients:
  - id: helpdesk
    app: helpdesk
    name: Helpdesk service
    roles:
      - events:producer
      - email:sender
      - email:inbound_reader
    keys:
      - kid: helpdesk-2026-11
        jwk: { kty: EC, crv: P-256, x: "...", y: "..." }
```

The client needs the role `events:producer`, so that it can register its event types. It also needs the role `email:sender` of the email service, so that it can send the replies and read its own messages. The role gives the permissions `email:message:send` and `email:message:read`. The service makes two email clients, one for each scope, so that each call has the least permission. The role `email:inbound_reader` gives the scope `email:inbound:read`. The service makes a third email client with only this scope, for the read of an inbound message (`InboundMessages_get`). The client has a response limit of 64 MiB. Give the role only if the inbound path is on. The implicit role `identity:service` lets it publish its manifest and call introspection. The roles `helpdesk:support_agent` and `helpdesk:viewer` come from the manifest of the service. Give them to the clients of agents and of scripts.

## Commands

| Command | Use |
| ------- | --- |
| `helpdesk` | Start the server. |
| `helpdesk healthcheck` | Exit 0 if `/readyz` of the local admin port is 200. Else exit 1. The container health check uses it. It reads `HELPDESK_ADMIN__ADDR`. |

Telemetry uses the standard `OTEL_*` variables. See the `telemetry` package of `constellation-platform-go`.

# Development

## Commands

| Task | Command |
| ---- | ------- |
| Lint | `test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run` |
| Unit tests | `go test -race ./...` |
| Integration tests | `go test -race -tags=integration -timeout 40m ./...` |
| Generate the server code | `go generate ./...` |

The option `-race` needs a C compiler. A machine with no compiler runs the tests without it. The CI runs them with `-race`.

The commands of the web UI are in `web/`. They need Node.js 22 or later (CI uses 26).

The web UI uses these packages, with exact versions: `constellation-ui-kit` `v0.6.0` (a release tarball), the Mantine packages `core`, `hooks`, `form`, `dates`, `notifications`, `modals`, `spotlight`, and `nprogress`, `@tabler/icons-react`, `dayjs`, `@tanstack/react-query`, `zod` (v4), `openapi-fetch`, and `react-router`. The dev dependencies `postcss`, `postcss-preset-mantine`, and `postcss-simple-vars` process the CSS modules. All `@mantine/*` packages must have the same version. Use the Mantine version of the kit (now `9.9.0`). The unit tests run in the time zone UTC (`vitest.config.ts`).

| Task | Command |
| ---- | ------- |
| Install | `npm ci` |
| Lint (types, ESLint, Prettier, and the check of `schema.d.ts`) | `npm run lint` |
| Unit tests | `npm test` |
| Build into `web/dist` | `npm run build` |
| Generate the API types | `npm run generate:api` |
| Dev server | `npm run dev` |
| Browser integration test | `npm run test:integration` |

A Go build with the tag `webui` embeds `web/dist`. Run `npm run build` first. The Go lint, unit tests, and integration tests run with no tag and need no Node.js. See `web-ui.md`.

The browser integration test builds the image from the `Dockerfile` with the `docker` command, starts PostgreSQL, Valkey, identity, events, the email service, Mailpit, and the helpdesk image, and runs Playwright with Chromium. The email service and Mailpit use the image tags of `resources/test/testserver/mail.go`. The runner makes a sender rule of the app `helpdesk` for the sender address. The reply tests delete this rule and make it again, so the tests run with 1 worker. Run `npx playwright install chromium` one time before it. It needs Docker. The test data has 51 bulk tickets, so that the ticket list has a second page. The runner starts 2 helpdesk containers on the same database and Valkey. The first has the web form on, with a random challenge key, `HELPDESK_WEBFORM__CHALLENGE_MAX_NUMBER` `1000`, and the value `1000` for `HELPDESK_WEBFORM__CHALLENGE_IP_LIMIT_PER_MINUTE`, `HELPDESK_WEBFORM__SUBMIT_IP_LIMIT_PER_HOUR`, and `HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR`, because all browser tests use one client IP address. The second starts after the first, with the web form off. It gives the origin for the test of the off state (`HELPDESK_DISABLED_ORIGIN`). Each web form test uses its own email address. One test reads `audit.stream:helpdesk` with `docker exec` and the `valkey-cli` of the Valkey container.

The integration tests need Docker. They start PostgreSQL, Valkey, the identity image, the events image, the email image, and Mailpit. The first run pulls the images. Each integration test file has the build tag `integration`.

## Code generation

`internal/handlers/http/gen/helpdesk.gen.go` comes from `api/openapi/Constellation.Helpdesk.openapi.yaml` with `oapi-codegen`. The CI runs `go generate ./...` and fails if the work tree changes.

## Update the contract

1. Copy these files from a release tag of `constellation-contracts` into `api/openapi/`:
   - `generated/openapi/Constellation.Helpdesk.openapi.yaml`,
   - `services/helpdesk/manifest.json` as `helpdesk-manifest.json`,
   - `generated/event-types/helpdesk.event-types.json` as `helpdesk-event-types.json`.
2. Write the tag in `api/openapi/CONTRACTS_VERSION`.
3. Run `go generate ./...`.
4. Run the tests.

Do not change the copies by hand. A change goes into `constellation-contracts` first.

## Dockerfile

The UI stage (`ui`) uses `node:26-alpine`. It runs `npm ci` and `npm run build` in `web/`. The build stage uses `golang:1.27.4-alpine`, copies the UI build, and builds with `-tags webui`. The final stage uses `gcr.io/distroless/static-debian12:nonroot`. Both images are pinned by digest. The entry point is `/helpdesk`. The container exposes the ports 8080 and 9090. The image workflow builds the image on each pull request and pushes it on a version tag.

## The fixtures of the tests

The package `resources/test/testserver` starts one network with:

- one PostgreSQL container with the databases `identity` and `events`, and one new database for each helpdesk service,
- one Valkey container,
- the identity image `ghcr.io/techorionai/constellation-identity` with the tag `0.9.1`,
- the events image `ghcr.io/techorionai/constellation-events` with the tag `0.2.1`,
- the email image `ghcr.io/techorionai/constellation-email` with the tag `0.5.0`, and Mailpit (`axllent/mailpit`). The email service sends through Mailpit with no TLS. The tests read the emails with the Mailpit API.

The audit service does not run in the tests. The tests read `events.stream:helpdesk` and `audit.stream:helpdesk` with the Valkey admin user.

The email service makes an inbound message only from an SNS notice with a certificate URL on a host `sns.<region>.amazonaws.com`. No container and no AWS emulator can make this notice. The tests of the inbound path use a local HTTP server (`InboundServer` in `resources/test/testserver/inbound.go`) in place of the email service for `GET /v1/inbound-messages/{id}`. It checks the bearer token with the real issuer (the scope `email:inbound:read` is required), checks each response against the schema of the email OpenAPI file, and forwards each other path to the email container. The copies of the email OpenAPI file and of the email event type file are in `resources/test/testserver/emailcontract/` (see `CONTRACTS_VERSION` in that folder). A test writes the event `email.inbound.received` to `events.stream:email` with the Valkey admin user. The data agrees with the `dataSchema` of the event type file. Each test service reads with a consumer group of its own that starts at the end of the stream, because all tests share the stream. A test with the option `WithDefaultInboundGroup` uses the group `helpdesk` of production.

The identity container has the issuer `http://localhost:<port>` with a fixed host port. The test makes one P-256 key pair for each client at the start and writes the clients file. The rate limits of identity are off.

| Client ID | App | Roles |
| --------- | --- | ----- |
| `events` | `events` | None. The implicit role `identity:service` lets it publish its manifest |
| `email` | `email` | `events:producer` |
| `helpdesk` | `helpdesk` | `events:producer`, `email:sender`, `email:inbound_reader` |
| `admin-svc` | `admin` | `email:admin`. The test server uses it to make the sender rule of the app `helpdesk` for `support@example.test`. |
| `agent-svc` | `agent` | `helpdesk:support_agent` |
| `viewer-svc` | `viewer` | `helpdesk:viewer` |
| `sla-admin-svc` | `sla_admin` | `helpdesk:admin`. It has all 7 scopes of the helpdesk. |
| `reader-svc` | `reader` | `events:reader` |
| `noroles-svc` | `noroles` | None |

Identity gives a token only for the scopes of the roles of the client. A client with no role cannot get a token with a scope of the helpdesk. A test that needs a token with fewer scopes asks for a subset of the scopes of a role.

The helpdesk service runs in the test process, except in the image test. By default it connects to Valkey with an ACL user that has the key pattern `~helpdesk:*`, the producer selector, the identity read selector, the consumer selector of `events.stream:email`, and the audit producer selector, as in production. The test environment registers the app in `audit.apps`.

A test that needs a database that is not available uses the TCP proxy of the package. The test stops the proxy and starts it again.

## A personal API token

A user cannot get a personal API token in a test without the login code flow, which needs a browser. The test sends a random token with the prefix `cpat_` and expects 401 from the live introspection endpoint. This proves the wiring of introspection with the identity service. The helper `Env.APITokenUser` writes a user, the roles of the user, and a token row in the identity database. It returns the token, the token ID, and the user ID. The user ID is the `sub` of the token, so it is a UUID and it can be a team member. The tests of the teams and of the assignment use it, because a client of a service has a `sub` that is not a UUID.

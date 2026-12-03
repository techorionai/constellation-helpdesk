# Web UI

The helpdesk has a web UI. It is a single-page app (SPA) with React and Mantine. It uses `constellation-ui-kit` `v0.2.0`. The Go binary embeds the built UI and serves it on the public listener. The UI and the API use one origin.

The UI has a page for each operation of the current API: the ticket list, the ticket page, the new ticket form, the customer list, the customer page, the new customer form, and the SLA policy page. It also has one public page, the request form at `/support`.

## Pages

Each page in this table needs a login. The public page `/support` is in its own section. Each action of a page calls one REST operation. Each operation has an MCP tool with the same command (VISION sections 4 and 11.1).

| Route | Page | Operations | MCP tool of each operation |
| ----- | ---- | ---------- | -------------------------- |
| `/tickets` | Ticket list with filters, the SLA column, and the filter "SLA breached" | `Tickets_list` | `ToolListTickets` |
| `/tickets/new` | New ticket form | `Tickets_create`, `Customers_list`, `Customers_lookup` | `ToolCreateTicket`, `ToolListCustomers`, `ToolLookupCustomer` |
| `/tickets/:ticketId` | Ticket page with the SLA panel, the change form, the conversation with the author type of each reply, and the reply form | `Tickets_get`, `Tickets_update`, `Customers_get`, `TicketMessages_list`, `TicketMessages_reply` | `ToolGetTicket`, `ToolUpdateTicket`, `ToolGetCustomer`, `ToolListMessages`, `ToolReplyToTicket` |
| `/customers` | Customer list and lookup by email | `Customers_list`, `Customers_lookup` | `ToolListCustomers`, `ToolLookupCustomer` |
| `/customers/new` | New customer form | `Customers_create` | `ToolCreateCustomer` |
| `/customers/:customerId` | Customer page with the change form and the tickets of the customer | `Customers_get`, `Customers_update`, `Tickets_list` with `customerId` | `ToolGetCustomer`, `ToolUpdateCustomer`, `ToolListTickets` |
| `/settings/sla` | SLA policy page | `SlaPolicies_list`, `SlaPolicies_update` | `ToolListSlaPolicies`, `ToolUpdateSlaPolicy` |

The ticket page and the customer page are at the paths of the link templates. See `docs/mcp.md`.

- A route parameter that is not a UUID shows the "Page not found" page and sends no request. The UI also ignores a `customerId` query value that is not a UUID.
- The ticket list keeps the filters `status`, `priority`, `customerId`, and `slaBreached` and the page token in the query string. A link and the back button keep them. A change of a filter clears the page token.
- A change form sends only the changed fields. If no field changed, the save button is off. An update cannot remove the description or the phone number, so the form needs the field if the value exists.
- A change of the status to `closed` asks for a confirmation.
- The new ticket form finds a customer by exact email, or by a list of the first page of customers.
- The forms check the length limits of `docs/api.md` before a request. The server stays the source of truth.

### The public request form

The route `/support` is a public page. It needs no login. It is the page of the web form channel (see `web-form.md`).

| Route | Page | Operations | MCP tool |
| ----- | ---- | ---------- | -------- |
| `/support` | Request form with the fields name, email, subject, and request | `WebForm_createChallenge`, `WebForm_submit` | None. A visitor is not a principal of the application (VISION 11.1). |

- `Root` selects `/support` by the path of the browser before it reads `/config.json`. For this path, the page does not read `/config.json`, does not start a login, does not read a token, and sends no request to the issuer. The page sends no `Authorization` header. A failure of `/config.json` does not stop the page. The login code is in the bundle but does not run.
- The page asks for a challenge when it opens. It solves the challenge in a Web Worker (`web/src/workers/solveChallenge.ts`) with `crypto.subtle.digest('SHA-256', ...)`, while the visitor types. "Send" waits for the result and shows a progress text. The worker file is a file of the same origin, so the CSP `script-src 'self'` allows it (`worker-src` falls back to `script-src`). The CSP refuses a `blob:` worker, so the page does not use an inline worker.
- A challenge is for one request. The page asks for a new challenge after each 202, after each `invalid_proof`, and before a send with an `expires` value in `salt` that is in the past. After an `invalid_proof` the page tries one more time with a new challenge, then it shows "The check failed. Try again."
- `crypto.subtle` exists only in a secure context (HTTPS or a loopback address). On plain HTTP to another host, the page shows "The service is not available. Try again later."
- If the algorithm of the challenge is not `SHA-256`, the page starts no worker and shows "The request form is not available. Try again later."
- The hidden field `website` is outside the visible area, is out of the tab order, and has `aria-hidden="true"`. A person does not fill it. A bot fills it.
- A 202 has no body and no ticket number. The page shows "We received your request. We will reply by email.", clears the form, and asks for a new challenge.
- The page has no third-party script and sends no request to a third party.

| Answer | Text on the page |
| ------ | ---------------- |
| 404 `web_form_disabled` | "The request form is not available." The page shows no form. |
| 429 | "Too many requests. Try again later." |
| 422 `validation_failed` | The error on the field. An error of a field that is not visible (`/proof`, `/website`) goes to the general text. |
| 422 `invalid_proof` | One new try with a new challenge, then "The check failed. Try again." |
| 413 | "The text is too long." |
| A solver that finds no number | "The check failed. Try again." |
| 500, 503, 415, other codes, and network errors | "The service is not available. Try again later." |

### The web channel in the agent pages

A ticket of the web form has the channel badge "Web form". Its first message has the kind `customer_web`. The conversation shows the label "Customer", the badge "Sender not verified", and the text "The sender address is not verified." The message has no author type badge and no delivery badge. The text of the email channel ("The email checks found no proof of the sender address.") is only for `customer_email`.

### Problem map

The function `problemToForm` maps a Problem of the API to the form.

| Problem `code` | Result in the UI |
| -------------- | ---------------- |
| `validation_failed` | Each `errors[].field` pointer (for example `/subject`) goes to the error of that field. A pointer with no field shows as a general text. |
| `customer_email_taken` | Error on the email field: "Another customer has this email address." |
| `customer_unknown` | Error on the customer field: "This customer does not exist." |
| `ticket_closed` of a reply | "This ticket is closed." |
| `idempotency_request_in_progress` of a reply | "The reply is in progress. Try again." The form keeps the text and the key. |
| `idempotency_key_reused` of a reply | The Problem with its title. The form makes a new key. |
| `empty_update` | The UI sends no empty update. If it comes, the form shows the Problem. |
| `sla_policy_not_found` of `SlaPolicies_update` | "This SLA policy does not exist." on the row of the policy. |
| `validation_failed` of `SlaPolicies_update` | The error of the pointer `/firstResponseMinutes` or `/resolutionMinutes` goes to the input of that field. |
| `insufficient_scope` | "Your role does not permit this action." |
| `invalid_request` of `Customers_lookup` | Error on the email field of the lookup: "Enter a valid email address." |
| `ticket_not_found`, `customer_not_found` on a page load | The "Page not found" page. |
| Other codes | The Problem with its title. |

The UI shows no value of the request in an error, the same as the API. A lookup with no customer shows "No customer has this email address."

### Conversation and reply form

The ticket page shows the conversation under the ticket fields, and the reply form under the conversation. The ticket list and the ticket page show the channel of the ticket as a badge (`API` or `Email`).

- The conversation loads the first page of `TicketMessages_list` with `pageSize` 50. The order is the API order (oldest first). The "Load more" button loads the next page. The "Refresh" button and a sent reply load the first page again. The page has no live updates.
- The UI shows the text of a message as plain text in a `pre-wrap` block. It never makes HTML or a link from the text, because the text of a customer message is from an unknown sender.
- A text of more than 2000 characters shows the first 2000 characters and a "Show all" button. A message with `textTruncated` shows "The message is longer. The full message is not stored."
- A message of the kind `customer_email` shows the badge "Sender not verified" and the text "The email checks found no proof of the sender address." unless `senderVerified` is `true`.
- An attachment shows its file name and its size. The UI has no download.
- The reply form has one text area (1 to 65536 characters). A closed ticket has no reply form and shows "This ticket is closed."
- The UI accepts an unknown value of each response union. An unknown `kind` shows the label "Message". An unknown `channel` shows its raw value in the badge. An unknown delivery state shows the badge "Unknown". An unknown failure code shows "The email was not sent."

Each reply shows a badge for its delivery state: `pending`, `accepted`, `sent`, or `failed`. A `failed` reply shows the text of its failure code:

| Failure code | Text |
| ------------ | ---- |
| `sender_not_allowed` | "The email service does not permit the sender address." |
| `recipient_suppressed` | "The customer address is on the suppression list." |
| `rejected` | "The email service refused the email." |
| `expired` | "The email was not sent in time." |
| Another code | "The email was not sent." |

The form makes a random `Idempotency-Key` (a UUID) at the first send of a text. It keeps the key until a 202 or a change of the text. A retry after a network error, 429, 500, 503, or 409 `idempotency_request_in_progress` sends the same key and keeps the text. After a 202, the form makes a new key for the next send. After 422 `idempotency_key_reused`, the form makes a new key. The form has no request time-out.

### SLA column, SLA panel, and SLA policies

Only a ticket with an `sla` value shows SLA data. A ticket from before `v0.9.0` has no `sla` and shows no badge and no panel. The times use the clock of the browser and update every 60 seconds. A paused target does not use the clock.

- The ticket list has an SLA badge for each ticket. The rules, in this order: (1) "Breached" (red) if a target has `breached = true`, also if the target is complete or stopped. (2) Else, the running target with the nearest `dueAt`: "Overdue <time>" (red) if `dueAt` is in the past, else "Due in <time>" (yellow if less than 1 hour). (3) Else, if the resolution pauses: "Paused, <time> left" (gray). The time left is `dueAt - pausedAt`. (4) Else no badge.
- The filter "SLA breached" has the values all (no `slaBreached`), "Breached" (`slaBreached=true`), and "Not breached" (`slaBreached=false`). The value is in the query string. A change clears the page token.
- The ticket page has the SLA panel with the rows "First response" and "Resolution". The times are absolute, in the time zone of the browser.

| State of a target | Text of the row |
| ----------------- | --------------- |
| Running | "Due <dueAt>" and "<time> left", or "Overdue <time>" if `dueAt` is in the past |
| Paused | "Paused since <pausedAt>" and "<time> left. The due time moves at the end of the pause." |
| Complete | "Complete at <completedAt>" |
| Stopped | "Stopped at <stoppedAt>." The first response adds "A person resolved the ticket before the first reply." |
| Breached and running | "Breached" and "<time> over" |
| Breached and complete | "Complete at <completedAt>, breached" and "<completedAt - dueAt> over" |
| Breached and stopped | "Stopped at <stoppedAt>, breached" |
| No target | "No target" |

- After a priority change, the panel and the badge show the `sla` of the `Tickets_update` response. A target that goes away shows "No target". A new target shows its due time. A target that breaches at once shows "Breached".
- A reply of the kind `agent_reply` shows a badge of its `authorType`: "Agent" (`agent`), "Person" (`user`), "Service" (`service`), or "Workflow" (`workflow`). A reply with `actId` shows "Agent for a person". An unknown value or no value shows no badge.
- The page `/settings/sla` lists the 4 policies. Each priority has 2 inputs in minutes and a "Save" button. An empty input means no target. The form accepts 1 to 525600 and shows each value also in hours and days. "Save" is off while the row has no change. The row shows the values of the response after a save. A user without `helpdesk:sla_policy:write` gets "Your role does not permit this action." The navigation has the link "SLA policies".

### Write actions and scopes

The UI shows the write actions to each user. The kit does not give the granted scope to the app, and the API checks each scope (VISION section 6.7). A 403 shows "Your role does not permit this action."

## Folders

| Path | Content |
| ---- | ------- |
| `web/` | The npm project of the SPA. It has its own `package.json` and `package-lock.json`. |
| `web/src/` | The source code of the app. |
| `web/src/api/schema.d.ts` | The API types. `openapi-typescript` generates this file from `api/openapi/Constellation.Helpdesk.openapi.yaml`. It is in git. |
| `web/embed.go`, `web/embed_none.go` | The embed of `web/dist` with the build tag `webui`, and the empty source without the tag. |
| `internal/handlers/web/` | The handler that serves the UI. |

## The build tag

`go:embed` needs the files at compile time. The Go CI jobs do not build the UI and need no Node.js. Thus the embed is behind the build tag `webui`.

- A build with `-tags webui` embeds `web/dist`. Build the UI first with `npm run build` in `web/`.
- A build with no tag has no UI. At start the service writes the log record `the binary has no web UI`. Each UI path gives 404 with the text `The web UI is not in this build.` The path `/config.json` still works.
- The `Dockerfile` builds the UI in the stage `ui` and builds the binary with `-tags webui`. The `Dockerfile` is the only release build.

## Routes of the public listener

| Pattern | Handler |
| ------- | ------- |
| `/v1/` and `/v1` | The REST handler. The path `/v1` with no slash goes to the REST handler and gets its Problem 404. |
| `/mcp` and `/.well-known/oauth-protected-resource/mcp` | The MCP server. |
| `/` | The UI handler. |

A path outside `/v1/` gives HTML (or a 404 of the UI handler), not a Problem 404.

## The UI handler

| Request | Response |
| ------- | -------- |
| A method that is not `GET` or `HEAD` | 405 with `Allow: GET, HEAD`. |
| `GET /config.json` | 200 JSON with `issuer` and `clientId`. `Cache-Control: no-store`. |
| `GET /assets/<file>` that exists | 200. `Cache-Control: public, max-age=31536000, immutable`. Vite puts a content hash in each file name. |
| A file in the root of `dist` that exists, for example `color-scheme.js` | 200. `Cache-Control: no-cache`. |
| A missing file under `/assets/`, and a missing path whose last segment has a dot | 404 plain text. No fallback. |
| A path under `/.well-known/` | 404 plain text. An OAuth client or an MCP client probes these paths and uses its fallback on a 404. |
| Any other path, for example `/`, `/support`, `/tickets`, `/tickets/<id>`, and `/auth/callback` | 200 with `index.html`. `Cache-Control: no-cache`. |

The handler does not list a folder. It refuses a path that is not clean, for example a path with `..`.

### Headers

Each response of the UI handler has these headers:

- `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' <issuer origin>; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'`. The issuer origin is the scheme, the host, and the port of `HELPDESK_AUTH__ISSUER`.
- `X-Content-Type-Options: nosniff`.
- `Referrer-Policy: no-referrer`. The callback URL has the `code` and the `state`.
- `Cross-Origin-Opener-Policy: same-origin`.

`style-src` has `'unsafe-inline'` because Mantine sets inline styles. Scripts stay strict.

## Runtime config

The image is the same for each install. The SPA reads `/config.json` at start, before it renders the login provider. The public page `/support` does not read it.

```json
{ "issuer": "https://id.example.com", "clientId": "helpdesk-ui" }
```

The issuer is `HELPDESK_AUTH__ISSUER`. The client ID is `HELPDESK_UI__CLIENT_ID` (default `helpdesk-ui`). If the request fails, the app shows an error page with a "Try again" button.

## The public client in identity

The UI is a public client of the code flow with PKCE. Add it to the clients file of identity:

```yaml
clients:
  - id: helpdesk-ui
    app: helpdesk
    type: public
    name: Helpdesk UI
    redirect_uris:
      - https://helpdesk.example.com/auth/callback
    post_logout_redirect_uris:
      - https://helpdesk.example.com/
```

The match of a redirect URI is exact. The value of `HELPDESK_PUBLIC_BASE_URL` gives the origin. For a local test, a registered `http://127.0.0.1/auth/callback` with no port matches any port.

## Login and scopes

The user goes to the hosted login of identity with a full-page redirect, and comes back to `/auth/callback`. The kit keeps the tokens in the memory of the tab. See `docs/login.md` of `constellation-ui-kit`.

The UI requests the 6 permission keys: `helpdesk:ticket:read`, `helpdesk:ticket:write`, `helpdesk:customer:read`, `helpdesk:customer:write`, `helpdesk:ticket:reply`, and `helpdesk:sla_policy:write`. Identity gives the intersection with the permissions of the user. A `support_agent` gets the reply key. Only an `admin` gets the key `helpdesk:sla_policy:write`. A `viewer` gets the 2 read permissions and does not get the reply key. A user with no helpdesk role gets `invalid_scope`, and the kit shows the error.

The API checks the scopes on each request. The UI does not read the claims of the access token. Thus a user with read permissions can see each write action. When the user uses it, the API gives 403 and the UI shows "Your role does not permit this action."

## Local development

1. Start the helpdesk service and its dependencies, for example with the Compose install of `constellation-deploy`.
2. Add a public client with the redirect URI `http://127.0.0.1/auth/callback` to the clients file of identity.
3. In `web/`, run `npm ci` and then `npm run dev`. The dev server proxies `/v1` and `/config.json` to `http://127.0.0.1:8080`. Set `HELPDESK_DEV_TARGET` to use another address.
4. Open `http://127.0.0.1:5173`. The issuer in `/config.json` must be an issuer that the browser can reach. The kit accepts `http` only for `localhost`, `127.0.0.1`, and `[::1]`.

## The API types

After a change of the OpenAPI file, run `npm run generate:api` in `web/` and commit `src/api/schema.d.ts`. The script `npm run lint` fails if the file is not current.

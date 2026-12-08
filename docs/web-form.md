# Web form

The web form lets a person on the internet send a request to the helpdesk with no account. The service makes a ticket with the channel `web`. The hosted page is part of the web UI of this service. The Compose settings are in [constellation-deploy](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/helpdesk.md#web-form-in-the-helpdesk). See also [How customers reach you](https://github.com/techorionai/constellation-deploy/blob/v0.21.2/docs/customers.md). The Compose install uses other variable names. See [Names in the Compose install](configuration.md#names-in-the-compose-install). This page describes the 2 public operations of the service.

The web form is off by default. See `configuration.md` for the variables.

## The hosted page

The web UI serves the public page `<HELPDESK_PUBLIC_BASE_URL>/support`. It needs no login and calls the 2 operations on the same origin. See the section "The public request form" in `web-ui.md`. The page shows the organization name, the next step, and the form. After a send, it shows a confirmation with the email address that the visitor gave. The page shows "The request form is not available." if the web form is off.

The organization name comes from `HELPDESK_WEBFORM__ORG_NAME`. When it is empty, the page uses `HELPDESK_EMAIL__FROM_NAME` (default `Support`). The operator must set `HELPDESK_WEBFORM__ORG_NAME`, so the visitor sees the real name of the organization. In the Compose install, the `constellation-deploy` variable `HELPDESK_WEBFORM_ORG_NAME` gives the value.

## The operations

Both operations need no token. They are under `/v1/public/web-form/`. They are not in the scope table, and they have no MCP tool.

| Operation | Route | Result |
| --------- | ----- | ------ |
| `WebForm_createChallenge` | `POST /v1/public/web-form/challenges` | 200 with a challenge. |
| `WebForm_submit` | `POST /v1/public/web-form/submissions` | 202 with no body. The response has no ticket number. |

Each response has `Cache-Control: no-store`, `Pragma: no-cache`, and `X-Content-Type-Options: nosniff`. This is also true for each error response and for a CORS preflight response.

## The challenge

A challenge is a proof of work in the ALTCHA format. The response has `algorithm` (`SHA-256`), `challenge`, `maxnumber`, `salt`, and `signature`.

- `salt` is 16 random bytes in hexadecimal, then `?expires=<unix seconds>`.
- `challenge` is the hexadecimal `SHA-256(salt + decimal number)` for a random number from 0 to `maxnumber`.
- `signature` is the hexadecimal `HMAC-SHA-256(key, challenge + line break + salt)`. The signature covers the salt, so a client cannot change the expiry time. The key is `HELPDESK_WEBFORM__CHALLENGE_KEY`.

The client finds the number. It sends the base64 of the JSON object with `algorithm`, `challenge`, `number`, `salt`, and `signature` as the `proof` of the request. The service keeps no state for a challenge, so each instance can check a challenge of another instance. All instances must have the same key.

The proof check does these steps. Each failure gives 422 `invalid_proof`. The problem does not say which step failed.

1. The base64 and the JSON are valid, and the algorithm is `SHA-256`.
2. The HMAC of `challenge` and `salt` equals `signature`. The compare is constant-time.
3. `number` is from 0 to the configured `maxnumber`.
4. `SHA-256(salt + number)` equals `challenge`.
5. The time in `salt` is in the future and is not later than now plus the challenge life plus 1 minute.
6. The service marks the challenge as used in Valkey with `SET NX PX`. The mark ends when the challenge expires. It never lasts longer than the challenge life. A challenge that is marked gives 422.

One challenge gives one request. A request that fails a check after step 6 (for example a limit of PostgreSQL) uses the challenge. The client must get a new one.

## The order of the checks

`WebForm_submit` does the checks in this order. A cheap check comes first, and the proof check runs before any database write.

1. The web form is on, else 404 `web_form_disabled`.
2. The body size is 64 KiB or less, else 413 `content_too_large`.
3. The rate limit of the client IP address, else 429 `rate_limited`.
4. The media type is `application/json`, else 415 `unsupported_media_type`.
5. The decode and the input checks, else 422 `validation_failed` with the field errors. The decode refuses an unknown field and a duplicate key.
6. The proof, else 422 `invalid_proof`.
7. The hidden field `website`. A value gives 202 with no ticket, no event, and no audit entry. The response is the same as for a valid request.
8. The limits of PostgreSQL, else 429 `rate_limited` with `Retry-After: 3600`. Then the service makes the ticket.

`WebForm_createChallenge` does steps 1 and 3 only.

A filled hidden field with a proof that is not valid gives `invalid_proof`, so a bot learns nothing about the hidden field.

## The limits

| Limit | Variable | Default | Scope |
| ----- | -------- | ------- | ----- |
| Challenges | `HELPDESK_WEBFORM__CHALLENGE_IP_LIMIT_PER_MINUTE` | 30 | Each client IP address, in Valkey. |
| Submissions | `HELPDESK_WEBFORM__SUBMIT_IP_LIMIT_PER_HOUR` | 10 | Each client IP address, in Valkey. |
| New tickets for one address | `HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_SENDER_PER_HOUR` | 5 | The `web` tickets of the customer in the last hour, in PostgreSQL. |
| New tickets | `HELPDESK_WEBFORM__MAX_NEW_TICKETS_PER_HOUR` | 200 | All `web` tickets in the last hour, in PostgreSQL. |

An IPv6 address counts by its `/64` prefix. The client IP address is the connection peer address. The service uses `X-Forwarded-For` only from the proxies in `HELPDESK_HTTP__TRUSTED_PROXIES`. A wrong value puts all visitors in one IP bucket, so set it with care.

If Valkey does not answer, the 2 operations give 503 `unavailable`. A request over a limit of PostgreSQL writes a `warn` log record with `limit` (`sender` or `global`) and counts the metric `constellation.helpdesk.webform.submissions`. The problem does not give the limit or the key.

## The ticket

The address is not verified. A person can type any address. Each request makes a new ticket and never adds a message to an existing ticket, because a request must not add text to the ticket of another customer.

1. The service finds the customer by the address in lower case. If none exists, it makes one with the name of the form. An existing customer keeps its name.
2. It makes a ticket with the channel `web`, the priority `normal`, the subject of the form, and no description. The ticket has the SLA timers of the policy `normal` (see `sla.md`).
3. It adds a message of the kind `customer_web` with `senderVerified` `false` and the text. The text is plain text. The service does not convert or render it.
4. It writes the events and the audit entries (see `events-and-audit.md`).

The service sends no email to the customer after a request. An email to the typed address would let an attacker send emails from the helpdesk to any address.

A reply email to a `web` ticket has the fixed subject `Re: Your support request [#<number>]`. It does not copy the subject that the customer typed, because the address is not verified. The `In-Reply-To` and `References` headers do not change. The ticket keeps the submitted subject, and the UI and the API show it.

An agent must check a web request before a reply. The text is content from an unknown sender.

## CORS

CORS is only for the 2 public operations. `HELPDESK_WEBFORM__ALLOWED_ORIGINS` is a comma list of origins. The default is empty.

- A preflight from an allowed origin gets `Access-Control-Allow-Origin` with that origin, `Access-Control-Allow-Methods: POST`, `Access-Control-Allow-Headers: Content-Type`, `Access-Control-Max-Age: 600`, and `Vary: Origin`.
- A response to a request from an allowed origin has `Access-Control-Allow-Origin` and `Access-Control-Expose-Headers: Retry-After`.
- The service never sends `Access-Control-Allow-Credentials`.
- Another origin gets no CORS header.

The hosted page is on the same origin and needs no CORS.

## Set up

1. Make a key of 32 bytes or more, for example `openssl rand -hex 32`. Keep it as a secret.
2. Set `HELPDESK_WEBFORM__CHALLENGE_KEY` (or `HELPDESK_WEBFORM__CHALLENGE_KEY_FILE`) to the key. Use the same key on all instances.
3. Set `HELPDESK_HTTP__TRUSTED_PROXIES` to the addresses of your reverse proxies, so that the limit uses the address of the visitor.
4. Set `HELPDESK_WEBFORM__ORG_NAME` to the name of your organization.
5. If a form on another website calls the service, set `HELPDESK_WEBFORM__ALLOWED_ORIGINS`.
6. Set `HELPDESK_WEBFORM__ENABLED` to `true`.
7. To stop abuse, lower the limits or set `HELPDESK_WEBFORM__ENABLED` to `false`. The operations then give 404.

A botnet with many addresses and enough compute can still make tickets up to the global limit. Watch the metrics `constellation.helpdesk.webform.challenges` and `constellation.helpdesk.webform.submissions`.

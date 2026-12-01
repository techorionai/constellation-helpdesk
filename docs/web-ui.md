# Web UI

The helpdesk has a web UI. It is a single-page app (SPA) with React and Mantine. It uses `constellation-ui-kit` `v0.2.0`. The Go binary embeds the built UI and serves it on the public listener. The UI and the API use one origin.

This version has the base: the app shell, the login, and a read-only ticket list. The ticket detail, the forms, and the customer pages come in a later version.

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
| Any other path, for example `/`, `/tickets`, `/tickets/<id>`, and `/auth/callback` | 200 with `index.html`. `Cache-Control: no-cache`. |

The handler does not list a folder. It refuses a path that is not clean, for example a path with `..`.

### Headers

Each response of the UI handler has these headers:

- `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' <issuer origin>; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'`. The issuer origin is the scheme, the host, and the port of `HELPDESK_AUTH__ISSUER`.
- `X-Content-Type-Options: nosniff`.
- `Referrer-Policy: no-referrer`. The callback URL has the `code` and the `state`.
- `Cross-Origin-Opener-Policy: same-origin`.

`style-src` has `'unsafe-inline'` because Mantine sets inline styles. Scripts stay strict.

## Runtime config

The image is the same for each install. The SPA reads `/config.json` at start, before it renders the login provider.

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

The UI requests the 4 permission keys: `helpdesk:ticket:read`, `helpdesk:ticket:write`, `helpdesk:customer:read`, and `helpdesk:customer:write`. Identity gives the intersection with the permissions of the user. A `viewer` gets the 2 read permissions. A user with no helpdesk role gets `invalid_scope`, and the kit shows the error.

The API checks the scopes on each request. The UI does not read the claims of the access token. Thus a user with read permissions can see a write action in a later version. When the user uses it, the API gives 403 and the UI shows "Your role does not permit this action."

## Local development

1. Start the helpdesk service and its dependencies, for example with the Compose install of `constellation-deploy`.
2. Add a public client with the redirect URI `http://127.0.0.1/auth/callback` to the clients file of identity.
3. In `web/`, run `npm ci` and then `npm run dev`. The dev server proxies `/v1` and `/config.json` to `http://127.0.0.1:8080`. Set `HELPDESK_DEV_TARGET` to use another address.
4. Open `http://127.0.0.1:5173`. The issuer in `/config.json` must be an issuer that the browser can reach. The kit accepts `http` only for `localhost`, `127.0.0.1`, and `[::1]`.

## The API types

After a change of the OpenAPI file, run `npm run generate:api` in `web/` and commit `src/api/schema.d.ts`. The script `npm run lint` fails if the file is not current.

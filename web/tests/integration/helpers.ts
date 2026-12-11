// Shared parts of the browser tests. The runner (run.mjs) gives the values in the environment.
import { execFileSync } from 'node:child_process';
import { createPrivateKey, randomUUID, sign } from 'node:crypto';
import { expect, type Page } from '@playwright/test';

export const ORIGIN = process.env.HELPDESK_ORIGIN ?? '';
export const DISABLED_ORIGIN = process.env.HELPDESK_DISABLED_ORIGIN ?? '';
export const ISSUER = process.env.HELPDESK_ISSUER ?? '';
export const PASSWORD = process.env.HELPDESK_PASSWORD ?? '';
export const USERS = JSON.parse(process.env.HELPDESK_USERS ?? '{}') as Record<string, string>;
export const TICKETS = JSON.parse(process.env.HELPDESK_TICKETS ?? '[]') as {
  id: string;
  subject: string;
}[];
export const EXTRA = JSON.parse(process.env.HELPDESK_EXTRA ?? '{}') as {
  customer: { id: string; name: string; email: string };
  changeTicket: { id: string; subject: string };
  agentClient: { id: string; keyId: string; pem: string };
  userIds: Record<string, string>;
  valkey: { containerId: string; password: string };
  replyTickets: Record<string, { id: string; number: number; subject: string }>;
  mailpitUrl: string;
  emailUrl: string;
  issuer: string;
  helpdeskFrom: string;
  adminClient: { id: string; keyId: string; pem: string };
  identityClient: { id: string; keyId: string; pem: string };
};

export const FORBIDDEN_TEXT = 'Your role does not permit this action.';

/**
 * Collect the console errors and the CSP violations of a page. A browser logs each response with
 * a 4xx status as a console error. A test that expects such a response sets `allowResourceErrors`.
 */
export function watch(page: Page, options: { allowResourceErrors?: boolean } = {}) {
  const problems: string[] = [];
  page.on('console', (message) => {
    if (message.type() !== 'error') return;
    if (options.allowResourceErrors && message.text().startsWith('Failed to load resource')) return;
    problems.push(`console: ${message.text()}`);
  });
  page.on('pageerror', (error) => problems.push(`pageerror: ${error.message}`));
  void page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`CSP violation: ${event.violatedDirective} ${event.blockedURI}`);
    });
  });
  return problems;
}

export async function fillLogin(page: Page, email: string) {
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(PASSWORD);
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
}

/** The last `authorization` header that each page sent to the API (D15 of plan 017). */
const userTokens = new WeakMap<Page, string>();
/** The header reads that are not finished. `allHeaders()` is async, so the token can be late. */
const pendingTokens = new WeakMap<Page, Set<Promise<void>>>();

/** Record the `authorization` header of each API request of the page. */
function recordUserToken(page: Page) {
  const pending = new Set<Promise<void>>();
  pendingTokens.set(page, pending);
  page.on('request', (request) => {
    if (!request.url().startsWith(`${ORIGIN}/v1/`)) return;
    // The headers are not available after the end of the test. Then the token is not needed.
    const read: Promise<void> = request.allHeaders().then(
      (headers) => {
        if (headers['authorization']) userTokens.set(page, headers['authorization']);
      },
      () => undefined,
    );
    pending.add(read);
    void read.finally(() => pending.delete(read));
  });
}

/** Open a path of the app and log in through the hosted login of identity. */
export async function login(page: Page, email: string, path = '/tickets') {
  recordUserToken(page);
  await page.goto(`${ORIGIN}${path}`);
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`^${ISSUER}/login`));
  await fillLogin(page, email);
}

/** The scopes of the service client agent-svc. */
const SERVICE_SCOPES = [
  'helpdesk:customer:read',
  'helpdesk:customer:write',
  'helpdesk:ticket:read',
  'helpdesk:ticket:write',
  'helpdesk:ticket:reply',
];

/**
 * Call the API with the token of the service client agent-svc. Each call gets a new token,
 * because a token lives a short time and a long run would use an expired token.
 */
export async function apiCall(method: string, path: string, body?: unknown) {
  const response = await fetch(`${ORIGIN}${path}`, {
    method,
    headers: {
      authorization: `Bearer ${await adminToken(SERVICE_SCOPES, 'helpdesk', EXTRA.agentClient)}`,
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  return { status: response.status, body: (await response.json()) as Record<string, unknown> };
}

/**
 * Call the API with the access token of the page session of the logged-in user (D15 of plan 017).
 * The token has the scopes that identity granted to the user, so the call tests the real role.
 * The UI does not give the token to page scripts, so the helper reads it from an API request that
 * the page sent after the login. If the page sent no API request yet, it waits for one.
 */
export async function userApiCall(
  page: Page,
  method: string,
  path: string,
  body?: unknown,
  headers: Record<string, string> = {},
) {
  // A request can be sent while its headers are still in transit. Wait for these reads first.
  // Without this wait, the helper waits for a new request that the page never sends.
  await Promise.all([...(pendingTokens.get(page) ?? [])]);
  let authorization = userTokens.get(page);
  if (!authorization) {
    const request = await page.waitForRequest((r) => r.url().startsWith(`${ORIGIN}/v1/`), {
      timeout: 30_000,
    });
    authorization = (await request.allHeaders())['authorization'];
  }
  if (!authorization) throw new Error('userApiCall: the page sent no API request with a token');
  const response = await fetch(`${ORIGIN}${path}`, {
    method,
    headers: {
      ...headers,
      authorization,
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await response.text();
  return {
    status: response.status,
    body: (text ? JSON.parse(text) : {}) as Record<string, unknown>,
  };
}

interface AuditEvent {
  actor: string;
  data: {
    action: string;
    result: string;
    target?: { type: string; id: string };
    details?: Record<string, unknown>;
  };
}

/** Read the audit stream of the helpdesk with the valkey-cli in the Valkey container. */
export function readAuditStream(): AuditEvent[] {
  const output = execFileSync(
    'docker',
    [
      'exec',
      EXTRA.valkey.containerId,
      'valkey-cli',
      '-a',
      EXTRA.valkey.password,
      '--no-auth-warning',
      'XRANGE',
      'audit.stream:helpdesk',
      '-',
      '+',
    ],
    { encoding: 'utf8' },
  );
  // The raw output has one line for each ID, field name, and value. The value is one JSON text.
  return output
    .split('\n')
    .filter((line) => line.startsWith('{'))
    .map((line) => JSON.parse(line) as AuditEvent);
}

/** A token of the admin client of the email service. It signs a client assertion (RFC 7523). */
async function adminToken(
  scopes: string[],
  audience = 'email',
  client = EXTRA.adminClient,
): Promise<string> {
  const now = Math.floor(Date.now() / 1000);
  const b64 = (value: unknown) => Buffer.from(JSON.stringify(value)).toString('base64url');
  const head = b64({ alg: 'ES256', typ: 'JWT', kid: client.keyId });
  const claims = b64({
    iss: client.id,
    sub: client.id,
    aud: EXTRA.issuer,
    iat: now,
    exp: now + 120,
    jti: randomUUID(),
  });
  const signature = sign('sha256', Buffer.from(`${head}.${claims}`), {
    key: createPrivateKey(client.pem),
    dsaEncoding: 'ieee-p1363',
  });
  const response = await fetch(`${EXTRA.issuer}/oauth/token`, {
    method: 'POST',
    headers: { 'content-type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({
      grant_type: 'client_credentials',
      client_assertion_type: 'urn:ietf:params:oauth:client-assertion-type:jwt-bearer',
      client_assertion: `${head}.${claims}.${signature.toString('base64url')}`,
      audience,
      scope: scopes.join(' '),
    }),
  });
  const body = (await response.json()) as { access_token?: string };
  if (!response.ok || !body.access_token) throw new Error(`admin token: ${JSON.stringify(body)}`);
  return body.access_token;
}

/** Give a role to a user with the API of identity (as `run.mjs` does for the first users). */
export async function giveRole(userId: string, role: string) {
  const token = await adminToken(
    ['identity:user:write', 'identity:role:assign'],
    'identity',
    EXTRA.identityClient,
  );
  const response = await fetch(`${EXTRA.issuer}/v1/users/${userId}/roles/${role}`, {
    method: 'PUT',
    headers: { authorization: `Bearer ${token}` },
  });
  if (!response.ok) throw new Error(`give role: status ${response.status}`);
}

async function emailAdmin(method: string, path: string, scopes: string[], body?: unknown) {
  const response = await fetch(`${EXTRA.emailUrl}${path}`, {
    method,
    headers: {
      authorization: `Bearer ${await adminToken(scopes)}`,
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await response.text();
  return {
    status: response.status,
    body: text ? (JSON.parse(text) as Record<string, unknown>) : {},
  };
}

/** Delete the sender rule of the app helpdesk for the sender address (plan 010, D8). */
export async function deleteSenderRule() {
  const list = await emailAdmin('GET', '/v1/sender-rules?app=helpdesk&pageSize=100', [
    'email:sender:read',
  ]);
  const items = (list.body.items ?? []) as { id: string; value: string }[];
  for (const rule of items.filter((r) => r.value === EXTRA.helpdeskFrom)) {
    const result = await emailAdmin('DELETE', `/v1/sender-rules/${rule.id}`, [
      'email:sender:write',
    ]);
    if (result.status !== 204) throw new Error(`delete sender rule: status ${result.status}`);
  }
}

/** Make the sender rule again. A rule that exists (409) is fine. */
export async function ensureSenderRule() {
  const result = await emailAdmin('POST', '/v1/sender-rules', ['email:sender:write'], {
    app: 'helpdesk',
    kind: 'address',
    value: EXTRA.helpdeskFrom,
  });
  if (result.status !== 201 && result.status !== 409) {
    throw new Error(`make sender rule: status ${result.status}`);
  }
}

/** True if the email service has a sender rule for the sender address. */
export async function hasSenderRule(): Promise<boolean> {
  const list = await emailAdmin('GET', '/v1/sender-rules?app=helpdesk&pageSize=100', [
    'email:sender:read',
  ]);
  const items = (list.body.items ?? []) as { value: string }[];
  return items.some((r) => r.value === EXTRA.helpdeskFrom);
}

/** The emails in Mailpit with this subject. Each item has the first recipient and the text. */
export async function mailsWithSubject(subject: string): Promise<{ to: string[]; text: string }[]> {
  const response = await fetch(`${EXTRA.mailpitUrl}/api/v1/messages?limit=500`);
  const list = (await response.json()) as {
    messages: { ID: string; Subject: string; To: { Address: string }[] }[];
  };
  const out: { to: string[]; text: string }[] = [];
  for (const message of list.messages.filter((m) => m.Subject === subject)) {
    const detail = await fetch(`${EXTRA.mailpitUrl}/api/v1/message/${message.ID}`);
    const body = (await detail.json()) as { Text: string };
    out.push({ to: message.To.map((a) => a.Address), text: body.Text });
  }
  return out;
}

/** The subject that the helpdesk puts on a reply of a ticket. */
export function replySubject(ticket: { subject: string; number: number }): string {
  return `Re: ${ticket.subject} [#${ticket.number}]`;
}

/** The `h1` of the ticket page: "#N subject" (plan 024, D10). */
export function ticketHeading(page: Page, text?: string | RegExp) {
  return page.getByRole('heading', { level: 1, name: text ?? /^#\d+ / });
}

/** The side panel of the ticket page. */
export function ticketPanel(page: Page) {
  return page.getByRole('complementary', { name: 'Details' });
}

/** Change the status or the priority with the badge of the header. */
export async function chooseBadge(page: Page, field: 'Status' | 'Priority', option: string) {
  await page.getByRole('button', { name: new RegExp(`^${field}: `) }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}

/** The table of the ticket list. The cards below `sm` are in the DOM too, and CSS hides them. */
export function ticketTable(page: Page) {
  return page.getByRole('table', { name: 'Tickets' });
}

/** Open an item of the menu "More actions" of the header (UD7), for example "Edit subject". */
export async function openMoreAction(page: Page, item: string) {
  await page.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('menuitem', { name: item }).click();
}

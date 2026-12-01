// Shared parts of the browser tests. The runner (run.mjs) gives the values in the environment.
import { execFileSync } from 'node:child_process';
import { expect, type Page } from '@playwright/test';

export const ORIGIN = process.env.HELPDESK_ORIGIN ?? '';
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
  serviceToken: string;
  userIds: Record<string, string>;
  valkey: { containerId: string; password: string };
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

/** Open a path of the app and log in through the hosted login of identity. */
export async function login(page: Page, email: string, path = '/tickets') {
  await page.goto(`${ORIGIN}${path}`);
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`^${ISSUER}/login`));
  await fillLogin(page, email);
}

/** Call the API with the token of the service client agent-svc. */
export async function apiCall(method: string, path: string, body?: unknown) {
  const response = await fetch(`${ORIGIN}${path}`, {
    method,
    headers: {
      authorization: `Bearer ${EXTRA.serviceToken}`,
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  return { status: response.status, body: (await response.json()) as Record<string, unknown> };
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

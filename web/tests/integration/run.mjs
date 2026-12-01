#!/usr/bin/env node
// Browser integration runner. See docs/development.md.
// 1. Build the helpdesk image from the Dockerfile with the docker CLI.
// 2. Start PostgreSQL, Valkey, identity, events, and the helpdesk image.
// 3. Make the users with the admin API of identity. Each user accepts the invite in a browser.
// 4. Make test data with the helpdesk API and a client credentials token.
// 5. Run the Playwright tests against the helpdesk origin.
import { spawnSync } from 'node:child_process';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';
import { buildHelpdeskImage, clientToken, startStack } from './stack.mjs';

const webDir = fileURLToPath(new URL('../..', import.meta.url));
const PASSWORD = 'correct horse battery staple';

const USERS = [
  { key: 'agent', email: 'agent@example.com', name: 'Alice Agent', role: 'helpdesk:support_agent' },
  { key: 'viewer', email: 'viewer@example.com', name: 'Victor Viewer', role: 'helpdesk:viewer' },
  { key: 'nobody', email: 'nobody@example.com', name: 'Nora Nobody', role: null },
];

async function api(base, token, method, path, body) {
  const response = await fetch(`${base}${path}`, {
    method,
    headers: {
      authorization: `Bearer ${token}`,
      ...(body ? { 'content-type': 'application/json' } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await response.text();
  if (!response.ok) throw new Error(`${method} ${path}: ${response.status} ${text}`);
  return text ? JSON.parse(text) : null;
}

/** Make the users, assign the roles, and accept the invites in a real browser. */
async function makeUsers(stack) {
  const token = await clientToken(stack.issuer, stack.clients['ui-test'], 'identity', [
    'identity:user:write',
    'identity:role:assign',
  ]);
  const browser = await chromium.launch();
  try {
    for (const user of USERS) {
      const created = await api(stack.issuer, token, 'POST', '/v1/users', {
        email: user.email,
        name: user.name,
      });
      if (user.role) {
        await api(stack.issuer, token, 'PUT', `/v1/users/${created.user.id}/roles/${user.role}`);
      }
      const page = await browser.newPage();
      await page.goto(created.invite.url);
      await page.getByLabel('Password', { exact: true }).fill(PASSWORD);
      await page.getByLabel('Password again').fill(PASSWORD);
      await page.getByRole('button', { name: 'Set password' }).click();
      await page.waitForURL((url) => !url.pathname.startsWith('/invite'));
      await page.close();
    }
  } finally {
    await browser.close();
  }
}

/** Make a customer and tickets with the token of the service client agent-svc. */
async function makeData(stack) {
  const token = await clientToken(stack.issuer, stack.clients['agent-svc'], 'helpdesk', [
    'helpdesk:customer:read',
    'helpdesk:customer:write',
    'helpdesk:ticket:read',
    'helpdesk:ticket:write',
  ]);
  const customer = await api(stack.origin, token, 'POST', '/v1/customers', {
    name: 'Carla Customer',
    email: 'carla@example.com',
  });
  const subjects = ['Printer is broken', 'Cannot log in to the portal', 'Invoice question'];
  const tickets = [];
  for (const subject of subjects) {
    tickets.push(
      await api(stack.origin, token, 'POST', '/v1/tickets', {
        subject,
        customerId: customer.id,
      }),
    );
  }
  return { customer, tickets };
}

let stack;
let exitCode = 1;
try {
  console.log('== build the helpdesk image');
  const image = await buildHelpdeskImage();
  console.log('== start the containers');
  stack = await startStack(image);
  console.log('== make the users');
  await makeUsers(stack);
  console.log('== make the test data');
  const data = await makeData(stack);
  console.log('== run the browser tests');
  const result = spawnSync(
    process.execPath,
    [join(webDir, 'node_modules', '@playwright', 'test', 'cli.js'), 'test'],
    {
      cwd: webDir,
      stdio: 'inherit',
      env: {
        ...process.env,
        HELPDESK_ORIGIN: stack.origin,
        HELPDESK_ISSUER: stack.issuer,
        HELPDESK_PASSWORD: PASSWORD,
        HELPDESK_USERS: JSON.stringify(Object.fromEntries(USERS.map((u) => [u.key, u.email]))),
        HELPDESK_TICKETS: JSON.stringify(
          data.tickets.map((t) => ({ id: t.id, subject: t.subject })),
        ),
      },
    },
  );
  exitCode = result.status ?? 1;
  if (exitCode !== 0) {
    console.error('--- helpdesk container logs ---');
    console.error((await stack.logs()).slice(-4000));
  }
} catch (error) {
  console.error(error instanceof Error ? (error.stack ?? error.message) : error);
} finally {
  if (stack) await stack.stop();
}
process.exit(exitCode);

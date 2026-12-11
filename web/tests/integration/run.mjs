#!/usr/bin/env node
// Browser integration runner. See docs/development.md.
// 1. Build the helpdesk image from the Dockerfile with the docker CLI.
// 2. Start PostgreSQL, Valkey, identity, events, the email service, Mailpit, and the helpdesk image.
// 3. Make the users with the admin API of identity. Each user accepts the invite in a browser.
// 4. Make test data with the helpdesk API and a client credentials token.
//    The data has 51 bulk tickets, so that the ticket list has a second page.
// 5. Run the Playwright tests against the helpdesk origin.
import { spawnSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';
import { HELPDESK_FROM, buildHelpdeskImage, clientToken, startStack } from './stack.mjs';

const webDir = fileURLToPath(new URL('../..', import.meta.url));
const PASSWORD = 'correct horse battery staple';

const USERS = [
  { key: 'agent', email: 'agent@example.com', name: 'Alice Agent', role: 'helpdesk:support_agent' },
  { key: 'viewer', email: 'viewer@example.com', name: 'Victor Viewer', role: 'helpdesk:viewer' },
  { key: 'admin', email: 'admin@example.com', name: 'Adam Admin', role: 'helpdesk:admin' },
  { key: 'nobody', email: 'nobody@example.com', name: 'Nora Nobody', role: null },
  { key: 'lateRole', email: 'late@example.com', name: 'Lena Late', role: null },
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
  const ids = {};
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
      ids[user.key] = created.user.id;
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
  return ids;
}

/** Make the sender rule of the app helpdesk for the sender address (plan 010, D8). */
async function makeSenderRule(stack) {
  const token = await clientToken(stack.issuer, stack.clients['admin-svc'], 'email', [
    'email:sender:write',
  ]);
  await api(stack.emailUrl, token, 'POST', '/v1/sender-rules', {
    app: 'helpdesk',
    kind: 'address',
    value: HELPDESK_FROM,
  });
}

/** Make a customer and tickets with the token of the service client agent-svc. */
async function makeData(stack) {
  const token = await clientToken(stack.issuer, stack.clients['agent-svc'], 'helpdesk', [
    'helpdesk:customer:read',
    'helpdesk:customer:write',
    'helpdesk:ticket:read',
    'helpdesk:ticket:write',
    'helpdesk:ticket:reply',
  ]);
  const customer = await api(stack.origin, token, 'POST', '/v1/customers', {
    name: 'Carla Customer',
    email: 'carla@example.com',
  });
  // The 51 bulk tickets go in first. The next tickets are newer and show on the first page.
  for (let n = 1; n <= 51; n++) {
    await api(stack.origin, token, 'POST', '/v1/tickets', {
      subject: `Bulk ticket ${String(n).padStart(2, '0')}`,
      customerId: customer.id,
    });
  }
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
  // The status of the last ticket is pending. The filter test needs a ticket with another status.
  await api(stack.origin, token, 'PATCH', `/v1/tickets/${tickets[2].id}`, { status: 'pending' });
  // A ticket that the change test changes.
  const changeTicket = await api(stack.origin, token, 'POST', '/v1/tickets', {
    subject: 'Change me',
    customerId: customer.id,
  });
  // One ticket for each reply test. A reply test sends an email, so each test has its own ticket.
  const replyTickets = {};
  for (const name of ['reply', 'viewer', 'closed', 'fail', 'axe']) {
    replyTickets[name] = await api(stack.origin, token, 'POST', '/v1/tickets', {
      subject: `Reply test ${name} ${randomUUID().slice(0, 8)}`,
      customerId: customer.id,
    });
  }
  await api(stack.origin, token, 'PATCH', `/v1/tickets/${replyTickets.closed.id}`, {
    status: 'closed',
  });
  return { customer, tickets, changeTicket, replyTickets, token };
}

let stack;
let exitCode = 1;
try {
  console.log('== build the helpdesk image');
  const image = await buildHelpdeskImage();
  console.log('== start the containers');
  stack = await startStack(image);
  console.log('== make the users');
  const userIds = await makeUsers(stack);
  console.log('== make the sender rule');
  await makeSenderRule(stack);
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
        HELPDESK_DISABLED_ORIGIN: stack.disabledOrigin,
        HELPDESK_ISSUER: stack.issuer,
        HELPDESK_PASSWORD: PASSWORD,
        HELPDESK_USERS: JSON.stringify(Object.fromEntries(USERS.map((u) => [u.key, u.email]))),
        HELPDESK_TICKETS: JSON.stringify(
          data.tickets.map((t) => ({ id: t.id, subject: t.subject })),
        ),
        HELPDESK_EXTRA: JSON.stringify({
          customer: { id: data.customer.id, name: data.customer.name, email: data.customer.email },
          changeTicket: { id: data.changeTicket.id, subject: data.changeTicket.subject },
          // The key of agent-svc. The tests use it to get a new token for each API check. A token
          // lives a short time, and a run is longer than the life of one token.
          agentClient: {
            id: stack.clients['agent-svc'].id,
            keyId: stack.clients['agent-svc'].keyId,
            pem: stack.clients['agent-svc'].pem,
          },
          userIds,
          valkey: stack.valkey,
          replyTickets: Object.fromEntries(
            Object.entries(data.replyTickets).map(([name, t]) => [
              name,
              { id: t.id, number: t.number, subject: t.subject },
            ]),
          ),
          mailpitUrl: stack.mailpitUrl,
          emailUrl: stack.emailUrl,
          issuer: stack.issuer,
          helpdeskFrom: HELPDESK_FROM,
          adminClient: {
            id: stack.clients['admin-svc'].id,
            keyId: stack.clients['admin-svc'].keyId,
            pem: stack.clients['admin-svc'].pem,
          },
          identityClient: {
            id: stack.clients['ui-test'].id,
            keyId: stack.clients['ui-test'].keyId,
            pem: stack.clients['ui-test'].pem,
          },
        }),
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

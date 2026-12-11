// Browser tests of the SLA column, the SLA panel, and the SLA policy page (issue 24). The runner
// (run.mjs) starts the containers and makes the users. The tests run in serial mode, and the
// first test makes the breached ticket. The poll interval of the SLA worker is 2 seconds.
import { expect, test, type Page } from '@playwright/test';
import {
  ORIGIN,
  USERS,
  apiCall,
  chooseBadge,
  login,
  ticketPanel,
  userApiCall,
  watch,
} from './helpers';

test.describe.configure({ mode: 'serial' });
test.setTimeout(180_000);

const stamp = Date.now();
const breachedSubject = `SLA breached ${stamp}`;
const freshSubject = `SLA fresh ${stamp}`;
let breachedId = '';

async function makeTicket(subject: string, priority: string) {
  const customers = await apiCall('GET', '/v1/customers?pageSize=1');
  const customerId = ((customers.body.items as { id: string }[])[0] ?? { id: '' }).id;
  const result = await apiCall('POST', '/v1/tickets', { subject, customerId, priority });
  expect(result.status).toBe(201);
  return result.body as { id: string; number: number };
}

type Unit = 'minutes' | 'hours' | 'days';
const TITLES: Record<string, string> = {
  low: 'Low',
  normal: 'Normal',
  high: 'High',
  urgent: 'Urgent',
};

/** The edit drawer of a policy (D12). */
function drawer(page: Page) {
  return page.getByRole('dialog');
}

/** Open the edit drawer of a priority from the settings table. */
async function openPolicy(page: Page, priority: string) {
  await page.getByRole('button', { name: `Edit the ${TITLES[priority]!} policy` }).click();
  await expect(drawer(page)).toBeVisible();
}

/** The number input of a target in the open drawer. */
function amount(page: Page, field: 'First response' | 'Resolution') {
  return drawer(page).getByRole('textbox', { name: `${field}, amount` });
}

/** The unit select of a target in the open drawer. */
function unit(page: Page, field: 'First response' | 'Resolution') {
  return drawer(page).getByRole('combobox', { name: `${field}, unit` });
}

/** Set one target in the drawer of a priority and save. It returns the old number and unit. */
async function setPolicy(
  page: Page,
  priority: string,
  field: 'First response' | 'Resolution',
  value: string,
  newUnit: Unit,
): Promise<{ value: string; unit: Unit }> {
  await openPolicy(page, priority);
  const box = amount(page, field);
  await expect(box).toBeVisible();
  const old = {
    value: await box.inputValue(),
    unit: (await unit(page, field).inputValue()) as Unit,
  };
  await box.fill(value);
  await unit(page, field).click();
  await page.getByRole('option', { name: newUnit, exact: true }).click();
  // Wait for the response. The drawer closes after a saved change.
  await Promise.all([
    page.waitForResponse(
      (r) => r.url().includes(`/v1/sla-policies/${priority}`) && r.request().method() === 'PUT',
    ),
    drawer(page).getByRole('button', { name: 'Save policy' }).click(),
  ]);
  await expect(drawer(page)).toBeHidden();
  return old;
}

/** Check the value of a target in the drawer of a priority, then close the drawer with no change. */
async function expectPolicy(
  page: Page,
  priority: string,
  field: 'First response' | 'Resolution',
  value: string,
  expectedUnit: Unit,
) {
  await openPolicy(page, priority);
  await expect(amount(page, field)).toHaveValue(value);
  await expect(unit(page, field)).toHaveValue(expectedUnit);
  await drawer(page).getByRole('button', { name: 'Cancel' }).click();
  await expect(drawer(page)).toBeHidden();
}

test.describe('SLA', () => {
  test('makes the breached ticket with a 1 minute policy of the admin user', async ({ page }) => {
    await login(page, USERS.admin!, '/settings/sla');
    await expect(page.getByRole('heading', { name: 'SLA policies' })).toBeVisible();
    const old = await setPolicy(page, 'low', 'First response', '1', 'minutes');
    const ticket = await makeTicket(breachedSubject, 'low');
    breachedId = ticket.id;
    // Restore the policy at once. A policy change does not change an existing ticket.
    await setPolicy(page, 'low', 'First response', old.value, old.unit);
  });

  // E1
  test('E1 shows the breached badge and the filters in the ticket list', async ({ page }) => {
    const problems = watch(page);
    await expect
      .poll(
        async () => {
          const result = await apiCall('GET', `/v1/tickets/${breachedId}`);
          const sla = result.body.sla as { firstResponse?: { breached: boolean } } | undefined;
          return sla?.firstResponse?.breached;
        },
        { timeout: 120_000, intervals: [2_000] },
      )
      .toBe(true);
    await makeTicket(freshSubject, 'low');

    await login(page, USERS.agent!, '/tickets');
    const row = (subject: string) => page.getByRole('row', { name: new RegExp(subject) });
    await expect(row(freshSubject)).toBeVisible();
    await expect(row(freshSubject).getByText(/^Due in /)).toBeVisible();

    await page.getByRole('combobox', { name: 'SLA breached', exact: true }).click();
    await page.getByRole('option', { name: 'Breached', exact: true }).click();
    await expect(page).toHaveURL(/slaBreached=true/);
    await expect(row(breachedSubject)).toBeVisible();
    await expect(row(breachedSubject).getByText(/^Breached/)).toBeVisible();
    await expect(row(freshSubject)).toHaveCount(0);

    await page.getByRole('combobox', { name: 'SLA breached', exact: true }).click();
    await page.getByRole('option', { name: 'Not breached', exact: true }).click();
    await expect(page).toHaveURL(/slaBreached=false/);
    await expect(row(freshSubject)).toBeVisible();
    await expect(row(breachedSubject)).toHaveCount(0);
    // 47-E5: the list and the detail page show the same "Breached" text, in the same color.
    await page.getByRole('combobox', { name: 'SLA breached', exact: true }).click();
    await page.getByRole('option', { name: 'Breached', exact: true }).click();
    await expect(row(breachedSubject)).toBeVisible();
    const listText = await row(breachedSubject)
      .getByText(/^Breached/)
      .innerText();
    await expect(row(breachedSubject).locator('[data-sla-status="breached"]')).toBeVisible();
    await page.goto(`${ORIGIN}/tickets/${breachedId}`);
    const detail = ticketPanel(page).getByText(/^Breached/);
    await expect(detail).toBeVisible();
    const text =
      /^Breached (less than 1 minute|\d+ (minutes?|hours?|days?)( \d+ (minutes?|hours?))?) ago$/;
    expect(await detail.innerText()).toMatch(text);
    // The badge shows its text in capitals with CSS, and `innerText` gives the capitals.
    expect(listText.toLowerCase()).toMatch(new RegExp(text.source.toLowerCase()));
    expect(problems).toEqual([]);
  });

  // E2
  test('E2 shows the 2 due times in the SLA panel of a new urgent ticket', async ({ page }) => {
    const ticket = await makeTicket(`SLA urgent ${stamp}`, 'urgent');
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    const panel = ticketPanel(page);
    await expect(panel.getByText('First response')).toBeVisible();
    await expect(panel.getByText('Resolution')).toBeVisible();
    await expect(panel.getByText(/^Due in /)).toHaveCount(2);
    await expect(panel.getByRole('progressbar')).toHaveCount(2);
  });

  // 48-E3, 48-E4
  test('E3 sets the high resolution target to 7 days, and the API value is 10080', async ({
    page,
  }) => {
    await login(page, USERS.admin!, '/settings/sla');
    const old = await setPolicy(page, 'high', 'Resolution', '7', 'days');
    try {
      await page.reload();
      await expectPolicy(page, 'high', 'Resolution', '7', 'days');
      const api = await apiCall('GET', '/v1/sla-policies');
      const high = (api.body.items as { priority: string; resolutionMinutes?: number }[]).find(
        (p) => p.priority === 'high',
      );
      expect(high?.resolutionMinutes).toBe(10080);
      await expect(page.getByText('10080')).toHaveCount(0);
    } finally {
      await setPolicy(page, 'high', 'Resolution', old.value, old.unit);
    }
  });

  test('E4 shows 25 hours for a target of 1500 minutes', async ({ page }) => {
    await login(page, USERS.admin!, '/settings/sla');
    const old = await setPolicy(page, 'normal', 'Resolution', '1500', 'minutes');
    try {
      await page.reload();
      await expectPolicy(page, 'normal', 'Resolution', '25', 'hours');
    } finally {
      await setPolicy(page, 'normal', 'Resolution', old.value, old.unit);
    }
  });

  // 32-I5 (replaces E4): the agent sees a read-only table, and the API refuses the change.
  test('32-I5 shows the read views to the agent user, and the API gives 403', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/settings/sla');
    await expect(page.getByRole('table', { name: 'SLA policies' })).toBeVisible();
    await expect(page.getByText('Your role can only read the SLA policies.')).toBeVisible();
    await expect(page.getByRole('textbox')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^Edit the / })).toHaveCount(0);
    const before = await apiCall('GET', '/v1/sla-policies');
    const result = await userApiCall(page, 'PUT', '/v1/sla-policies/high', {
      resolutionMinutes: 5000,
    });
    expect(result.status).toBe(403);
    const after = await apiCall('GET', '/v1/sla-policies');
    expect(after.body).toEqual(before.body);
    expect(problems).toEqual([]);
  });

  // E5
  test('E5 shows the urgent due times after the agent user changes the priority', async ({
    page,
  }) => {
    const ticket = await makeTicket(`SLA priority ${stamp}`, 'low');
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    const panel = ticketPanel(page);
    const first = panel.getByText(/^Due in /).first();
    await expect(first).toBeVisible();
    const lowDue = await first.innerText();
    await chooseBadge(page, 'Priority', 'Urgent');
    await expect(page.getByRole('button', { name: /^Priority: Urgent/ })).toBeVisible();
    await expect(first).not.toHaveText(lowDue);
    // The urgent first response target is 60 minutes, so the time left is less than 1 hour.
    await expect(first).toHaveText(/^Due in \d+ minutes?$/);
    const api = await apiCall('GET', `/v1/tickets/${ticket.id}`);
    expect(api.body.priority).toBe('urgent');
  });
});

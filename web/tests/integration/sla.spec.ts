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

/** Read the value of a policy input of a priority row. */
function input(page: Page, priority: string, field: 'First response' | 'Resolution') {
  return page
    .getByRole('form', { name: `Change the ${priority} policy` })
    .getByRole('textbox', { name: `${field} (minutes)` });
}

/** Set one input of a policy row and save. It returns the old value. */
async function setPolicy(
  page: Page,
  priority: string,
  field: 'First response' | 'Resolution',
  value: string,
): Promise<string> {
  const box = input(page, priority, field);
  await expect(box).toBeVisible();
  const old = await box.inputValue();
  await box.fill(value);
  const form = page.getByRole('form', { name: `Change the ${priority} policy` });
  // Wait for the response. "Save" is also off while the request runs, so the button state alone
  // does not show that the service saved the policy.
  await Promise.all([
    page.waitForResponse(
      (r) => r.url().includes(`/v1/sla-policies/${priority}`) && r.request().method() === 'PUT',
    ),
    form.getByRole('button', { name: 'Save' }).click(),
  ]);
  // After a save the row shows the response, and "Save" is off.
  await expect(form.getByRole('button', { name: 'Save' })).toBeDisabled();
  await expect(input(page, priority, field)).toHaveValue(value);
  return old;
}

test.describe('SLA', () => {
  test('makes the breached ticket with a 1 minute policy of the admin user', async ({ page }) => {
    await login(page, USERS.admin!, '/settings/sla');
    await expect(page.getByRole('heading', { name: 'SLA policies' })).toBeVisible();
    const old = await setPolicy(page, 'low', 'First response', '1');
    const ticket = await makeTicket(breachedSubject, 'low');
    breachedId = ticket.id;
    // Restore the policy at once. A policy change does not change an existing ticket.
    await setPolicy(page, 'low', 'First response', old);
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

  // E3
  test('E3 changes the high resolution target as the admin user and keeps it after a reload', async ({
    page,
  }) => {
    await login(page, USERS.admin!, '/settings/sla');
    const old = await setPolicy(page, 'high', 'Resolution', '1500');
    try {
      await page.reload();
      await expect(input(page, 'high', 'Resolution')).toHaveValue('1500');
    } finally {
      await setPolicy(page, 'high', 'Resolution', old);
    }
  });

  // 32-I5 (replaces E4): the agent sees a read-only table, and the API refuses the change.
  test('32-I5 shows a read-only table to the agent user, and the API gives 403', async ({
    page,
  }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/settings/sla');
    const table = page.getByRole('table');
    await expect(table.getByRole('row', { name: /normal/ })).toBeVisible();
    await expect(page.getByRole('textbox')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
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
    await chooseBadge(page, 'Priority', 'Urgent priority');
    await expect(page.getByRole('button', { name: /^Priority: Urgent priority/ })).toBeVisible();
    await expect(first).not.toHaveText(lowDue);
    // The urgent first response target is 60 minutes, so the time left is less than 1 hour.
    await expect(first).toHaveText(/^Due in \d+ minutes?$/);
    const api = await apiCall('GET', `/v1/tickets/${ticket.id}`);
    expect(api.body.priority).toBe('urgent');
  });
});

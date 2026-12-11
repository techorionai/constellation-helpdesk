// Browser tests of the ticket pages and the customer pages (issue 12). The runner (run.mjs) starts
// the containers and makes the users and the data.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import {
  EXTRA,
  ORIGIN,
  TICKETS,
  USERS,
  apiCall,
  chooseBadge,
  fillLogin,
  login,
  openMoreAction,
  readAuditStream,
  ticketHeading,
  ticketPanel,
  ticketTable,
  userApiCall,
  watch,
} from './helpers';

test.setTimeout(120_000);

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label, exact: true }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}

test.describe('ticket pages and customer pages', () => {
  // I1, #31 I1 and I2
  test('I1 creates a customer, then a ticket for it from the customer page', async ({ page }) => {
    const problems = watch(page);
    const email = `i1-${Date.now()}@example.com`;
    await login(page, USERS.agent!, '/customers/new');
    await page.getByLabel('Name').fill('Ivo Customer');
    await page.getByLabel('Email').fill(email);
    await page.getByRole('button', { name: 'Create customer' }).click();
    await expect(page).toHaveURL(/\/customers\/[0-9a-f-]{36}$/);
    await expect(page.getByRole('heading', { name: 'Ivo Customer' })).toBeVisible();
    // #31 I2: the notification of each change.
    await expect(page.getByText('Customer created')).toBeVisible();
    await page.getByRole('link', { name: 'New ticket' }).click();
    await expect(page).toHaveURL(/\/tickets\/new\?customerId=/);
    await expect(page.getByRole('combobox', { name: 'Customer' })).toHaveValue('Ivo Customer');
    await page.getByLabel('Subject').fill('Ticket of Ivo');
    await page.getByRole('button', { name: 'Create ticket' }).click();
    await expect(page).toHaveURL(/\/tickets\/[0-9a-f-]{36}$/);
    await expect(page.getByText('Ticket created')).toBeVisible();
    await expect(ticketHeading(page)).toBeVisible();
    await expect(ticketPanel(page).getByRole('link', { name: 'Ivo Customer' })).toBeVisible();
    await expect(ticketPanel(page).getByText(email)).toBeVisible();
    const id = new URL(page.url()).pathname.split('/').pop();
    const api = await apiCall('GET', `/v1/tickets/${id}`);
    expect(api.status).toBe(200);
    expect(api.body.subject).toBe('Ticket of Ivo');
    expect(api.body.status).toBe('open');
    // I10
    expect(problems).toEqual([]);
  });

  // I2
  test('I2 changes the status and the priority, and the audit entry is the same as for REST', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = EXTRA.changeTicket;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    await chooseBadge(page, 'Status', 'Resolved');
    // #31 I2: each change saves at once and shows a notification with "Undo".
    await expect(page.getByText('Status changed')).toBeVisible();
    await expect(page.getByRole('button', { name: /^Status: Resolved/ })).toBeVisible();
    await chooseBadge(page, 'Priority', 'Urgent');
    await expect(page.getByText('Priority changed')).toBeVisible();
    await expect(page.getByRole('button', { name: /^Priority: Urgent/ })).toBeVisible();
    await page.reload();
    await expect(page.getByRole('button', { name: /^Status: Resolved/ })).toBeVisible();
    await expect(page.getByRole('button', { name: /^Priority: Urgent/ })).toBeVisible();
    await expect
      .poll(
        () =>
          readAuditStream().filter(
            (e) =>
              e.data.action === 'helpdesk:ticket:update' &&
              e.data.result === 'success' &&
              e.data.target?.id === ticket.id &&
              e.actor === EXTRA.userIds.agent,
          ).length,
        { timeout: 30_000 },
      )
      .toBeGreaterThan(0);
    const entries = readAuditStream().filter(
      (e) =>
        e.data.action === 'helpdesk:ticket:update' &&
        e.data.target?.id === ticket.id &&
        e.actor === EXTRA.userIds.agent,
    );
    expect(entries[0]!.data.details?.channel).toBeUndefined();
    // I10
    expect(problems).toEqual([]);
  });

  // I3
  test('I3 filters the ticket list by status and restores the list with the back button', async ({
    page,
  }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/tickets');
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toBeVisible();
    await choose(page, 'Status', 'Pending');
    await expect(page).toHaveURL(/status=pending/);
    await expect(ticketTable(page).getByText('Invoice question')).toBeVisible();
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toHaveCount(0);
    await page.goBack();
    await expect(page).not.toHaveURL(/status=/);
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toBeVisible();
    // I10
    expect(problems).toEqual([]);
  });

  // I5
  test('I5 opens a ticket link with no session, and shows the ticket after the login', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = TICKETS[0]!;
    await page.goto(`${ORIGIN}/tickets/${ticket.id}`);
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await fillLogin(page, USERS.agent!);
    await expect(page).toHaveURL(`${ORIGIN}/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    await expect(page.getByText(ticket.subject).first()).toBeVisible();
    // I10
    expect(problems).toEqual([]);
  });

  // I6
  test('I6 opens a customer link with no session, and shows the customer to a viewer', async ({
    page,
  }) => {
    const problems = watch(page);
    await page.goto(`${ORIGIN}/customers/${EXTRA.customer.id}`);
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await fillLogin(page, USERS.viewer!);
    await expect(page).toHaveURL(`${ORIGIN}/customers/${EXTRA.customer.id}`);
    await expect(page.getByRole('heading', { name: EXTRA.customer.name })).toBeVisible();
    await expect(page.getByText(EXTRA.customer.email, { exact: true })).toBeVisible();
    // I10
    expect(problems).toEqual([]);
  });

  // 32-I3 (replaces I7) and 47-E7: the viewer sees no write action, and the API refuses the change.
  test('32-I3 shows no "Save" and no reply form to a viewer, and the API gives 403', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = TICKETS[0]!;
    await login(page, USERS.viewer!, `/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    await expect(ticketPanel(page)).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Conversation' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
    await expect(page.getByRole('textbox', { name: 'Reply' })).toHaveCount(0);
    const result = await userApiCall(page, 'PATCH', `/v1/tickets/${ticket.id}`, {
      priority: 'urgent',
    });
    expect(result.status).toBe(403);
    const api = await apiCall('GET', `/v1/tickets/${ticket.id}`);
    expect(api.body.priority).toBe('normal');
    // I10
    expect(problems).toEqual([]);
  });

  // I8
  test('I8 shows the error on the email field for an email that exists in other case', async ({
    page,
  }) => {
    const problems = watch(page, { allowResourceErrors: true });
    await login(page, USERS.agent!, '/customers/new');
    await page.getByLabel('Name').fill('Carla Twin');
    await page.getByLabel('Email').fill(EXTRA.customer.email.toUpperCase());
    await page.getByRole('button', { name: 'Create customer' }).click();
    await expect(page.getByText('Another customer has this email address.')).toBeVisible();
    await expect(page).toHaveURL(`${ORIGIN}/customers/new`);
    const lookup = await apiCall('POST', '/v1/customers:lookup', { email: EXTRA.customer.email });
    expect(lookup.body.id).toBe(EXTRA.customer.id);
    // I10
    expect(problems).toEqual([]);
  });

  // I9
  test('I9 finds a customer by email on the customer list', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/customers');
    await page.getByLabel('Find a customer by email').fill(EXTRA.customer.email);
    // D9: the lookup runs after 300 ms. The route changes only when the user pushes Enter.
    await expect(page.getByRole('status')).toContainText('One customer has this email.');
    await expect(page).toHaveURL(`${ORIGIN}/customers`);
    await page.getByLabel('Find a customer by email').press('Enter');
    await expect(page).toHaveURL(`${ORIGIN}/customers/${EXTRA.customer.id}`);
    await expect(page.getByRole('heading', { name: EXTRA.customer.name })).toBeVisible();
    // I10
    expect(problems).toEqual([]);
  });

  // I11
  test('I11 has no axe violation on the ticket page, the customer page, and the 2 forms', async ({
    page,
  }) => {
    await login(page, USERS.agent!, `/tickets/${TICKETS[0]!.id}`);
    for (const [path, ready] of [
      [`/tickets/${TICKETS[0]!.id}`, ticketHeading(page)],
      ['/tickets/new', page.getByRole('heading', { name: 'New ticket' })],
      [`/customers/${EXTRA.customer.id}`, page.getByRole('heading', { name: EXTRA.customer.name })],
      ['/customers/new', page.getByRole('heading', { name: 'New customer' })],
    ] as const) {
      await page.goto(`${ORIGIN}${path}`);
      await expect(ready).toBeVisible();
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations, path).toEqual([]);
    }
  });

  // #31 I5
  test('31-I5 has no axe violation on each page in the light and the dark scheme', async ({
    page,
  }) => {
    await login(page, USERS.agent!, '/tickets');
    const pages = [
      ['/tickets', ticketTable(page).getByText(TICKETS[0]!.subject)],
      [`/tickets/${TICKETS[0]!.id}`, ticketHeading(page)],
      ['/tickets/new', page.getByRole('heading', { name: 'New ticket' })],
      ['/customers', page.getByRole('heading', { name: 'Customers' })],
      [`/customers/${EXTRA.customer.id}`, page.getByRole('heading', { name: EXTRA.customer.name })],
      ['/customers/new', page.getByRole('heading', { name: 'New customer' })],
      ['/settings/sla', page.getByRole('heading', { name: 'SLA policies' })],
      ['/support', page.getByRole('button', { name: 'Send request' })],
    ] as const;
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      for (const [path, ready] of pages) {
        await page.goto(`${ORIGIN}${path}`);
        await expect(ready).toBeVisible();
        await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', scheme);
        const results = await new AxeBuilder({ page }).analyze();
        expect(results.violations, `${scheme} ${path}`).toEqual([]);
      }
    }
  });

  // #31 review finding R11 (guideline 7.4)
  test('31-R11 asks before the user leaves a page with a changed form', async ({ page }) => {
    const problems = watch(page);
    const ticket = TICKETS[0]!;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    await openMoreAction(page, 'Edit subject');
    await page.getByRole('textbox', { name: 'Subject' }).fill(`${ticket.subject} changed`);
    const nav = page.getByRole('link', { name: 'Customers', exact: true });
    await nav.click();
    const modal = page.getByRole('dialog', { name: 'Unsaved changes' });
    await expect(modal).toBeVisible();
    await modal.getByRole('button', { name: 'Stay on page' }).click();
    await expect(modal).toBeHidden();
    await expect(page).toHaveURL(new RegExp(`/tickets/${ticket.id}$`));
    await expect(page.getByRole('textbox', { name: 'Subject' })).toHaveValue(
      `${ticket.subject} changed`,
    );
    await nav.click();
    await modal.getByRole('button', { name: 'Leave page' }).click();
    await expect(page).toHaveURL(/\/customers$/);
    // The change was not saved.
    const api = await apiCall('GET', `/v1/tickets/${ticket.id}`);
    expect(api.body.subject).toBe(ticket.subject);
    expect(problems).toEqual([]);
  });
});

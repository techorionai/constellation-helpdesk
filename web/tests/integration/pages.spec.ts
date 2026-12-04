// Browser tests of the ticket pages and the customer pages (issue 12). The runner (run.mjs) starts
// the containers and makes the users and the data.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import {
  EXTRA,
  FORBIDDEN_TEXT,
  ORIGIN,
  TICKETS,
  USERS,
  apiCall,
  fillLogin,
  login,
  readAuditStream,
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
    await expect(page.getByRole('combobox', { name: 'Customer' })).toHaveValue(
      `Ivo Customer (${email})`,
    );
    await page.getByLabel('Subject').fill('Ticket of Ivo');
    await page.getByRole('button', { name: 'Create ticket' }).click();
    await expect(page).toHaveURL(/\/tickets\/[0-9a-f-]{36}$/);
    await expect(page.getByText('Ticket created')).toBeVisible();
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
    await expect(page.getByRole('link', { name: `Ivo Customer (${email})` })).toBeVisible();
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
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
    await choose(page, 'Status', 'resolved');
    await choose(page, 'Priority', 'urgent');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Priority: urgent')).toBeVisible();
    // #31 I2
    await expect(page.getByText('Ticket saved')).toBeVisible();
    await page.reload();
    await expect(page.getByRole('combobox', { name: 'Status' })).toHaveValue('resolved');
    await expect(page.getByRole('combobox', { name: 'Priority' })).toHaveValue('urgent');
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
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    await choose(page, 'Status', 'pending');
    await expect(page).toHaveURL(/status=pending/);
    await expect(page.getByText('Invoice question')).toBeVisible();
    await expect(page.getByText(TICKETS[0]!.subject)).toHaveCount(0);
    await page.goBack();
    await expect(page).not.toHaveURL(/status=/);
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    // I10
    expect(problems).toEqual([]);
  });

  // I4
  test('I4 shows the next page of a list with more than one page', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    await expect(page.getByText('Bulk ticket 01')).toHaveCount(0);
    await page.getByRole('button', { name: 'Next page' }).click();
    await expect(page.getByText('Bulk ticket 01')).toBeVisible();
    await expect(page.getByText(TICKETS[0]!.subject)).toHaveCount(0);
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
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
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
    await expect(page.getByText(`Email: ${EXTRA.customer.email}`)).toBeVisible();
    // I10
    expect(problems).toEqual([]);
  });

  // I7
  test('I7 shows the role text when a viewer changes a ticket, and the ticket stays', async ({
    page,
  }) => {
    const problems = watch(page, { allowResourceErrors: true });
    const ticket = TICKETS[0]!;
    await login(page, USERS.viewer!, `/tickets/${ticket.id}`);
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
    await choose(page, 'Priority', 'urgent');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText(FORBIDDEN_TEXT)).toBeVisible();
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
    await page.getByRole('button', { name: 'Find customer' }).click();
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
      [`/tickets/${TICKETS[0]!.id}`, page.getByRole('heading', { name: /^Ticket \d+$/ })],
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
      ['/tickets', page.getByText(TICKETS[0]!.subject)],
      [`/tickets/${TICKETS[0]!.id}`, page.getByRole('heading', { name: /^Ticket \d+$/ })],
      ['/tickets/new', page.getByRole('heading', { name: 'New ticket' })],
      ['/customers', page.getByRole('heading', { name: 'Customers' })],
      [`/customers/${EXTRA.customer.id}`, page.getByRole('heading', { name: EXTRA.customer.name })],
      ['/customers/new', page.getByRole('heading', { name: 'New customer' })],
      ['/settings/sla', page.getByRole('heading', { name: 'SLA policies' })],
      ['/support', page.getByRole('button', { name: 'Send' })],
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
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
    await page.getByLabel('Subject').fill(`${ticket.subject} changed`);
    const nav = page.getByRole('link', { name: 'Customers', exact: true });
    await nav.click();
    const modal = page.getByRole('dialog', { name: 'Unsaved changes' });
    await expect(modal).toBeVisible();
    await modal.getByRole('button', { name: 'Stay on page' }).click();
    await expect(modal).toBeHidden();
    await expect(page).toHaveURL(new RegExp(`/tickets/${ticket.id}$`));
    await expect(page.getByLabel('Subject')).toHaveValue(`${ticket.subject} changed`);
    await nav.click();
    await modal.getByRole('button', { name: 'Leave page' }).click();
    await expect(page).toHaveURL(/\/customers$/);
    // The change was not saved.
    const api = await apiCall('GET', `/v1/tickets/${ticket.id}`);
    expect(api.body.subject).toBe(ticket.subject);
    expect(problems).toEqual([]);
  });
});

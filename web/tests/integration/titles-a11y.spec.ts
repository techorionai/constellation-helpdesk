// Browser tests of the page titles, the skip link, the focus of the ticket list filters, and axe
// with an open notification (issue 45). The runner (run.mjs) starts the containers.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { EXTRA, ORIGIN, USERS, login, userApiCall, watch } from './helpers';

test.setTimeout(180_000);

const stamp = Date.now();

/** Press Tab until the element has the focus. A loop is bounded. */
async function tabTo(page: Page, name: string) {
  const target = page.getByRole('combobox', { name, exact: true });
  for (let i = 0; i < 40; i += 1) {
    await page.keyboard.press('Tab');
    if (await target.evaluate((el) => el === document.activeElement)) return target;
  }
  throw new Error(`Tab did not reach ${name}`);
}

test.describe('page titles, skip link, focus, and notifications', () => {
  // 45-I1
  test('45-I1 each page has its title, and the title changes after a client-side navigation', async ({
    page,
  }) => {
    await login(page, USERS.admin!, '/tickets');
    await expect(page).toHaveTitle('Tickets - Helpdesk');
    await page.getByRole('link', { name: 'Customers' }).click();
    await expect(page).toHaveTitle('Customers - Helpdesk');
    await page.getByRole('link', { name: 'Teams' }).click();
    await expect(page).toHaveTitle('Teams - Helpdesk');
    await page.getByRole('link', { name: 'SLA policies' }).click();
    await expect(page).toHaveTitle('SLA policies - Helpdesk');
    for (const [path, title] of [
      ['/tickets/new', 'New ticket - Helpdesk'],
      ['/customers/new', 'New customer - Helpdesk'],
      ['/nowhere', 'Page not found - Helpdesk'],
      [`/customers/${EXTRA.customer.id}`, 'Customer - Helpdesk'],
    ] as const) {
      await page.goto(`${ORIGIN}${path}`);
      await expect(page).toHaveTitle(title);
    }
    const ticket = Object.values(EXTRA.replyTickets)[0]!;
    await page.goto(`${ORIGIN}/tickets/${ticket.id}`);
    await expect(page).toHaveTitle(`Ticket ${ticket.number} - Helpdesk`);
    expect(await page.title()).not.toContain(ticket.subject);
    // 45-E3: the customer title has no customer name.
    expect(await page.title()).not.toContain(EXTRA.customer.name);
  });

  // 45-I2
  test('45-I2 the skip link moves the focus to main and does not change the URL', async ({
    page,
  }) => {
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByRole('heading', { name: 'Tickets', exact: true })).toBeVisible();
    const url = page.url();
    const length = await page.evaluate(() => history.length);
    await page.keyboard.press('Tab');
    const link = page.getByRole('link', { name: 'Skip to main content' });
    await expect(link).toBeFocused();
    await expect(link).toBeVisible();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('main')).toBeFocused();
    expect(page.url()).toBe(url);
    expect(await page.evaluate(() => history.length)).toBe(length);
    await page.keyboard.press('Tab');
    const inMain = await page.evaluate(() =>
      document.querySelector('main')?.contains(document.activeElement),
    );
    expect(inMain).toBe(true);
  });

  // 45-I3
  test('45-I3 the filters of the ticket list show a 2px outline when focused', async ({ page }) => {
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByRole('heading', { name: 'Tickets', exact: true })).toBeVisible();
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`${ORIGIN}/tickets`);
      await expect(page.getByRole('heading', { name: 'Tickets', exact: true })).toBeVisible();
      for (const name of ['Status', 'Priority', 'SLA breached']) {
        const input = await tabTo(page, name);
        const style = await input.evaluate((el) => {
          const s = getComputedStyle(el);
          return { width: s.outlineWidth, style: s.outlineStyle };
        });
        expect(style, `${scheme} ${name}`).toEqual({ width: '2px', style: 'solid' });
      }
    }
  });

  // 45-I4 and 45-E2
  test('45-I4 has no axe violation while the notification "Customer created" shows', async ({
    page,
  }) => {
    await login(page, USERS.agent!, '/customers/new');
    await page.getByLabel('Name').fill('Notify Customer');
    await page.getByLabel('Email').fill(`i45-${stamp}@example.com`);
    await page.getByRole('button', { name: 'Create customer' }).click();
    const notification = page.getByText('Customer created');
    for (const scheme of ['light', 'dark'] as const) {
      await expect(notification, scheme).toBeVisible();
      await page.emulateMedia({ colorScheme: scheme });
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations, scheme).toEqual([]);
      await expect(notification, scheme).toBeVisible();
      await expect(page.getByRole('button', { name: 'Close notification' }).first()).toBeVisible();
    }
  });

  // 45-I5
  test('45-I5 has no axe violation while the error notification "Team not found" shows', async ({
    page,
  }) => {
    const problems = watch(page, { allowResourceErrors: true });
    await login(page, USERS.admin!, '/teams');
    await expect(page.getByRole('heading', { name: 'Teams', exact: true })).toBeVisible();
    const name = `Gone Team ${stamp}`;
    const team = await userApiCall(page, 'POST', '/v1/teams', { name });
    expect(team.status).toBe(201);
    await page.reload();
    await page.getByRole('button', { name: `Actions for team ${name}` }).click();
    await page.getByRole('menuitem', { name: 'Rename' }).click();
    const dialog = page.getByRole('dialog', { name: 'Rename team' });
    await dialog.getByRole('textbox', { name: 'Name' }).fill(`${name} B`);
    const removed = await userApiCall(page, 'DELETE', `/v1/teams/${team.body.id}`);
    expect(removed.status).toBe(204);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('Team not found')).toBeVisible();
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations, scheme).toEqual([]);
    }
    expect(problems.filter((p) => !p.includes('Failed to load resource'))).toEqual([]);
  });

  // 45-I6
  test('45-I6 the public form and the no role page have their titles', async ({ page }) => {
    await page.goto(`${ORIGIN}/support`);
    await expect(page).toHaveTitle('Contact support - Helpdesk');
    await login(page, USERS.nobody!);
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    await expect(page).toHaveTitle('No help desk role - Helpdesk');
  });
});

// Browser tests of the lists, the scope gates, and the Spotlight (issue 32, plan 017). The runner
// (run.mjs) starts the containers and makes the users and the data. The data has 51 bulk tickets,
// so the ticket list has more than 2 pages of 25 rows.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { EXTRA, ORIGIN, TICKETS, USERS, login, watch } from './helpers';

test.setTimeout(120_000);

const table = (page: Page) => page.getByRole('table', { name: 'Tickets' });
const rows = (page: Page) => table(page).locator('tbody tr');

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label, exact: true }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}

/**
 * Run axe on the page. The kit `UserMenu` button has the accessible name "User menu" and shows the
 * initials of the user. For the viewer user ("VV"), axe reports `label-content-name-mismatch`. The
 * button is part of the kit, not of this app, so the check leaves it out. The kit follow-up issue
 * fixes the button.
 */
function axe(page: Page) {
  return new AxeBuilder({ page }).exclude('[aria-label="User menu"]').analyze();
}

/** The text of the first ticket link of the list. */
async function firstRow(page: Page) {
  return (await table(page).getByRole('link').first().textContent()) ?? '';
}

test.describe('lists, scopes, and Spotlight', () => {
  // 32-I1
  test('32-I1 pages through the ticket list, goes back, and changes the page size', async ({
    page,
  }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    await expect(rows(page)).toHaveCount(25);
    await expect(page.getByText('Page 1', { exact: true })).toBeVisible();
    const page1 = await firstRow(page);

    await page.getByRole('button', { name: 'Next page' }).click();
    await expect(page).toHaveURL(/pageToken=.+&page=2/);
    await expect(page.getByText('Page 2', { exact: true })).toBeVisible();
    await expect(table(page).getByRole('link').first()).not.toHaveText(page1);
    const page2 = await firstRow(page);

    await page.getByRole('button', { name: 'Next page' }).click();
    await expect(page).toHaveURL(/page=3/);
    await expect(page.getByText('Page 3', { exact: true })).toBeVisible();
    await expect(page.getByText('Bulk ticket 01')).toBeVisible();

    await page.goBack();
    await expect(page).toHaveURL(/page=2/);
    await expect(page.getByText('Page 2', { exact: true })).toBeVisible();
    await expect(table(page).getByRole('link').first()).toHaveText(page2);

    await choose(page, 'Rows per page', '50');
    await expect(page).toHaveURL(`${ORIGIN}/tickets?pageSize=50`);
    await expect(page.getByText('Page 1', { exact: true })).toBeVisible();
    await expect(rows(page)).toHaveCount(50);
    await expect(table(page).getByRole('link').first()).toHaveText(page1);
    expect(problems).toEqual([]);
  });

  // 32-I2
  test('32-I2 filters by status and by SLA breached, and opens a ticket from the list', async ({
    page,
  }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    await choose(page, 'Status', 'pending');
    await expect(page).toHaveURL(/status=pending/);
    await choose(page, 'SLA breached', 'Not breached');
    await expect(page).toHaveURL(/status=pending/);
    await expect(page).toHaveURL(/slaBreached=false/);
    const link = table(page).getByRole('link', { name: /Invoice question/ });
    await expect(link).toBeVisible();
    await expect(page.getByText(TICKETS[0]!.subject)).toHaveCount(0);
    await link.click();
    await expect(page).toHaveURL(`${ORIGIN}/tickets/${TICKETS[2]!.id}`);
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
    expect(problems).toEqual([]);
  });

  // 32-I6
  test('32-I6 finds a ticket by ID and a customer by email in the Spotlight', async ({ page }) => {
    // The search of a ticket ID also calls Customers_get, and the 404 is a correct answer (D12).
    const problems = watch(page, { allowResourceErrors: true });
    const ticket = TICKETS[0]!;
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByText(ticket.subject)).toBeVisible();

    await page.keyboard.press('ControlOrMeta+k');
    const search = page.getByRole('textbox', { name: 'Search' });
    await expect(search).toBeVisible();
    await search.fill(ticket.id);
    const result = page.getByRole('dialog').getByText(/^Ticket #\d+$/);
    await expect(result).toBeVisible();
    await result.click();
    await expect(page).toHaveURL(`${ORIGIN}/tickets/${ticket.id}`);
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();

    await page.getByRole('heading', { name: /^Ticket \d+$/ }).click();
    await page.keyboard.press('ControlOrMeta+k');
    await expect(search).toBeVisible();
    await search.fill(EXTRA.customer.email);
    const customer = page.getByRole('dialog').getByText(EXTRA.customer.name, { exact: true });
    await expect(customer).toBeVisible();
    await customer.click();
    await expect(page).toHaveURL(`${ORIGIN}/customers/${EXTRA.customer.id}`);
    await expect(page.getByRole('heading', { name: EXTRA.customer.name })).toBeVisible();
    // No CSP violation and no console error.
    expect(problems).toEqual([]);
  });

  // 32-I8
  test('32-I8 has no axe violation on the lists, the viewer ticket page, and the Spotlight', async ({
    page,
  }) => {
    await login(page, USERS.viewer!, '/tickets');
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    const pages = [
      ['/tickets', page.getByText(TICKETS[0]!.subject)],
      ['/customers', page.getByRole('link', { name: EXTRA.customer.name }).first()],
      [`/tickets/${TICKETS[0]!.id}`, page.getByLabel('Ticket values')],
    ] as const;
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      for (const [path, ready] of pages) {
        await page.goto(`${ORIGIN}${path}`);
        await expect(ready).toBeVisible();
        await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', scheme);
        const results = await axe(page);
        expect(results.violations, `${scheme} ${path}`).toEqual([]);
      }
      await page.keyboard.press('ControlOrMeta+k');
      await page.getByRole('textbox', { name: 'Search' }).fill(TICKETS[0]!.id);
      await expect(page.getByRole('dialog').getByText(/^Ticket #\d+$/)).toBeVisible();
      const results = await axe(page);
      expect(results.violations, `${scheme} Spotlight`).toEqual([]);
      await page.keyboard.press('Escape');
    }
  });
});

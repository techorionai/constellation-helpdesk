// Browser tests of the customer page, the lists, the teams page, the SLA read views, and the web
// form states (issue 48, plan 025). The runner (run.mjs) starts the containers and makes the users
// and the data. The tests run in serial mode.
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import {
  DISABLED_ORIGIN,
  EXTRA,
  ORIGIN,
  USERS,
  apiCall,
  login,
  openMoreAction,
  readAuditStream,
  userApiCall,
  watch,
} from './helpers';

test.describe.configure({ mode: 'serial' });
test.setTimeout(180_000);

const stamp = Date.now();

test.describe('customers, teams, SLA, and web form redesign', () => {
  // 48-E1
  test('E1 edits the name, the email, and the phone of a customer in place', async ({ page }) => {
    const problems = watch(page);
    const made = await apiCall('POST', '/v1/customers', {
      name: `Edit Customer ${stamp}`,
      email: `edit-${stamp}@example.com`,
      phone: '+49 100',
    });
    expect(made.status).toBe(201);
    const id = made.body.id as string;
    await login(page, USERS.agent!, `/customers/${id}`);
    await expect(
      page.getByRole('heading', { name: `Edit Customer ${stamp}`, level: 1 }),
    ).toBeVisible();

    await openMoreAction(page, 'Edit name');
    await page.getByRole('textbox', { name: 'Name' }).fill(`Renamed ${stamp}`);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Name changed')).toBeVisible();
    await expect(page.getByRole('heading', { name: `Renamed ${stamp}`, level: 1 })).toBeVisible();

    await openMoreAction(page, 'Edit email');
    await page.getByRole('textbox', { name: 'Email' }).fill(`changed-${stamp}@example.com`);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Email changed')).toBeVisible();

    await page.getByRole('button', { name: 'Edit phone' }).click();
    await page.getByRole('textbox', { name: 'Phone' }).fill('+49 200');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Phone changed')).toBeVisible();

    await page.reload();
    await expect(page.getByRole('heading', { name: `Renamed ${stamp}`, level: 1 })).toBeVisible();
    const aside = page.getByRole('complementary', { name: 'Customer details' });
    // The email is below the h1 and not in the side panel (UD11).
    await expect(page.locator('main')).toContainText(`changed-${stamp}@example.com`);
    await expect(aside).toContainText('+49 200');
    const api = await apiCall('GET', `/v1/customers/${id}`);
    expect(api.body).toMatchObject({ name: `Renamed ${stamp}`, phone: '+49 200' });
    // One audit entry for each of the 3 saves.
    await expect
      .poll(
        () =>
          readAuditStream().filter(
            (e) =>
              e.data.action === 'helpdesk:customer:update' &&
              e.data.result === 'success' &&
              e.data.target?.id === id &&
              e.actor === EXTRA.userIds.agent,
          ).length,
        { timeout: 30_000 },
      )
      .toBeGreaterThanOrEqual(3);
    expect(problems).toEqual([]);
  });

  // 48-E2
  test('E2 shows the tickets in the first screen, and has no horizontal scroll at 375 px', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await login(page, USERS.agent!, `/customers/${EXTRA.customer.id}`);
    const tickets = page.getByRole('heading', { name: 'Tickets', level: 2 });
    await expect(tickets).toBeVisible();
    await expect(tickets).toBeInViewport();
    await page.setViewportSize({ width: 375, height: 812 });
    await page.reload();
    await expect(tickets).toBeVisible();
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
    const aside = page.getByRole('complementary', { name: 'Customer details' });
    const ticketsBox = await tickets.boundingBox();
    const asideBox = await aside.boundingBox();
    expect(asideBox!.y).toBeGreaterThan(ticketsBox!.y);
  });

  // 48-E5
  test('E5 adds the admin with "Add me" and removes the member with Undo', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.admin!, '/teams');
    const name = `E2E Members ${stamp}`;
    const team = await userApiCall(page, 'POST', '/v1/teams', { name });
    expect(team.status).toBe(201);
    await page.reload();
    await page.getByRole('button', { name, exact: true }).click();
    await page.getByRole('button', { name: 'Add me', exact: true }).click();
    const table = page.getByRole('table', { name: `Members of ${name}` });
    await expect(table).toBeVisible();
    await expect(page.getByRole('button', { name: 'Add me', exact: true })).toHaveCount(0);
    await expect(table.locator('.mantine-Badge-root')).toHaveCount(0);
    await page.getByRole('button', { name: /^Remove / }).click();
    await expect(page.getByText('Member removed')).toBeVisible();
    await page.getByRole('button', { name: 'Undo' }).click();
    await expect(table.getByRole('row')).toHaveCount(2);
    expect(problems).toEqual([]);
  });

  // 48-E6
  test('E6 shows cards on the customer list and a table on the teams page at 375 px', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, USERS.agent!, '/customers');
    await expect(page.locator('ul[aria-label="Customers"]')).toBeVisible();
    await expect(page.getByRole('table', { name: 'Customers' })).toBeHidden();
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
    await page.goto(`${ORIGIN}/teams`);
    // The teams page shows a table at all widths (UD12). The "Changed" column is hidden.
    await expect(page.getByRole('table', { name: 'Teams' })).toBeVisible();
    await expect(page.locator('ul[aria-label="Teams"]')).toHaveCount(0);
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
  });

  // 48-E8
  test('E8 shows the closed state of the web form with the web form turned off', async ({
    page,
  }) => {
    await page.goto(`${DISABLED_ORIGIN}/support`);
    await expect(page.getByText('The request form is not available.')).toBeVisible();
    await expect(page.getByRole('textbox')).toHaveCount(0);
    await expect(page.getByText('Send us your request.')).toHaveCount(0);
  });

  // 48-E9
  test('E9 has no axe violation on the changed pages in both schemes at 375 px and 1280 px', async ({
    page,
  }) => {
    await login(page, USERS.admin!, '/customers');
    for (const width of [375, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      for (const scheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme: scheme });
        for (const path of [
          '/customers',
          `/customers/${EXTRA.customer.id}`,
          '/teams',
          '/settings/sla',
          '/support',
        ]) {
          await page.goto(`${ORIGIN}${path}`);
          await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
          await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', scheme);
          await page.waitForLoadState('networkidle');
          const results = await new AxeBuilder({ page }).analyze();
          expect(results.violations, `${width} ${scheme} ${path}`).toEqual([]);
        }
      }
    }
  });
});

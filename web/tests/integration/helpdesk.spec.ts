// Browser tests with the real helpdesk image, identity, and events in containers.
// The runner (run.mjs) starts the containers and makes the users and the data.
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import {
  EXTRA,
  ORIGIN,
  TICKETS,
  USERS,
  fillLogin,
  giveRole,
  login,
  ticketHeading,
  ticketTable,
  watch,
} from './helpers';

test.setTimeout(90_000);

test.describe('helpdesk web UI', () => {
  // I5
  test('I5 shows the login page with no session', async ({ page }) => {
    const problems = watch(page);
    await page.goto(`${ORIGIN}/tickets`);
    await expect(page.getByText('Help desk').first()).toBeVisible();
    await expect(page.getByRole('button', { name: 'Log in', exact: true })).toBeVisible();
    // I11
    expect(problems).toEqual([]);
  });

  // I6
  test('I6 logs in as agent and shows the tickets', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.agent!);
    await expect(page).toHaveURL(`${ORIGIN}/tickets`);
    for (const ticket of TICKETS) {
      await expect(ticketTable(page).getByText(ticket.subject)).toBeVisible();
    }
    await page.getByRole('button', { name: 'User menu' }).click();
    await expect(page.getByText(USERS.agent!).first()).toBeVisible();
    expect(page.url()).not.toContain('code=');
    // I11
    expect(problems).toEqual([]);
  });

  // I7
  test('I7 logs in as viewer and shows the tickets', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.viewer!);
    await expect(page).toHaveURL(`${ORIGIN}/tickets`);
    for (const ticket of TICKETS) {
      await expect(ticketTable(page).getByText(ticket.subject)).toBeVisible();
    }
    // I11
    expect(problems).toEqual([]);
  });

  // I8 (I1 of plan 020)
  test('I8 shows the no role page for a user with no helpdesk role and sends no API token', async ({
    page,
  }) => {
    const problems = watch(page);
    const apiAuth: (string | undefined)[] = [];
    page.on('request', (request) => {
      if (new URL(request.url()).pathname.startsWith('/v1/')) {
        apiAuth.push(request.headers()['authorization']);
      }
    });
    await login(page, USERS.nobody!);
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    await expect(
      page.getByText('You have no help desk role. Ask an admin to give you one.'),
    ).toBeVisible();
    await expect(page).toHaveURL(`${ORIGIN}/tickets`);
    expect(apiAuth.filter(Boolean)).toEqual([]);
    expect(problems).toEqual([]);
  });

  // I8a (I2 of plan 020)
  test('I8a the no role page has no axe violation in both schemes', async ({ page }) => {
    await login(page, USERS.nobody!);
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      const results = await new AxeBuilder({ page }).analyze();
      expect(results.violations).toEqual([]);
    }
  });

  // I8b (I3 of plan 020)
  test('I8b a page load after the error shows the login page with no error', async ({ page }) => {
    await login(page, USERS.nobody!);
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    await page.goto(`${ORIGIN}/tickets`);
    await expect(page.getByText('Log in to continue.')).toBeVisible();
    await expect(page.getByText(/invalid_scope/)).toHaveCount(0);
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
  });

  // I8c (I4 of plan 020)
  test('I8c a reload after the error shows no invalid_state', async ({ page }) => {
    await login(page, USERS.nobody!);
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    await page.reload();
    await expect(page.getByText('Log in to continue.')).toBeVisible();
    await expect(page.getByText(/invalid_state/)).toHaveCount(0);
    await expect(page.getByText('Login failed')).toHaveCount(0);
  });

  // I8d (I5 of plan 020)
  test('I8d Try again opens the ticket list after the admin gives a role', async ({
    page,
    browser,
  }) => {
    await login(page, USERS.lateRole!);
    await expect(page.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    await giveRole(EXTRA.userIds['lateRole']!, 'helpdesk:viewer');
    const apiAuth: (string | undefined)[] = [];
    page.on('request', (request) => {
      if (new URL(request.url()).pathname.startsWith('/v1/')) {
        apiAuth.push(request.headers()['authorization']);
      }
    });
    await page.getByRole('button', { name: 'Try again' }).click();
    for (const ticket of TICKETS) {
      await expect(ticketTable(page).getByText(ticket.subject)).toBeVisible();
    }
    await expect(page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible();
    expect(apiAuth.filter(Boolean).length).toBeGreaterThan(0);
    // The user nobody has no role and stays with no role.
    const context = await browser.newContext();
    const other = await context.newPage();
    await login(other, USERS.nobody!);
    await expect(other.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    await context.close();
  });

  // I9
  test('I9 keeps the session after a reload with no login form', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toBeVisible();
    const visited: string[] = [];
    page.on('framenavigated', (frame) => visited.push(new URL(frame.url()).pathname));
    await page.reload();
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toBeVisible();
    expect(visited).not.toContain('/login');
  });

  // I10
  test('I10 logs out and shows the login page for a new open', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toBeVisible();
    await page.getByRole('button', { name: 'User menu' }).click();
    await page.getByRole('menuitem', { name: 'Log out' }).click();
    // The app sends "/" to "/tickets". The login page shows for the user with no session.
    await expect(page.getByRole('button', { name: 'Log in', exact: true })).toBeVisible();
    await page.goto(`${ORIGIN}/tickets`);
    await expect(page.getByRole('button', { name: 'Log in', exact: true })).toBeVisible();
  });

  // I12
  test('I12 serves the app for a link template URL', async ({ page }) => {
    const response = await page.goto(`${ORIGIN}/tickets/${TICKETS[0]!.id}`);
    expect(response?.status()).toBe(200);
    await expect(page.getByRole('button', { name: 'Log in', exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await fillLogin(page, USERS.agent!);
    await expect(page).toHaveURL(`${ORIGIN}/tickets/${TICKETS[0]!.id}`);
    // The ticket page of #12 replaces the not found page of #11.
    await expect(ticketHeading(page)).toBeVisible();
    await expect(page.getByText(TICKETS[0]!.subject).first()).toBeVisible();
  });

  // I13
  test('I13 has no axe violation on the ticket list', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(ticketTable(page).getByText(TICKETS[0]!.subject)).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations).toEqual([]);
  });
});

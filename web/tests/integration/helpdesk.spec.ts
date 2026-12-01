// Browser tests with the real helpdesk image, identity, and events in containers.
// The runner (run.mjs) starts the containers and makes the users and the data.
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { ORIGIN, TICKETS, USERS, fillLogin, login, watch } from './helpers';

test.setTimeout(90_000);

test.describe('helpdesk web UI', () => {
  // I5
  test('I5 shows the login page with no session', async ({ page }) => {
    const problems = watch(page);
    await page.goto(`${ORIGIN}/tickets`);
    await expect(page.getByText('Helpdesk').first()).toBeVisible();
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
      await expect(page.getByText(ticket.subject)).toBeVisible();
    }
    await page.getByRole('button', { name: 'User menu' }).click();
    await expect(page.getByText(USERS.agent!)).toBeVisible();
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
      await expect(page.getByText(ticket.subject)).toBeVisible();
    }
    // I11
    expect(problems).toEqual([]);
  });

  // I8
  test('I8 shows invalid_scope for a user with no helpdesk role and sends no API token', async ({
    page,
  }) => {
    const apiAuth: (string | undefined)[] = [];
    page.on('request', (request) => {
      if (new URL(request.url()).pathname.startsWith('/v1/')) {
        apiAuth.push(request.headers()['authorization']);
      }
    });
    await login(page, USERS.nobody!);
    await expect(page.getByText(/invalid_scope/)).toBeVisible();
    expect(apiAuth.filter(Boolean)).toEqual([]);
  });

  // I9
  test('I9 keeps the session after a reload with no login form', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    const visited: string[] = [];
    page.on('framenavigated', (frame) => visited.push(new URL(frame.url()).pathname));
    await page.reload();
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    expect(visited).not.toContain('/login');
  });

  // I10
  test('I10 logs out and shows the login page for a new open', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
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
    await expect(page.getByRole('heading', { name: /^Ticket \d+$/ })).toBeVisible();
    await expect(page.getByText(TICKETS[0]!.subject).first()).toBeVisible();
  });

  // I13
  test('I13 has no axe violation on the ticket list', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations).toEqual([]);
  });
});

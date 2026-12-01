// Browser tests with the real helpdesk image, identity, and events in containers.
// The runner (run.mjs) starts the containers and makes the users and the data.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';

const ORIGIN = process.env.HELPDESK_ORIGIN ?? '';
const ISSUER = process.env.HELPDESK_ISSUER ?? '';
const PASSWORD = process.env.HELPDESK_PASSWORD ?? '';
const USERS = JSON.parse(process.env.HELPDESK_USERS ?? '{}') as Record<string, string>;
const TICKETS = JSON.parse(process.env.HELPDESK_TICKETS ?? '[]') as {
  id: string;
  subject: string;
}[];

test.setTimeout(90_000);

/** Collect the console errors and the CSP violations of a page. */
function watch(page: Page) {
  const problems: string[] = [];
  page.on('console', (message) => {
    if (message.type() === 'error') problems.push(`console: ${message.text()}`);
  });
  page.on('pageerror', (error) => problems.push(`pageerror: ${error.message}`));
  void page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (event) => {
      console.error(`CSP violation: ${event.violatedDirective} ${event.blockedURI}`);
    });
  });
  return problems;
}

async function fillLogin(page: Page, email: string) {
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(PASSWORD);
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
}

/** Open a path of the app and log in through the hosted login of identity. */
async function login(page: Page, email: string, path = '/tickets') {
  await page.goto(`${ORIGIN}${path}`);
  await page.getByRole('button', { name: 'Log in', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`^${ISSUER}/login`));
  await fillLogin(page, email);
}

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
    await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
  });

  // I13
  test('I13 has no axe violation on the ticket list', async ({ page }) => {
    await login(page, USERS.agent!);
    await expect(page.getByText(TICKETS[0]!.subject)).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations).toEqual([]);
  });
});

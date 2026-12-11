// Browser tests of the ticket detail page and the ticket list redesign (issue 47, plan 024). The
// runner (run.mjs) starts the containers and makes the users and the data. The tests run in
// serial mode. Each test makes its own tickets, so the order of the other specs does not matter.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import {
  EXTRA,
  ORIGIN,
  USERS,
  apiCall,
  chooseBadge,
  login,
  mailsWithSubject,
  readAuditStream,
  replySubject,
  ticketHeading,
  ticketPanel,
  userApiCall,
  watch,
} from './helpers';

test.describe.configure({ mode: 'serial' });
test.setTimeout(180_000);

const stamp = Date.now();

async function makeTicket(subject: string, priority = 'normal') {
  const result = await apiCall('POST', '/v1/tickets', {
    subject,
    customerId: EXTRA.customer.id,
    priority,
  });
  expect(result.status).toBe(201);
  return result.body as { id: string; number: number; subject: string };
}

const statusBadge = (page: Page, status: string) =>
  page.getByRole('button', { name: new RegExp(`^Status: ${status}`) });

test.describe('ticket detail and list redesign', () => {
  // 47-E1
  test('47-E1 shows the first customer message in the first screen at 1280x800', async ({
    page,
  }) => {
    const problems = watch(page);
    const subject = `Redesign web form ${stamp}`;
    const text = 'The printer on the third floor does not print. The error light is on.';
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`${ORIGIN}/support`);
    await page.getByLabel('Name').fill('Vera Visitor');
    await page.getByLabel('Email').fill(`redesign-${stamp}@example.com`);
    await page.getByLabel('Subject').fill(subject);
    await page.getByRole('textbox', { name: 'Request' }).fill(text);
    const [response] = await Promise.all([
      page.waitForResponse(
        (r) =>
          r.url().endsWith('/v1/public/web-form/submissions') && r.request().method() === 'POST',
      ),
      page.getByRole('button', { name: 'Send' }).click(),
    ]);
    expect(response.status()).toBe(202);
    let id = '';
    await expect
      .poll(
        async () => {
          const list = await apiCall('GET', '/v1/tickets?pageSize=50');
          const items = list.body.items as { id: string; subject: string }[];
          id = items.find((t) => t.subject === subject)?.id ?? '';
          return id;
        },
        { timeout: 60_000, intervals: [1_000] },
      )
      .not.toBe('');
    await login(page, USERS.agent!, `/tickets/${id}`);
    await expect(ticketHeading(page, new RegExp(subject))).toBeVisible();
    const message = page
      .getByRole('listitem')
      .filter({ hasText: 'The printer on the third floor' });
    await expect(message).toBeVisible();
    await expect(message).toBeInViewport({ ratio: 1 });
    expect(problems).toEqual([]);
  });

  // 47-E2
  test('47-E2 changes the status with the badge, then Undo, and the audit has an entry for each', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = await makeTicket(`Redesign status ${stamp}`);
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    await chooseBadge(page, 'Status', 'Pending');
    await expect(page.getByText('Status changed')).toBeVisible();
    await expect(statusBadge(page, 'Pending')).toBeVisible();
    await page.reload();
    await expect(statusBadge(page, 'Pending')).toBeVisible();
    await chooseBadge(page, 'Status', 'Resolved');
    await page.getByRole('button', { name: 'Undo' }).click();
    await expect(statusBadge(page, 'Pending')).toBeVisible();
    await page.reload();
    await expect(statusBadge(page, 'Pending')).toBeVisible();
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
      .toBeGreaterThanOrEqual(3);
    expect(problems).toEqual([]);
  });

  // 47-E2a
  test('47-E2a closes a ticket with a first response timer, then Undo, and the timer stays stopped', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = await makeTicket(`Redesign sla stop ${stamp}`, 'urgent');
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(
      ticketPanel(page)
        .getByText(/^Due in /)
        .first(),
    ).toBeVisible();
    await chooseBadge(page, 'Status', 'Closed');
    await expect(
      page.getByText(
        'The status is Closed. Undo changes only the status. The SLA timers stay stopped.',
      ),
    ).toBeVisible();
    await page.getByRole('button', { name: 'Undo' }).click();
    await expect(statusBadge(page, 'Open')).toBeVisible();
    await page.reload();
    await expect(statusBadge(page, 'Open')).toBeVisible();
    await expect(ticketPanel(page).getByText('Stopped').first()).toBeVisible();
    expect(problems).toEqual([]);
  });

  // 47-E3
  test('47-E3 changes the team and the assignee in the side panel, and the values stay after a reload', async ({
    page,
    browser,
  }) => {
    const problems = watch(page);
    const name = `Redesign Team ${stamp}`;
    // The admin makes the team with the agent as a member.
    const context = await browser.newContext();
    try {
      const admin = await context.newPage();
      await login(admin, USERS.admin!, '/teams');
      await expect(admin.getByRole('heading', { name: 'Teams', exact: true })).toBeVisible();
      const team = await userApiCall(admin, 'POST', '/v1/teams', { name });
      expect(team.status).toBe(201);
      const member = await userApiCall(
        admin,
        'PUT',
        `/v1/teams/${team.body.id as string}/members/${EXTRA.userIds.agent}`,
        { principalType: 'user' },
      );
      expect(member.status).toBe(200);
    } finally {
      await context.close();
    }
    const ticket = await makeTicket(`Redesign assign ${stamp}`);
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    const panel = ticketPanel(page);
    await panel.getByRole('combobox', { name: /^Team:/ }).click();
    await page.getByRole('option', { name, exact: true }).click();
    await expect(page.getByText('Team changed')).toBeVisible();
    await panel.getByRole('combobox', { name: /^Assignee:/ }).click();
    await page.getByRole('option', { name: 'Alice Agent (you)' }).click();
    await expect(page.getByText('Assignee changed')).toBeVisible();
    await page.reload();
    await expect(panel.getByRole('combobox', { name: /^Team:/ })).toContainText(name);
    await expect(panel.getByRole('combobox', { name: /^Assignee:/ })).toContainText(
      'Alice Agent (you)',
    );
    expect(problems).toEqual([]);
  });

  // 47-E4
  test('47-E4 sends a reply with "Send and set status", and the customer gets the email', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = await makeTicket(`Redesign reply ${stamp}`);
    const token = `redesign-${Date.now()}`;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    await page.getByRole('textbox', { name: 'Reply' }).fill(`Hello ${token}`);
    await page.getByRole('button', { name: 'Send and set status' }).click();
    await page.getByRole('menuitem', { name: 'Send and set Resolved' }).click();
    await expect(page.getByText('Reply sent and status changed')).toBeVisible();
    await expect(statusBadge(page, 'Resolved')).toBeVisible();
    await expect(page.getByRole('listitem').filter({ hasText: token })).toBeVisible();
    await expect
      .poll(async () => (await mailsWithSubject(replySubject(ticket))).length, {
        timeout: 60_000,
        intervals: [1_500, 2_000, 3_000],
      })
      .toBe(1);
    expect(problems).toEqual([]);
  });

  // 47-E6
  test('47-E6 shows cards at 375px and the table at 1280px, and the side panel after the conversation', async ({
    page,
  }) => {
    const ticket = await makeTicket(`Redesign width ${stamp}`);
    const noScroll = async (label: string) =>
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
        label,
      ).toBe(true);
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, USERS.agent!, '/tickets');
    const cards = page.getByRole('list', { name: 'Tickets' });
    await expect(cards).toBeVisible();
    await expect(page.locator('table')).toBeHidden();
    await expect(
      cards.getByRole('link', { name: new RegExp(`Redesign width ${stamp}`) }),
    ).toBeVisible();
    await noScroll('list 375');
    await page.goto(`${ORIGIN}/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    // I5: the triage card is above the tab list. The composer is in the "Conversation" tab, after the
    // last message, and it is not sticky. The side panel is in the "Details" tab (D7, D17).
    // The ticket has no team, so the assignee control is not a combobox. The team control is.
    const triage = await page.getByRole('combobox', { name: /^Team:/ }).boundingBox();
    const tabs = await page.getByRole('tab', { name: 'Conversation' }).boundingBox();
    expect(triage!.y).toBeLessThan(tabs!.y);
    const composer = page.getByRole('form', { name: 'Reply to the customer' });
    await expect(composer).toBeVisible();
    expect(await composer.evaluate((el) => getComputedStyle(el.parentElement!).position)).not.toBe(
      'sticky',
    );
    await page.getByRole('tab', { name: 'Details' }).click();
    await expect(ticketPanel(page)).toBeVisible();
    await noScroll('detail 375');
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(`${ORIGIN}/tickets`);
    await expect(page.getByRole('table', { name: 'Tickets' })).toBeVisible();
    await expect(page.getByRole('list', { name: 'Tickets' })).toBeHidden();
  });

  // 47-E8
  test('47-E8 works with the keyboard: the badge, a reply, and "Send"', async ({ page }) => {
    const problems = watch(page);
    const ticket = await makeTicket(`Redesign keyboard ${stamp}`);
    const token = `key-${Date.now()}`;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(ticketHeading(page)).toBeVisible();
    const badge = statusBadge(page, 'Open');
    await badge.focus();
    const outline = await badge.evaluate((el) => getComputedStyle(el).outlineStyle);
    expect(outline).not.toBe('none');
    await page.keyboard.press('Enter');
    const selected = page.locator('[role="option"][data-combobox-selected]');
    for (let i = 0; i < 6; i += 1) {
      await page.keyboard.press('ArrowDown');
      if ((await selected.count()) > 0 && (await selected.first().innerText()) === 'Pending') break;
    }
    await expect(selected.first()).toHaveText('Pending');
    await page.keyboard.press('Enter');
    await expect(statusBadge(page, 'Pending')).toBeVisible();
    await page.getByRole('textbox', { name: 'Reply' }).focus();
    await page.keyboard.type(`Keyboard ${token}`);
    await page.keyboard.press('Tab');
    await expect(page.getByRole('button', { name: 'Send', exact: true })).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.getByText('Reply sent')).toBeVisible();
    await expect(page.getByRole('listitem').filter({ hasText: token })).toBeVisible();
    expect(problems).toEqual([]);
  });

  // 47-E9
  test('47-E9 has no axe violation on the list and the detail at 375px and 1280px in both schemes', async ({
    page,
  }) => {
    const ticket = await makeTicket(`Redesign axe ${stamp}`);
    await login(page, USERS.agent!, '/tickets');
    for (const width of [375, 1280]) {
      await page.setViewportSize({ width, height: width === 375 ? 812 : 800 });
      for (const scheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme: scheme });
        for (const [path, ready] of [
          [
            '/tickets',
            page.getByRole('link', { name: new RegExp(`Redesign axe ${stamp}`) }).first(),
          ],
          [`/tickets/${ticket.id}`, ticketHeading(page)],
        ] as const) {
          await page.goto(`${ORIGIN}${path}`);
          await expect(ready).toBeVisible();
          await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', scheme);
          const results = await new AxeBuilder({ page }).analyze();
          expect(results.violations, `${width} ${scheme} ${path}`).toEqual([]);
        }
      }
    }
  });

  // 47-E10
  test('47-E10 keeps the focus on "Next page" while a page loads, and moves it to "First page" on the last page', async ({
    page,
  }) => {
    await login(page, USERS.agent!, '/tickets');
    const next = page.getByRole('button', { name: 'Next page' });
    const first = page.getByRole('button', { name: 'First page' });
    await expect(next).toBeVisible();
    for (let i = 0; i < 20; i += 1) {
      // On the last page "Next page" goes away, so the focus call fails and the loop ends.
      const focused = await next.focus({ timeout: 3_000 }).then(
        () => true,
        () => false,
      );
      if (!focused) break;
      await page.keyboard.press('Enter');
      // While the page loads, the focus stays on "Next page".
      if (i === 0) await expect(next).toBeFocused();
      await expect(page.getByText(new RegExp(`^${(i + 1) * 25 + 1} to \\d+$`))).toBeVisible();
    }
    await expect(next).toHaveCount(0);
    await expect(first).toBeFocused();
    const outline = await first.evaluate((el) => getComputedStyle(el).outlineStyle);
    expect(outline).not.toBe('none');
  });
});

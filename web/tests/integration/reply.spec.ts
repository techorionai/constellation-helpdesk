// Browser tests of the ticket conversation and the reply form (issue 18, plan 010). The runner
// (run.mjs) starts the containers, the email service, and Mailpit, and makes the users and data.
import { randomUUID } from 'node:crypto';
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Locator, type Page } from '@playwright/test';
import {
  EXTRA,
  ORIGIN,
  USERS,
  apiCall,
  deleteSenderRule,
  ensureSenderRule,
  hasSenderRule,
  login,
  mailsWithSubject,
  replySubject,
  userApiCall,
  watch,
} from './helpers';

test.setTimeout(180_000);

/** Send a reply from the form and wait for the 202. */
async function sendReply(page: Page, text: string) {
  await page.getByRole('textbox', { name: 'Reply' }).fill(text);
  const [response] = await Promise.all([
    page.waitForResponse((r) => r.url().includes('/replies') && r.request().method() === 'POST'),
    page.getByRole('button', { name: 'Send reply' }).click(),
  ]);
  return response;
}

/**
 * Click Refresh until the reply item has the text. D8: a maximum of 60 seconds. A check comes
 * before each click, because a click shows the loading state until the list is back.
 */
async function untilBadge(page: Page, item: Locator, text: string) {
  await expect
    .poll(
      async () => {
        if ((await item.getByText(text, { exact: true }).count()) > 0) return true;
        await page.getByRole('button', { name: 'Refresh' }).click();
        return false;
      },
      { timeout: 60_000, intervals: [1_500, 2_000, 3_000] },
    )
    .toBe(true);
}

test.describe('ticket conversation and reply form', () => {
  // R-I1, R-I5, #31 I3, 32-I7
  test('R-I1 sends a reply as agent and the customer gets the email', async ({ page }) => {
    const problems = watch(page);
    const ticket = EXTRA.replyTickets.reply!;
    const token = `token-${Date.now()}`;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(page.getByRole('heading', { name: `Ticket ${ticket.number}` })).toBeVisible();
    // #31 I3: the page loads the conversation again with no page load.
    const navigations: string[] = [];
    page.on('framenavigated', (frame) => {
      if (frame === page.mainFrame()) navigations.push(frame.url());
    });
    const response = await sendReply(page, `Hello from the agent ${token}`);
    expect(response.status()).toBe(202);
    await expect(page.getByText('Reply sent')).toBeVisible();
    const item = page.getByRole('listitem').filter({ hasText: token });
    await expect(item).toBeVisible();
    // 32-I7: the author shows as a user badge with the name of the agent user.
    await expect(item.getByText('Alice Agent', { exact: true })).toBeVisible();
    await expect(item.locator('.tabler-icon-user')).toBeVisible();
    expect(navigations).toEqual([]);
    await untilBadge(page, item, 'sent');
    const mails = await mailsWithSubject(replySubject(ticket));
    expect(mails).toHaveLength(1);
    expect(mails[0]!.to).toEqual([EXTRA.customer.email]);
    expect(mails[0]!.text).toContain(token);
    expect(problems).toEqual([]);
  });

  // 32-I4 (replaces R-I2): the viewer sees no reply form, and the API refuses the reply.
  test('32-I4 shows no reply form to a viewer, the API gives 403, and no email goes', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = EXTRA.replyTickets.viewer!;
    await login(page, USERS.viewer!, `/tickets/${ticket.id}`);
    await expect(page.getByRole('heading', { name: `Ticket ${ticket.number}` })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Conversation' })).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'Reply' })).toHaveCount(0);
    const result = await userApiCall(
      page,
      'POST',
      `/v1/tickets/${ticket.id}/replies`,
      { text: 'A viewer cannot send this' },
      { 'idempotency-key': randomUUID() },
    );
    expect(result.status).toBe(403);
    expect(await mailsWithSubject(replySubject(ticket))).toHaveLength(0);
    expect(problems).toEqual([]);
  });

  // R-I3, R-I5, 32 D8
  test('R-I3 shows the reply form of a closed ticket with "Send reply" disabled', async ({
    page,
  }) => {
    const problems = watch(page);
    const ticket = EXTRA.replyTickets.closed!;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(page.getByRole('heading', { name: `Ticket ${ticket.number}` })).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'Reply' })).toBeDisabled();
    const send = page.getByRole('button', { name: 'Send reply' });
    await expect(send).toHaveAttribute('aria-disabled', 'true');
    await send.hover();
    await expect(page.getByText('You cannot reply to a closed ticket.')).toBeVisible();
    expect(problems).toEqual([]);
  });

  // R-I4, R-I5
  test('R-I4 shows the failure text without a sender rule', async ({ page }) => {
    const problems = watch(page);
    const ticket = EXTRA.replyTickets.fail!;
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(page.getByRole('heading', { name: `Ticket ${ticket.number}` })).toBeVisible();
    await deleteSenderRule();
    try {
      const token = `fail-${Date.now()}`;
      const response = await sendReply(page, `This reply cannot go out ${token}`);
      expect(response.status()).toBe(202);
      const item = page.getByRole('listitem').filter({ hasText: token });
      await untilBadge(page, item, 'failed');
      await expect(
        item.getByText('The email service does not permit the sender address.'),
      ).toBeVisible();
      expect(await mailsWithSubject(replySubject(ticket))).toHaveLength(0);
    } finally {
      await ensureSenderRule();
    }
    expect(await hasSenderRule()).toBe(true);
    expect(problems).toEqual([]);
  });

  // R-I6
  test('R-I6 has no axe violation on the ticket page with a conversation', async ({ page }) => {
    const ticket = EXTRA.replyTickets.axe!;
    const reply = await apiCall('POST', `/v1/tickets/${ticket.id}/replies`, {
      text: 'A reply for the axe check',
    });
    expect(reply.status).toBe(202);
    await login(page, USERS.agent!, `/tickets/${ticket.id}`);
    await expect(page.getByText('A reply for the axe check')).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'Reply' })).toBeVisible();
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations).toEqual([]);
    expect(page.url()).toBe(`${ORIGIN}/tickets/${ticket.id}`);
  });
});

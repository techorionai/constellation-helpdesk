// Browser tests of the public web form page and of the web channel in the agent UI (issue 26,
// plan 015). The runner (run.mjs) starts one helpdesk with the web form on and one with it off.
import { expect, test } from '@playwright/test';
import { DISABLED_ORIGIN, ISSUER, ORIGIN, USERS, apiCall, login, watch } from './helpers';

test.describe.configure({ mode: 'serial' });
test.setTimeout(180_000);

const stamp = Date.now();
const subject = `Web form request ${stamp}`;
let ticketId = '';

test.describe('web form', () => {
  // E1, #31 I4
  test('E1 a visitor sends a request with no login', async ({ page }) => {
    const problems = watch(page);
    const requests: { url: string; headers: Record<string, string> }[] = [];
    page.on('request', (request) => {
      requests.push({ url: request.url(), headers: request.headers() });
    });
    await page.goto(`${ORIGIN}/support`);
    await expect(page.getByRole('heading', { name: 'Contact support', level: 1 })).toBeVisible();
    // 48-E7: the organization name shows above the title, and the next step shows below it.
    await expect(page.getByText('Acme Support', { exact: true })).toBeVisible();
    await expect(page.getByText('We reply by email to the address that you give.')).toBeVisible();
    // #31 I4: the hidden field has no inline style. A class puts it outside the visible area.
    const hidden = page.locator('[aria-hidden="true"]').filter({
      has: page.locator('input[name="website"]'),
    });
    await expect(hidden).toHaveCount(1);
    expect(await hidden.getAttribute('style')).toBeNull();
    await expect(page.locator('input[name="website"]')).not.toBeInViewport();
    await page.getByLabel('Name').fill('Vera Visitor');
    await page.getByLabel('Email').fill(`visitor-${stamp}@example.com`);
    await page.getByLabel('Subject').fill(subject);
    await page
      .getByRole('textbox', { name: 'Request' })
      .fill('The printer on the second floor does not work.');
    const [response] = await Promise.all([
      page.waitForResponse(
        (r) =>
          r.url().endsWith('/v1/public/web-form/submissions') && r.request().method() === 'POST',
      ),
      page.getByRole('button', { name: 'Send request' }).click(),
    ]);
    expect(response.status()).toBe(202);
    // 48-E7: the confirmation state replaces the form.
    await expect(page.getByRole('heading', { name: 'Request sent' })).toBeFocused();
    await expect(
      page.getByText(
        `We received your request. We reply by email to visitor-${stamp}@example.com.`,
      ),
    ).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'Request' })).toHaveCount(0);
    await page.getByRole('button', { name: 'Send another request' }).click();
    await expect(page.getByLabel('Name')).toBeFocused();
    await expect(page.getByRole('textbox', { name: 'Request' })).toHaveValue('');

    for (const request of requests) {
      expect(request.headers['authorization']).toBeUndefined();
      expect(request.url.startsWith(ISSUER)).toBe(false);
      expect(request.url).not.toContain('/config.json');
      expect(request.url.startsWith(ORIGIN)).toBe(true);
    }
    expect(requests.some((r) => r.url.endsWith('/v1/public/web-form/challenges'))).toBe(true);
    expect(problems).toEqual([]);

    const list = await apiCall('GET', '/v1/tickets?pageSize=50');
    const ticket = (list.body.items as { id: string; subject: string; channel: string }[]).find(
      (t) => t.subject === subject,
    );
    expect(ticket?.channel).toBe('web');
    ticketId = ticket?.id ?? '';
    expect(ticketId).not.toBe('');
  });

  // E2
  test('E2 an agent sees the web channel and the warning', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, `/tickets/${ticketId}`);
    await expect(page.getByRole('complementary', { name: 'Ticket details' })).toContainText(
      'from the web form',
    );
    const message = page
      .getByRole('listitem')
      .filter({ hasText: 'The printer on the second floor' });
    await expect(message.getByText('Customer', { exact: true })).toBeVisible();
    await expect(message.getByText('Vera Visitor')).toBeVisible();
    // 47-U33: one warning text, and no badge.
    await expect(message.getByText('Sender not verified', { exact: true })).toHaveCount(0);
    await expect(message.getByText('The sender address is not verified.')).toBeVisible();
    await expect(
      page.getByText('The email checks found no proof of the sender address.'),
    ).toHaveCount(0);
    expect(problems).toEqual([]);
  });

  // E3
  test('E3 the page of a helpdesk with the web form off shows that it is not available', async ({
    page,
  }) => {
    const problems = watch(page, { allowResourceErrors: true });
    await page.goto(`${DISABLED_ORIGIN}/support`);
    await expect(page.getByText('The request form is not available.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Send request' })).toHaveCount(0);
    await expect(page.getByRole('textbox')).toHaveCount(0);
    expect(problems).toEqual([]);
  });
});

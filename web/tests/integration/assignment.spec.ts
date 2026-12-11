// Browser tests of the assignee, the filters "Assignee" and "Team", the assignment section, and
// the teams page (issue 42). The runner (run.mjs) starts the containers and makes the users. The
// tests run in serial mode. The first step makes a team with the agent user and 2 tickets.
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Browser, type Page } from '@playwright/test';
import {
  EXTRA,
  ORIGIN,
  USERS,
  apiCall,
  login,
  readAuditStream,
  ticketPanel,
  userApiCall,
  watch,
} from './helpers';

test.describe.configure({ mode: 'serial' });
test.setTimeout(180_000);

const stamp = Date.now();
const teamName = `E2E Support ${stamp}`;
let teamId = '';
let assignedTicket = { id: '', subject: `Assigned ticket ${stamp}` };
let freeTicket = { id: '', subject: `Free ticket ${stamp}` };

async function makeTicket(subject: string) {
  const result = await apiCall('POST', '/v1/tickets', { subject, customerId: EXTRA.customer.id });
  expect(result.status).toBe(201);
  return result.body as { id: string };
}

async function choose(page: Page, label: string, option: string) {
  await page.getByRole('combobox', { name: label, exact: true }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}

/** The admin makes the team, with the agent as a member, and assigns the first ticket. */
async function seed(browser: Browser) {
  const context = await browser.newContext();
  const page = await context.newPage();
  try {
    await login(page, USERS.admin!, '/teams');
    await expect(page.getByRole('heading', { name: 'Teams', exact: true })).toBeVisible();
    const team = await userApiCall(page, 'POST', '/v1/teams', { name: teamName });
    expect(team.status).toBe(201);
    teamId = team.body.id as string;
    const member = await userApiCall(
      page,
      'PUT',
      `/v1/teams/${teamId}/members/${EXTRA.userIds.agent}`,
      {
        principalType: 'user',
      },
    );
    expect(member.status).toBe(200);
    assignedTicket = { ...assignedTicket, id: (await makeTicket(assignedTicket.subject)).id };
    freeTicket = { ...freeTicket, id: (await makeTicket(freeTicket.subject)).id };
    const assigned = await userApiCall(page, 'PUT', `/v1/tickets/${assignedTicket.id}/assignment`, {
      teamId,
      assigneeId: EXTRA.userIds.agent,
    });
    expect(assigned.status).toBe(200);
  } finally {
    await context.close();
  }
}

test.describe('assignment and teams', () => {
  test.beforeAll(async ({ browser }) => {
    await seed(browser);
  });

  // E1
  test('E1 filters "Assigned to me" and the back button restores the last filter', async ({
    page,
  }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, '/tickets');
    await expect(page.getByRole('table', { name: 'Tickets' })).toBeVisible();
    await choose(page, 'Assignee', 'Assigned to me');
    await expect(page).toHaveURL(/assigneeId=me/);
    const table = page.getByRole('table', { name: 'Tickets' });
    await expect(
      table.getByRole('link', { name: new RegExp(assignedTicket.subject) }),
    ).toBeVisible();
    await expect(table.getByRole('link', { name: new RegExp(freeTicket.subject) })).toHaveCount(0);
    await expect(table.getByText('Alice Agent').first()).toBeVisible();
    await choose(page, 'Assignee', 'Unassigned');
    await expect(page).toHaveURL(/assigneeId=none/);
    await expect(table.getByRole('link', { name: new RegExp(freeTicket.subject) })).toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL(/assigneeId=me/);
    await choose(page, 'Team', teamName);
    await expect(page).toHaveURL(new RegExp(`teamId=${teamId}`));
    await expect(
      table.getByRole('link', { name: new RegExp(assignedTicket.subject) }),
    ).toBeVisible();
    expect(problems).toEqual([]);
  });

  // E2
  test('E2 the agent selects the team and "Assign to me"', async ({ page }) => {
    const problems = watch(page);
    await login(page, USERS.agent!, `/tickets/${freeTicket.id}`);
    const panel = ticketPanel(page);
    await expect(panel.getByRole('combobox', { name: /^Team:/ })).toBeVisible();
    await panel.getByRole('combobox', { name: /^Team:/ }).click();
    await page.getByRole('option', { name: teamName, exact: true }).click();
    await expect(page.getByText('Team changed')).toBeVisible();
    await page.getByRole('button', { name: 'Assign to me' }).click();
    await expect(page.getByText('The ticket is assigned to you.')).toBeVisible();
    await expect(panel.getByRole('combobox', { name: /^Assignee:/ })).toContainText(
      'Alice Agent (you)',
    );
    await expect
      .poll(
        () =>
          readAuditStream().filter(
            (e) =>
              e.data.action === 'helpdesk:ticket:assign' &&
              e.data.result === 'success' &&
              e.data.target?.id === freeTicket.id &&
              e.actor === EXTRA.userIds.agent,
          ).length,
        { timeout: 30_000 },
      )
      .toBeGreaterThan(0);
    expect(problems).toEqual([]);
  });

  // E3
  test('E3 the viewer sees the assignee as text with no controls', async ({ page }) => {
    await login(page, USERS.viewer!, `/tickets/${freeTicket.id}`);
    const section = ticketPanel(page);
    await expect(section).toBeVisible();
    await expect(section.getByText(teamName)).toBeVisible();
    await expect(section.getByText(/^User [0-9a-f]{8}$/)).toBeVisible();
    await expect(section.getByRole('combobox')).toHaveCount(0);
  });

  // E4
  test('E4 the admin makes, renames, fills, and deletes a team', async ({ page }) => {
    const problems = watch(page);
    const name = `E2E Team ${stamp}`;
    const renamed = `${name} B`;
    await login(page, USERS.admin!, '/teams');
    await page.getByRole('button', { name: 'New team' }).first().click();
    await page.getByRole('dialog', { name: 'New team' }).getByLabel('Name').fill(name);
    await page.getByRole('button', { name: 'Create team' }).click();
    await expect(page.getByText('The team is created.')).toBeVisible();
    await page.getByRole('button', { name: `Actions for ${name}` }).click();
    await page.getByRole('menuitem', { name: 'Rename' }).click();
    await page
      .getByRole('dialog', { name: 'Rename team' })
      .getByRole('textbox', { name: 'Name' })
      .fill(renamed);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('The changes to the team are saved.')).toBeVisible();
    const count = () => page.getByRole('row').filter({ hasText: renamed }).getByRole('cell').nth(1);
    await expect(count()).toHaveText('0');

    // Add the agent by ID.
    await page.getByRole('button', { name: renamed, exact: true }).click();
    await page.getByRole('button', { name: 'Add member', exact: true }).click();
    await page
      .getByRole('dialog', { name: 'Add member' })
      .getByLabel('ID')
      .fill(EXTRA.userIds.agent!);
    await page
      .getByRole('dialog', { name: 'Add member' })
      .getByRole('button', { name: 'Add member' })
      .click();
    await expect(page.getByText('The member is added to the team.')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(count()).toHaveText('1');

    // Add the admin with "Add me".
    await page.getByRole('button', { name: renamed, exact: true }).click();
    await page.getByRole('button', { name: 'Add me', exact: true }).click();
    await expect(
      page.getByRole('table', { name: `Members of ${renamed}` }).getByRole('row'),
    ).toHaveCount(3);
    await page.keyboard.press('Escape');
    await expect(count()).toHaveText('2');

    // Remove the agent.
    await page.getByRole('button', { name: renamed, exact: true }).click();
    await page
      .getByRole('button', { name: /^Remove User/ })
      .first()
      .click();
    await expect(page.getByText('Member removed')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(count()).toHaveText('1');

    // Delete the team.
    await page.getByRole('button', { name: `Actions for ${renamed}` }).click();
    await page.getByRole('menuitem', { name: 'Delete team' }).click();
    await page
      .getByRole('dialog', { name: 'Delete team' })
      .getByRole('button', { name: 'Delete team' })
      .click();
    await expect(page.getByText('The team is deleted.')).toBeVisible();
    await expect(page.getByRole('button', { name: renamed, exact: true })).toHaveCount(0);
    expect(problems).toEqual([]);
  });

  // E5
  test('E5 the admin cannot delete a team that an open ticket uses', async ({ page }) => {
    const problems = watch(page, { allowResourceErrors: true });
    const name = `E2E Busy ${stamp}`;
    await login(page, USERS.admin!, '/teams');
    await expect(page.getByRole('heading', { name: 'Teams', exact: true })).toBeVisible();
    const team = await userApiCall(page, 'POST', '/v1/teams', { name });
    const ticket = await makeTicket(`Busy ticket ${stamp}`);
    const assigned = await userApiCall(page, 'PUT', `/v1/tickets/${ticket.id}/assignment`, {
      teamId: team.body.id,
    });
    expect(assigned.status).toBe(200);
    await page.reload();
    await page.getByRole('button', { name: `Actions for ${name}` }).click();
    await page.getByRole('menuitem', { name: 'Delete team' }).click();
    const dialog = page.getByRole('dialog', { name: 'Delete team' });
    await dialog.getByRole('button', { name: 'Delete team' }).click();
    await expect(
      dialog.getByText('Open tickets use this team. Assign them to another team first.'),
    ).toBeVisible();
    expect(problems).toEqual([]);
  });

  // E6
  test('E6 has no axe violation on /teams with the drawer and on the assignment section', async ({
    page,
  }) => {
    await login(page, USERS.admin!, '/teams');
    for (const scheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`${ORIGIN}/teams`);
      await page.getByRole('button', { name: teamName, exact: true }).click();
      await expect(page.getByRole('table', { name: `Members of ${teamName}` })).toBeVisible();
      await expect(page.locator('html')).toHaveAttribute('data-mantine-color-scheme', scheme);
      expect((await new AxeBuilder({ page }).analyze()).violations, `${scheme} teams`).toEqual([]);
      await page.goto(`${ORIGIN}/tickets/${assignedTicket.id}`);
      await expect(ticketPanel(page).getByRole('combobox', { name: /^Team:/ })).toContainText(
        teamName,
      );
      expect((await new AxeBuilder({ page }).analyze()).violations, `${scheme} ticket`).toEqual([]);
    }
  });

  // E7
  test('E7 has no horizontal scroll at 375 px and the controls work', async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, USERS.agent!, '/tickets');
    const noScroll = async (label: string) =>
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
        label,
      ).toBe(true);
    await page.getByRole('button', { name: 'Filters' }).click();
    await choose(page, 'Assignee', 'Assigned to me');
    await expect(page).toHaveURL(/assigneeId=me/);
    await page.getByRole('button', { name: 'Close' }).click();
    await noScroll('tickets');
    await page.goto(`${ORIGIN}/teams`);
    await expect(page.getByRole('table', { name: 'Teams' })).toBeVisible();
    await noScroll('teams');
    await page.goto(`${ORIGIN}/tickets/${assignedTicket.id}`);
    await page.getByRole('tab', { name: 'Details' }).click();
    await expect(ticketPanel(page)).toBeVisible();
    await noScroll('ticket');
  });
});

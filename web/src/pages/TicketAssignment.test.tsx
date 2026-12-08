import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { QueryClient } from '@tanstack/react-query';
import {
  ADMIN_SCOPES,
  OTHER_ID,
  OTHER_TEAM_ID,
  TEAM_ID,
  TICKET_ID,
  USER_ID,
  UUID_USER,
  VIEWER_SCOPES,
  assignmentOf,
  axeCheck,
  customerOf,
  fakeApi,
  jsonResponse,
  memberOf,
  problemResponse,
  renderRoute,
  teamOf,
  testQueryClient,
  ticketOf,
  type Recorded,
} from '../test/render';
import { ticketKeys } from '../api/tickets';
import { TicketPage } from './TicketPage';

const TEAMS = [teamOf(), teamOf({ id: OTHER_TEAM_ID, name: 'Billing' })];
const MEMBERS: Record<string, ReturnType<typeof memberOf>[]> = {
  [TEAM_ID]: [memberOf(USER_ID), memberOf(OTHER_ID, 'agent')],
  [OTHER_TEAM_ID]: [memberOf(OTHER_ID, 'agent')],
};

interface Options {
  ticket?: Record<string, unknown>;
  scopes?: readonly string[];
  user?: typeof UUID_USER;
  teams?: unknown[];
  put?: (r: Recorded) => Response | undefined;
  teamGet?: (id: string) => Response | undefined;
  membersGet?: (id: string) => Response | undefined;
  /** The assignment request waits for this promise. */
  delay?: Promise<void>;
  queryClient?: QueryClient;
}

function setup({
  ticket = ticketOf(1),
  scopes = ADMIN_SCOPES,
  user = UUID_USER,
  teams = TEAMS,
  put,
  teamGet,
  membersGet,
  delay,
  queryClient,
}: Options = {}) {
  let current: Record<string, unknown> = ticket;
  const { api, requests } = fakeApi(async (r) => {
    const path = r.url.pathname;
    if (path === `/v1/tickets/${TICKET_ID}/assignment`) {
      if (delay) await delay;
      const custom = put?.(r);
      if (custom) return custom;
      const body = r.body as { teamId?: string; assigneeId?: string };
      const { assignment: _old, ...rest } = current;
      void _old;
      const assigneeId = body.assigneeId === 'me' ? USER_ID : body.assigneeId;
      current = {
        ...rest,
        ...(body.teamId || assigneeId
          ? {
              assignment: {
                ...(body.teamId ? { teamId: body.teamId } : {}),
                ...(assigneeId ? { assigneeId, assigneeType: 'user' } : {}),
                assignedAt: '2026-11-04T10:00:00Z',
              },
            }
          : {}),
      };
      return jsonResponse(current);
    }
    if (path === '/v1/teams') return jsonResponse({ items: teams });
    const members = /^\/v1\/teams\/([^/]+)\/members$/.exec(path);
    if (members) {
      return membersGet?.(members[1]!) ?? jsonResponse({ items: MEMBERS[members[1]!] ?? [] });
    }
    const team = /^\/v1\/teams\/([^/]+)$/.exec(path);
    if (team) {
      return (
        teamGet?.(team[1]!) ??
        jsonResponse(TEAMS.find((t) => t.id === team[1]) ?? teamOf({ id: team[1] }))
      );
    }
    if (path.endsWith('/messages')) return jsonResponse({ items: [] });
    if (path.startsWith('/v1/customers/')) return jsonResponse(customerOf());
    return jsonResponse(current);
  });
  renderRoute(
    <TicketPage />,
    '/tickets/:ticketId',
    `/tickets/${TICKET_ID}`,
    api,
    queryClient,
    scopes,
    user,
  );
  return requests;
}

const puts = (requests: Recorded[]) => requests.filter((r) => r.method === 'PUT');
const panel = async () => {
  await waitFor(() =>
    expect(screen.queryByRole('status', { name: 'Loading the ticket' })).toBeNull(),
  );
  await screen.findByRole('complementary', { name: 'Ticket details' });
  return screen.getByRole('complementary', { name: 'Ticket details' });
};

async function choose(name: string, option: string) {
  await userEvent.click(await screen.findByRole('combobox', { name }));
  await userEvent.click(await screen.findByRole('option', { name: option, hidden: true }));
}

const unassigned = () => assignmentOf({ assigneeId: undefined, assigneeType: undefined });

describe('TicketPage assignment fields', () => {
  // 47-U6
  it('47-U6 changes the assignee in the side panel, sends one PUT with the full assignment, and Undo sends the old one', async () => {
    const queryClient = testQueryClient();
    const spy = vi.spyOn(queryClient, 'invalidateQueries');
    const requests = setup({ queryClient, ticket: ticketOf(1, { assignment: unassigned() }) });
    await panel();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await choose('Assignee', 'Agent 0190f0e0');
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: TEAM_ID, assigneeId: OTHER_ID });
    expect(await screen.findByText('Assignee changed')).toBeInTheDocument();
    // U1 of plan 047: the response goes into the cache, and the lists load again.
    const cached = queryClient.getQueryData<{ assignment?: { assigneeId?: string } }>(
      ticketKeys.detail(TICKET_ID),
    );
    expect(cached?.assignment?.assigneeId).toBe(OTHER_ID);
    expect(spy.mock.calls.map((c) => JSON.stringify(c[0]?.queryKey))).toContain(
      JSON.stringify(ticketKeys.lists()),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(2));
    expect(puts(requests)[1]?.body).toEqual({ teamId: TEAM_ID });
  });

  // 47-U6
  it('47-U6 changes the team, sends only the team, and shows that the ticket has no assignee', async () => {
    const requests = setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await panel();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Support'),
    );
    await choose('Team', 'Billing');
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: OTHER_TEAM_ID });
    expect(await screen.findByText('Team changed')).toBeInTheDocument();
    expect(screen.getByText('The ticket has no assignee now.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(2));
    expect(puts(requests)[1]?.body).toEqual({ teamId: TEAM_ID, assigneeId: USER_ID });
  });

  // 47-U34
  it('47-U34 sends {} for the clear button of the team and {teamId} for the clear button of the assignee', async () => {
    const requests = setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await panel();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Assignee' })).toHaveValue('Ada Agent (you)'),
    );
    await userEvent.click(document.querySelector('button[aria-label="Clear assignee"]')!);
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: TEAM_ID });
    await userEvent.click(document.querySelector('button[aria-label="Clear team"]')!);
    await waitFor(() => expect(puts(requests)).toHaveLength(2));
    expect(puts(requests)[1]?.body).toEqual({});
  });

  // 47-U34
  it('47-U34 has the options "<name> (you)" and "Agent 0190f0e0", and shows no assignee select with no team', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await panel();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await userEvent.click(screen.getByRole('combobox', { name: 'Assignee' }));
    expect(
      await screen.findByRole('option', { name: 'Ada Agent (you)', hidden: true }),
    ).toBeVisible();
    expect(screen.getByRole('option', { name: 'Agent 0190f0e0', hidden: true })).toBeVisible();
  });

  // 47-U34
  it('47-U34 shows "Unassigned" and "Select a team first." with no team, and no assignee select', async () => {
    setup();
    await panel();
    expect(await screen.findByText('Select a team first.')).toBeInTheDocument();
    expect(screen.getByText('Unassigned')).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Assignee' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull();
  });

  // 47-U24
  it('47-U24 shows "Assign to me" only when all conditions are true, and "Undo" sends the old assignment', async () => {
    const requests = setup({ ticket: ticketOf(1, { assignment: unassigned() }) });
    await panel();
    await userEvent.click(await screen.findByRole('button', { name: 'Assign to me' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: TEAM_ID, assigneeId: 'me' });
    expect(await screen.findByText('Assignee changed')).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull());
    expect(await within(await panel()).findByDisplayValue('Ada Agent (you)')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(2));
    expect(puts(requests)[1]?.body).toEqual({ teamId: TEAM_ID });
  });

  // 47-U24
  it('47-U24 shows a loader on "Assign to me" and not a disabled button while the request runs', async () => {
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    setup({
      ticket: ticketOf(1, { assignment: unassigned() }),
      put: () => undefined,
      delay: gate,
    });
    await panel();
    await userEvent.click(await screen.findByRole('button', { name: 'Assign to me' }));
    const button = await screen.findByRole('button', { name: 'Assign to me' });
    await waitFor(() => expect(button).toHaveAttribute('data-loading', 'true'));
    release();
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull());
  });

  // 47-U24
  it('47-U24 shows no "Assign to me" for a user who is not a member, for the assignee, for a closed ticket, and without write', async () => {
    const notMember = setup({
      ticket: ticketOf(1, {
        assignment: { teamId: OTHER_TEAM_ID, assignedAt: '2026-11-03T10:00:00Z' },
      }),
    });
    await panel();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Billing'),
    );
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull();
    expect(notMember.some((r) => r.url.pathname.endsWith(`/${OTHER_TEAM_ID}/members`))).toBe(true);
  });

  it('47-U24 shows no "Assign to me" for the current assignee', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await panel();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull();
  });

  // 47-U22
  it('47-U22 shows the read views, the dimmed text, and no "Assign to me" for a closed ticket', async () => {
    setup({ ticket: ticketOf(1, { status: 'closed', assignment: unassigned() }) });
    const region = await panel();
    await waitFor(() => expect(region).toHaveTextContent('Support'));
    expect(
      within(region).getByText(
        'A closed ticket cannot be assigned. Change the status to assign it.',
      ),
    ).toBeInTheDocument();
    expect(within(region).queryByRole('combobox')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull();
  });

  // U9
  it('U9 shows the error of 422 assignee_not_member below the field Assignee', async () => {
    setup({
      ticket: ticketOf(1, { assignment: unassigned() }),
      put: () => problemResponse(422, 'assignee_not_member'),
    });
    await panel();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await choose('Assignee', 'Agent 0190f0e0');
    expect(
      await screen.findByText('This principal is not a member of the team.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Assignee' })).toHaveValue('');
  });

  // U10
  it('U10 shows text and no controls to a viewer', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }), scopes: VIEWER_SCOPES });
    const region = await panel();
    expect(await within(region).findByText('Ada Agent')).toBeInTheDocument();
    await waitFor(() => expect(region).toHaveTextContent('Support'));
    expect(within(region).queryByRole('combobox')).not.toBeInTheDocument();
    expect(within(region).queryByRole('button')).toBeNull();
  });

  // 47-U35
  it('47-U35 makes the team select searchable above 10 teams, and read only with a loader while it saves', async () => {
    const many = Array.from({ length: 11 }, (_, i) =>
      i === 0
        ? teamOf()
        : teamOf({
            id: `0190f0e0-0000-7000-8000-0000000001${String(i).padStart(2, '0')}`,
            name: `Team ${i}`,
          }),
    );
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }), teams: many, delay: gate });
    await panel();
    const team = await screen.findByRole('combobox', { name: 'Team' });
    await waitFor(() => expect(team).not.toHaveAttribute('readonly'));
    // A searchable `Select` has an input that the user can type in.
    expect(team).not.toHaveAttribute('readonly');
    await choose('Team', 'Team 1');
    await waitFor(() => expect(team).toHaveAttribute('readonly'));
    expect(team).not.toBeDisabled();
    expect(team).toHaveAttribute('aria-busy', 'true');
    expect(document.querySelector('.mantine-Select-section .mantine-Loader-root')).not.toBeNull();
    release();
    await waitFor(() => expect(team).not.toHaveAttribute('readonly'));
  });

  // 47-U35 (10 teams)
  it('47-U35 makes the team select not searchable with 10 teams', async () => {
    const ten = Array.from({ length: 10 }, (_, i) =>
      i === 0
        ? teamOf()
        : teamOf({
            id: `0190f0e0-0000-7000-8000-0000000001${String(i).padStart(2, '0')}`,
            name: `Team ${i}`,
          }),
    );
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }), teams: ten });
    await panel();
    const team = await screen.findByRole('combobox', { name: 'Team' });
    await waitFor(() => expect(team).toHaveValue('Support'));
    expect(team).toHaveAttribute('readonly');
  });

  // R10
  it('47-R10 says that the ticket has a new team when it had no assignee', async () => {
    const requests = setup({ ticket: ticketOf(1, { assignment: unassigned() }) });
    await panel();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Support'),
    );
    await choose('Team', 'Billing');
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(await screen.findByText('Team changed')).toBeInTheDocument();
    expect(screen.getByText('The ticket has a new team.')).toBeInTheDocument();
    expect(screen.queryByText('The ticket has no assignee now.')).not.toBeInTheDocument();
  });

  // 47-U36
  it('47-U36 shows the current assignee with "(not a member)", and loads a team outside the page', async () => {
    const gone = '0190f0e0-0000-7000-8000-0000000000b9';
    const requests = setup({
      ticket: ticketOf(1, {
        assignment: assignmentOf({
          teamId: OTHER_TEAM_ID,
          assigneeId: gone,
          assigneeType: 'agent',
        }),
      }),
      teams: [teamOf()],
    });
    await panel();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Billing'),
    );
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Assignee' })).toHaveValue(
        'Agent 0190f0e0 (not a member)',
      ),
    );
    expect(requests.some((r) => r.url.pathname === `/v1/teams/${OTHER_TEAM_ID}`)).toBe(true);
  });

  // 47-U36
  it('47-U36 shows the hint with a link to the Teams page when no team exists', async () => {
    setup({ teams: [] });
    await panel();
    expect(await screen.findByRole('link', { name: 'Teams page' })).toHaveAttribute(
      'href',
      '/teams',
    );
    expect(screen.getByText(/No teams\. An admin creates teams on the/)).toBeInTheDocument();
  });

  // U24
  it('U24 shows the message of 409 ticket_closed below the field and loads the ticket again', async () => {
    const requests = setup({
      ticket: ticketOf(1, { assignment: unassigned() }),
      put: () => problemResponse(409, 'ticket_closed'),
    });
    await panel();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await choose('Assignee', 'Agent 0190f0e0');
    expect(
      await screen.findByText('This ticket is closed. It cannot be assigned.'),
    ).toBeInTheDocument();
    await waitFor(() =>
      expect(
        requests.filter((r) => r.url.pathname === `/v1/tickets/${TICKET_ID}`).length,
      ).toBeGreaterThan(1),
    );
  });

  // U24
  it('U24 shows the error of 422 team_unknown below the field Team', async () => {
    setup({ put: () => problemResponse(422, 'team_unknown') });
    await panel();
    await choose('Team', 'Support');
    expect(await screen.findByText('This team does not exist now.')).toBeInTheDocument();
  });

  // U24
  it('U24 shows a red notification for a failed "Assign to me"', async () => {
    setup({
      ticket: ticketOf(1, { assignment: unassigned() }),
      put: () => problemResponse(409, 'ticket_closed'),
    });
    await panel();
    await userEvent.click(await screen.findByRole('button', { name: 'Assign to me' }));
    expect(
      await screen.findByText('This ticket is closed. It cannot be assigned.'),
    ).toBeInTheDocument();
  });

  // U25
  it('U25 shows no "Assign to me" when the sub is not a UUID', async () => {
    setup({
      ticket: ticketOf(1, { assignment: unassigned() }),
      user: { sub: 'test-user', name: 'Test User' },
    });
    await panel();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    expect(screen.queryByRole('button', { name: 'Assign to me' })).not.toBeInTheDocument();
  });

  // 47-U39
  it('47-U39 shows a load error with "Try again" below the field for the members, and the page stays', async () => {
    let fail = true;
    setup({
      ticket: ticketOf(1, { assignment: assignmentOf() }),
      membersGet: () => (fail ? problemResponse(500, 'internal') : undefined),
    });
    await panel();
    expect(await screen.findByText('Problem internal')).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(screen.queryByText('Problem internal')).toBeNull());
    expect(screen.getByRole('combobox', { name: 'Team' })).toBeInTheDocument();
  });

  // 47-U39
  it('47-U39 shows a load error with "Try again" for the team list, and the page stays', async () => {
    let fail = true;
    const { api } = fakeApi((r) => {
      const path = r.url.pathname;
      if (path === '/v1/teams')
        return fail ? problemResponse(500, 'internal') : jsonResponse({ items: TEAMS });
      if (path.endsWith('/messages')) return jsonResponse({ items: [] });
      if (path.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      return jsonResponse(ticketOf(1));
    });
    renderRoute(
      <TicketPage />,
      '/tickets/:ticketId',
      `/tickets/${TICKET_ID}`,
      api,
      undefined,
      ADMIN_SCOPES,
      UUID_USER,
    );
    await panel();
    expect(await screen.findByText('Problem internal')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: '#1 Subject 1' })).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('combobox', { name: 'Team' })).toBeInTheDocument();
  });

  // U17
  it('U17 has no axe violation as a viewer', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }), scopes: VIEWER_SCOPES });
    const region = await panel();
    await within(region).findByText('Ada Agent');
    expect((await axeCheck()).violations).toEqual([]);
  });

  // U17
  it('U17 has no axe violation as an admin', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await screen.findByRole('combobox', { name: 'Team' });
    await screen.findByRole('combobox', { name: 'Assignee' });
    expect((await axeCheck()).violations).toEqual([]);
  });
});

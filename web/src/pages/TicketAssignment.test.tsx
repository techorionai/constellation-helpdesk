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
  queryClient?: QueryClient;
}

function setup({
  ticket = ticketOf(1),
  scopes = ADMIN_SCOPES,
  user = UUID_USER,
  teams = TEAMS,
  put,
  teamGet,
  queryClient,
}: Options = {}) {
  let current: Record<string, unknown> = ticket;
  const { api, requests } = fakeApi((r) => {
    const path = r.url.pathname;
    if (path === `/v1/tickets/${TICKET_ID}/assignment`) {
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
    if (members) return jsonResponse({ items: MEMBERS[members[1]!] ?? [] });
    const team = /^\/v1\/teams\/([^/]+)$/.exec(path);
    if (team) {
      return (
        teamGet?.(team[1]!) ??
        jsonResponse(TEAMS.find((t) => t.id === team[1]) ?? teamOf({ id: team[1] }))
      );
    }
    if (path.endsWith('/messages')) return jsonResponse({ items: [] });
    if (path.startsWith('/v1/customers/')) return jsonResponse({ id: 'c' });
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
const section = async () => {
  await screen.findByRole('heading', { name: 'Assignment' });
  return screen.getByRole('region', { name: 'Assignment' });
};

async function choose(name: string, option: string) {
  await userEvent.click(await screen.findByRole('combobox', { name }));
  await userEvent.click(await screen.findByRole('option', { name: option, hidden: true }));
}

describe('TicketPage assignment section', () => {
  // U1
  it('U1 puts the response in the ticket cache and loads the lists again', async () => {
    const queryClient = testQueryClient();
    const spy = vi.spyOn(queryClient, 'invalidateQueries');
    setup({
      queryClient,
      ticket: ticketOf(1, { assignment: assignmentOf() }),
    });
    await section();
    await userEvent.click(await screen.findByRole('button', { name: 'Unassign' }));
    await screen.findByText('Ticket unassigned');
    const cached = queryClient.getQueryData<{ assignment?: { assigneeId?: string } }>(
      ticketKeys.detail(TICKET_ID),
    );
    expect(cached?.assignment?.assigneeId).toBeUndefined();
    const keys = spy.mock.calls.map((c) => JSON.stringify(c[0]?.queryKey));
    expect(keys).toContain(JSON.stringify(ticketKeys.lists()));
  });

  // U6
  it('U6 "Assign to me" sends the team and "me" at once and shows the notification', async () => {
    const requests = setup({
      ticket: ticketOf(1, {
        assignment: assignmentOf({ assigneeId: undefined, assigneeType: undefined }),
      }),
    });
    await section();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Support'),
    );
    await userEvent.click(await screen.findByRole('button', { name: 'Assign to me' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: TEAM_ID, assigneeId: 'me' });
    expect(await screen.findByText('Ticket assigned')).toBeInTheDocument();
    expect(screen.getByText('The ticket is assigned.')).toBeInTheDocument();
    expect(await within(await section()).findByText('Ada Agent')).toBeInTheDocument();
  });

  // U7
  it('U7 shows no "Assign to me" when the user is not a member of the team', async () => {
    setup({
      ticket: ticketOf(1, {
        assignment: { teamId: OTHER_TEAM_ID, assignedAt: '2026-11-03T10:00:00Z' },
      }),
    });
    await section();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Billing'),
    );
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    expect(screen.queryByRole('button', { name: 'Assign to me' })).not.toBeInTheDocument();
  });

  // U8
  it('U8 "Unassign" keeps the team, has no confirmation, and "Undo" sends the previous assignment', async () => {
    const requests = setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await section();
    await userEvent.click(await screen.findByRole('button', { name: 'Unassign' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: TEAM_ID });
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(await screen.findByText('Ticket unassigned')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(2));
    expect(puts(requests)[1]?.body).toEqual({ teamId: TEAM_ID, assigneeId: USER_ID });
  });

  // U8
  it('U8 "Unassign" sends {} for a ticket with no team', async () => {
    const requests = setup({
      ticket: ticketOf(1, {
        assignment: {
          assigneeId: USER_ID,
          assigneeType: 'user',
          assignedAt: '2026-11-03T10:00:00Z',
        },
      }),
    });
    await section();
    await userEvent.click(await screen.findByRole('button', { name: 'Unassign' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({});
  });

  // U9
  it('U9 shows the error of 422 assignee_not_member on the field Assignee', async () => {
    setup({
      ticket: ticketOf(1, {
        assignment: assignmentOf({ assigneeId: undefined, assigneeType: undefined }),
      }),
      put: () => problemResponse(422, 'assignee_not_member'),
    });
    await section();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await choose('Assignee', 'agent 0190f0e0');
    await userEvent.click(screen.getByRole('button', { name: 'Save assignment' }));
    expect(
      await screen.findByText('This principal is not a member of the team.'),
    ).toBeInTheDocument();
  });

  // U10
  it('U10 shows text and no controls to a viewer', async () => {
    setup({
      ticket: ticketOf(1, { assignment: assignmentOf() }),
      scopes: VIEWER_SCOPES,
    });
    const region = await section();
    expect(await within(region).findByText('Ada Agent')).toBeInTheDocument();
    await waitFor(() => expect(region).toHaveTextContent('Team: Support'));
    expect(within(region).queryByRole('combobox')).not.toBeInTheDocument();
    expect(within(region).queryByRole('button')).not.toBeInTheDocument();
  });

  // U10
  it('U10 disables the controls of a closed ticket', async () => {
    setup({ ticket: ticketOf(1, { status: 'closed', assignment: assignmentOf() }) });
    await section();
    expect(await screen.findByRole('combobox', { name: 'Team' })).toBeDisabled();
    expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Save assignment' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Unassign' })).toBeDisabled();
  });

  // U20
  it('U20 follows the rules of the team and the assignee fields', async () => {
    const requests = setup();
    await section();
    const assignee = await screen.findByRole('combobox', { name: 'Assignee' });
    expect(assignee).toBeDisabled();
    expect(screen.getByText('Select a team first')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Assign to me' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save assignment' })).toBeDisabled();
    await choose('Team', 'Support');
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await choose('Assignee', 'agent 0190f0e0');
    await choose('Team', 'Billing');
    expect(screen.getByRole('combobox', { name: 'Assignee' })).toHaveValue('');
    await choose('Team', 'Support');
    await choose('Assignee', 'agent 0190f0e0');
    await userEvent.click(screen.getByRole('button', { name: 'Save assignment' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ teamId: TEAM_ID, assigneeId: OTHER_ID });
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Save assignment' })).toBeDisabled(),
    );
  });

  // U20
  it('U20 shows a current assignee that is not a member, and loads a team outside the page', async () => {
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
    await section();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Billing'),
    );
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Assignee' })).toHaveValue(
        'agent 0190f0e0 (not a member)',
      ),
    );
    expect(requests.some((r) => r.url.pathname === `/v1/teams/${OTHER_TEAM_ID}`)).toBe(true);
  });

  // U24
  it('U24 shows the message of 409 ticket_closed and loads the ticket again', async () => {
    const requests = setup({
      ticket: ticketOf(1, {
        assignment: assignmentOf({ assigneeId: undefined, assigneeType: undefined }),
      }),
      put: () => problemResponse(409, 'ticket_closed'),
    });
    await section();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    await choose('Assignee', 'agent 0190f0e0');
    await userEvent.click(screen.getByRole('button', { name: 'Save assignment' }));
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
  it('U24 shows the error of 422 team_unknown on the field Team', async () => {
    setup({ put: () => problemResponse(422, 'team_unknown') });
    await section();
    await choose('Team', 'Support');
    await userEvent.click(screen.getByRole('button', { name: 'Save assignment' }));
    expect(await screen.findByText('This team does not exist now.')).toBeInTheDocument();
  });

  // U24
  it('U24 shows a red notification for a failed "Assign to me"', async () => {
    setup({
      ticket: ticketOf(1, {
        assignment: assignmentOf({ assigneeId: undefined, assigneeType: undefined }),
      }),
      put: () => problemResponse(409, 'ticket_closed'),
    });
    await section();
    await userEvent.click(await screen.findByRole('button', { name: 'Assign to me' }));
    expect(
      await screen.findByText('This ticket is closed. It cannot be assigned.'),
    ).toBeInTheDocument();
  });

  // U25
  it('U25 shows no "Assign to me" when the sub is not a UUID', async () => {
    setup({
      ticket: ticketOf(1, {
        assignment: assignmentOf({ assigneeId: undefined, assigneeType: undefined }),
      }),
      user: { sub: 'test-user', name: 'Test User' },
    });
    await section();
    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Assignee' })).toBeEnabled());
    expect(screen.queryByRole('button', { name: 'Assign to me' })).not.toBeInTheDocument();
  });

  it('shows the hint when no team exists', async () => {
    setup({ teams: [] });
    await section();
    expect(await screen.findByRole('link', { name: 'Teams page' })).toHaveAttribute(
      'href',
      '/teams',
    );
  });

  // U17
  it('U17 has no axe violation as a viewer', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }), scopes: VIEWER_SCOPES });
    const region = await section();
    await within(region).findByText('Ada Agent');
    expect((await axeCheck()).violations).toEqual([]);
  });

  // U17
  it('U17 has no axe violation as an admin', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await screen.findByRole('combobox', { name: 'Team' });
    expect((await axeCheck()).violations).toEqual([]);
  });
});

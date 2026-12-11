import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  OTHER_ID,
  TEAM_ID,
  USER_ID,
  UUID_USER,
  VIEWER_SCOPES,
  axeCheck,
  fakeApi,
  jsonResponse,
  memberOf,
  problemResponse,
  renderRoute,
  teamOf,
  testQueryClient,
  type Recorded,
} from '../test/render';
import { teamKeys } from '../api/teams';
import { TeamsPage } from './TeamsPage';

type Handler = (r: Recorded) => Response | undefined;

interface Options {
  scopes?: readonly string[];
  user?: typeof UUID_USER;
  list?: Handler;
  handler?: Handler;
  teams?: unknown[];
  members?: unknown[];
  path?: string;
}

function setup({
  scopes,
  user = UUID_USER,
  list,
  handler,
  teams,
  members,
  path = '/teams',
}: Options = {}) {
  const queryClient = testQueryClient();
  const team = teamOf();
  const { api, requests } = fakeApi((r) => {
    const custom = handler?.(r);
    if (custom) return custom;
    const p = r.url.pathname;
    if (p === '/v1/teams') {
      if (r.method === 'POST') return jsonResponse({ ...team, ...(r.body as object) }, 201);
      return list?.(r) ?? jsonResponse({ items: teams ?? [team] });
    }
    if (/\/members$/.test(p)) {
      return jsonResponse({ items: members ?? [memberOf(USER_ID), memberOf(OTHER_ID, 'agent')] });
    }
    if (/\/members\//.test(p)) {
      return r.method === 'DELETE'
        ? new Response(null, { status: 204 })
        : jsonResponse(
            memberOf(p.split('/').at(-1)!, (r.body as { principalType: string }).principalType),
          );
    }
    if (r.method === 'DELETE') return new Response(null, { status: 204 });
    if (r.method === 'PATCH') return jsonResponse({ ...team, ...(r.body as object) });
    return jsonResponse(team);
  });
  renderRoute(<TeamsPage />, '/teams', path, api, queryClient, scopes, user);
  return { requests, queryClient };
}

const bodies = (requests: Recorded[], method: string) =>
  requests.filter((r) => r.method === method).map((r) => r.body);

async function openMenu(name = 'Support') {
  await userEvent.click(await screen.findByRole('button', { name: `Actions for ${name}` }));
}

async function openDrawer() {
  await userEvent.click(await screen.findByRole('button', { name: 'Support' }));
  return screen.findByRole('dialog', { name: 'Support' });
}

describe('TeamsPage', () => {
  // U29
  it('U29 shows the real column header row while the teams load', () => {
    setup();
    const status = screen.getByRole('status', { name: 'Loading teams' });
    const headers = within(status)
      .getAllByRole('columnheader', { hidden: true })
      .map((th) => th.textContent);
    expect(headers).toEqual(expect.arrayContaining(['Name', 'Members']));
  });

  // U11
  it('U11 shows the skeleton, then the table', async () => {
    setup();
    expect(screen.getByRole('status', { name: 'Loading teams' })).toBeInTheDocument();
    const table = await screen.findByRole('table', { name: 'Teams' });
    expect(within(table).getByText('Support')).toBeInTheDocument();
    expect(within(table).getByText('First line')).toBeInTheDocument();
    const headers = within(table)
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    // U20: no "Description" column. "Changed" shows from `sm`.
    expect(headers).toEqual(['Name', 'Members', 'Actions']);
  });

  // U11
  it('U11 shows the permission text for a 403', async () => {
    setup({ list: () => problemResponse(403, 'insufficient_scope') });
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  // U11
  it('U11 shows "No teams" with "New team" for an admin', async () => {
    setup({ teams: [] });
    expect(await screen.findByRole('heading', { name: 'No teams' })).toBeInTheDocument();
    expect(
      screen.getByText('Create a team to group the people who work on tickets.'),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'New team' })).toHaveLength(2);
  });

  // U12
  it('U12 shows "A team with this name exists." on the field Name for a 409', async () => {
    const { requests } = setup({
      handler: (r) => (r.method === 'POST' ? problemResponse(409, 'team_name_taken') : undefined),
    });
    await userEvent.click(await screen.findByRole('button', { name: 'New team' }));
    const dialog = await screen.findByRole('dialog', { name: 'New team' });
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Name' }), 'Support');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Create team' }));
    expect(await within(dialog).findByText('A team with this name exists.')).toBeInTheDocument();
    expect(bodies(requests, 'POST')).toEqual([{ name: 'Support' }]);
  });

  it('creates a team with a description and shows the notification', async () => {
    const { requests } = setup();
    await userEvent.click(await screen.findByRole('button', { name: 'New team' }));
    const dialog = await screen.findByRole('dialog', { name: 'New team' });
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Name' }), 'Billing');
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Description' }), 'Money');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Create team' }));
    expect(await screen.findByText('Team created')).toBeInTheDocument();
    expect(screen.getByText('The team is created.')).toBeInTheDocument();
    expect(bodies(requests, 'POST')).toEqual([{ name: 'Billing', description: 'Money' }]);
  });

  it('opens "New team" from the query value of the Spotlight action', async () => {
    setup({ path: '/teams?new=true' });
    expect(await screen.findByRole('dialog', { name: 'New team' })).toBeInTheDocument();
  });

  // U13
  it('U13 shows the message of 409 team_in_use in the confirmation, and the team stays', async () => {
    setup({
      handler: (r) => (r.method === 'DELETE' ? problemResponse(409, 'team_in_use') : undefined),
    });
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Delete team' }));
    const dialog = await screen.findByRole('dialog', { name: 'Delete team' });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete team' }));
    expect(
      await within(dialog).findByText(
        'Open tickets use this team. Assign them to another team first.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Teams' })).toHaveTextContent('Support');
  });

  it('deletes a team and shows the notification', async () => {
    const { requests } = setup();
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Delete team' }));
    const dialog = await screen.findByRole('dialog', { name: 'Delete team' });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete team' }));
    expect(await screen.findByText('Team deleted')).toBeInTheDocument();
    expect(requests.filter((r) => r.method === 'DELETE')).toHaveLength(1);
  });

  // U17
  it('U17 returns the focus to the opener when the drawer closes', async () => {
    setup();
    const opener = await screen.findByRole('button', { name: 'Support' });
    await userEvent.click(opener);
    await screen.findByRole('dialog', { name: 'Support' });
    await userEvent.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(opener).toHaveFocus());
  });

  // U17
  it('U17 returns the focus to the button of the row menu when "Rename" closes', async () => {
    setup();
    await openMenu();
    const trigger = await screen.findByRole('button', { name: 'Actions for Support' });
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Rename' }));
    await screen.findByRole('dialog', { name: 'Rename team' });
    await userEvent.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(trigger).toHaveFocus());
  });

  // U14
  it('U14 shows a field error for an ID that is not a UUID, then adds a member', async () => {
    const { requests } = setup();
    await userEvent.click(await openDrawerButton());
    await userEvent.click(await screen.findByRole('button', { name: 'Add member' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add member' });
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'ID' }), 'abc');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add member' }));
    expect(await within(dialog).findByText('Enter a valid ID.')).toBeInTheDocument();
    expect(requests.filter((r) => r.method === 'PUT')).toEqual([]);
    await userEvent.click(within(dialog).getByRole('radio', { name: 'Agent' }));
    await userEvent.clear(within(dialog).getByRole('textbox', { name: 'ID' }));
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'ID' }), OTHER_ID);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add member' }));
    expect(await screen.findByText('Member added')).toBeInTheDocument();
    const puts = requests.filter((r) => r.method === 'PUT');
    expect(puts[0]?.url.pathname).toBe(`/v1/teams/${TEAM_ID}/members/${OTHER_ID}`);
    expect(puts[0]?.body).toEqual({ principalType: 'agent' });
  });

  // U14
  it('U14 "Add me" adds the sub as a user', async () => {
    const { requests } = setup({ members: [memberOf(OTHER_ID, 'agent')] });
    await userEvent.click(await openDrawerButton());
    await userEvent.click(await screen.findByRole('button', { name: 'Add me' }));
    expect(await screen.findByText('Member added')).toBeInTheDocument();
    const puts = requests.filter((r) => r.method === 'PUT');
    expect(puts[0]?.url.pathname).toBe(`/v1/teams/${TEAM_ID}/members/${USER_ID}`);
    expect(puts[0]?.body).toEqual({ principalType: 'user' });
  });

  // U15
  it('U15 shows no write controls to a viewer', async () => {
    setup({ scopes: VIEWER_SCOPES });
    await screen.findByRole('table', { name: 'Teams' });
    expect(screen.queryByRole('button', { name: 'New team' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Actions for / })).not.toBeInTheDocument();
    await userEvent.click(await openDrawerButton());
    await screen.findByRole('table', { name: 'Members of Support' });
    expect(screen.queryByRole('button', { name: 'Add member' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add me' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Remove/ })).not.toBeInTheDocument();
  });

  // U19
  it('U19 renames with the changed field only, and blocks an empty description', async () => {
    const { requests } = setup();
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Rename' }));
    const dialog = await screen.findByRole('dialog', { name: 'Rename team' });
    expect(within(dialog).getByRole('button', { name: 'Save' })).toBeDisabled();
    const description = within(dialog).getByRole('textbox', { name: 'Description' });
    await userEvent.clear(description);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(
      await within(dialog).findByText('The description cannot be removed.'),
    ).toBeInTheDocument();
    expect(bodies(requests, 'PATCH')).toEqual([]);
    await userEvent.type(description, 'First line');
    const name = within(dialog).getByRole('textbox', { name: 'Name' });
    await userEvent.clear(name);
    await userEvent.type(name, 'Helpers');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Team saved')).toBeInTheDocument();
    expect(bodies(requests, 'PATCH')).toEqual([{ name: 'Helpers' }]);
  });

  // U19
  it('U19 shows the message of 400 empty_update', async () => {
    setup({
      handler: (r) => (r.method === 'PATCH' ? problemResponse(400, 'empty_update') : undefined),
    });
    await openMenu();
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Rename' }));
    const dialog = await screen.findByRole('dialog', { name: 'Rename team' });
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Name' }), 'x');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(
      await within(dialog).findByText('Change the name or the description first.'),
    ).toBeInTheDocument();
  });

  // U21
  it('U21 loads the members, the team, and the lists again after a member change', async () => {
    const { queryClient } = setup({ members: [memberOf(OTHER_ID, 'agent')] });
    const spy = vi.spyOn(queryClient, 'invalidateQueries');
    await userEvent.click(await openDrawerButton());
    await userEvent.click(await screen.findByRole('button', { name: 'Add me' }));
    await screen.findByText('Member added');
    const keys = spy.mock.calls.map((c) => JSON.stringify(c[0]?.queryKey));
    expect(keys).toContain(JSON.stringify(teamKeys.members(TEAM_ID)));
    expect(keys).toContain(JSON.stringify(teamKeys.detail(TEAM_ID)));
    expect(keys).toContain(JSON.stringify(teamKeys.lists()));
  });

  // U22
  it('U22 shows the texts of 409 team_member_type_conflict and team_member_limit on the field ID', async () => {
    let code = 'team_member_type_conflict';
    setup({
      handler: (r) => (r.method === 'PUT' ? problemResponse(409, code) : undefined),
    });
    await userEvent.click(await openDrawerButton());
    await userEvent.click(await screen.findByRole('button', { name: 'Add member' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add member' });
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'ID' }), OTHER_ID);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add member' }));
    expect(
      await within(dialog).findByText('This ID is a member of another team with a different type.'),
    ).toBeInTheDocument();
    code = 'team_member_limit';
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add member' }));
    expect(
      await within(dialog).findByText('A team has a maximum of 200 members.'),
    ).toBeInTheDocument();
  });

  // U22
  it('U22 shows a red notification for "Add me" with 409 team_member_type_conflict', async () => {
    setup({
      members: [memberOf(OTHER_ID, 'agent')],
      handler: (r) =>
        r.method === 'PUT' ? problemResponse(409, 'team_member_type_conflict') : undefined,
    });
    await userEvent.click(await openDrawerButton());
    await userEvent.click(await screen.findByRole('button', { name: 'Add me' }));
    expect(
      await screen.findByText('This ID is a member of another team with a different type.'),
    ).toBeInTheDocument();
  });

  // U23
  it('U23 removes a member with no confirmation, and "Undo" adds it again with its type', async () => {
    const { requests } = setup();
    await userEvent.click(await openDrawerButton());
    await userEvent.click(
      await screen.findByRole('button', { name: `Remove Agent ${OTHER_ID.slice(0, 8)}` }),
    );
    expect(await screen.findByText('Member removed')).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: /Remove/ })).not.toBeInTheDocument();
    const deletes = requests.filter((r) => r.method === 'DELETE');
    expect(deletes[0]?.url.pathname).toBe(`/v1/teams/${TEAM_ID}/members/${OTHER_ID}`);
    await userEvent.click(screen.getByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(requests.filter((r) => r.method === 'PUT')).toHaveLength(1));
    const put = requests.find((r) => r.method === 'PUT');
    expect(put?.url.pathname).toBe(`/v1/teams/${TEAM_ID}/members/${OTHER_ID}`);
    expect(put?.body).toEqual({ principalType: 'agent' });
  });

  // U23
  it('U23 shows "Member not found" for a 404 team_member_not_found', async () => {
    setup({
      handler: (r) =>
        r.method === 'DELETE' ? problemResponse(404, 'team_member_not_found') : undefined,
    });
    await userEvent.click(await openDrawerButton());
    await userEvent.click(
      await screen.findByRole('button', { name: `Remove Agent ${OTHER_ID.slice(0, 8)}` }),
    );
    expect(await screen.findByText('Member not found')).toBeInTheDocument();
    expect(screen.getByText('This member is not in the team now.')).toBeInTheDocument();
  });

  // U24
  it('U24 closes the drawer and shows "Team not found" for a 404 team_not_found', async () => {
    setup({
      handler: (r) => (r.method === 'DELETE' ? problemResponse(404, 'team_not_found') : undefined),
    });
    await userEvent.click(await openDrawerButton());
    await userEvent.click(
      await screen.findByRole('button', { name: `Remove Agent ${OTHER_ID.slice(0, 8)}` }),
    );
    expect(await screen.findByText('Team not found')).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: 'Support' })).not.toBeInTheDocument(),
    );
  });

  // U25
  it('U25 shows no "Add me" when the sub is not a UUID', async () => {
    setup({ user: { sub: 'test-user', name: 'Test User' } });
    await userEvent.click(await openDrawerButton());
    await screen.findByRole('button', { name: 'Add member' });
    expect(screen.queryByRole('button', { name: 'Add me' })).not.toBeInTheDocument();
  });

  // U11
  it('U11 shows "No members" in the drawer', async () => {
    setup({
      handler: (r) => (/\/members$/.test(r.url.pathname) ? jsonResponse({ items: [] }) : undefined),
    });
    await userEvent.click(await openDrawerButton());
    expect(await screen.findByText('This team has no members.')).toBeInTheDocument();
  });

  // U17
  it('U17 has no axe violation on the page and with the drawer open', async () => {
    setup();
    await screen.findByRole('table', { name: 'Teams' });
    expect((await axeCheck()).violations).toEqual([]);
    await userEvent.click(await openDrawerButton());
    await screen.findByRole('table', { name: 'Members of Support' });
    expect((await axeCheck(await screen.findByRole('dialog'))).violations).toEqual([]);
  });
});

async function openDrawerButton() {
  return screen.findByRole('button', { name: 'Support' });
}

// Keep the helper that opens the drawer in one place for later tests.
void openDrawer;

// 48-U8, 48-U21, 48-U22, 48-U31
describe('TeamsPage members and cards (plan 025)', () => {
  it('U8 shows each member as a person label with no badge, and the remove names match', async () => {
    setup();
    await userEvent.click(await openDrawerButton());
    const table = await screen.findByRole('table', { name: 'Members of Support' });
    expect(within(table).getByText('Ada Agent')).toBeInTheDocument();
    expect(within(table).getByText(`Agent ${OTHER_ID.slice(0, 8)}`)).toBeInTheDocument();
    expect(table.querySelector('.mantine-Badge-root')).toBeNull();
    expect(within(table).getByRole('button', { name: 'Remove Ada Agent' })).toBeInTheDocument();
  });

  it('U12 the members table has the table border and the row hover', async () => {
    setup();
    await userEvent.click(await openDrawerButton());
    const table = await screen.findByRole('table', { name: 'Members of Support' });
    expect(table).toHaveAttribute('data-highlight-on-hover', 'true');
    expect(table.closest('.mantine-datatable')).toHaveClass('mantine-datatable-with-border');
  });

  it('U21 shows "Add me" only for a user that is not a member', async () => {
    setup();
    await userEvent.click(await openDrawerButton());
    await screen.findByRole('table', { name: 'Members of Support' });
    expect(screen.queryByRole('button', { name: 'Add me' })).toBeNull();
  });

  it('U21 shows a loader on the removed member, disables no Remove button, and sends one request', async () => {
    let release: (r: Response) => void = () => {};
    const pending = new Promise<Response>((resolve) => (release = resolve));
    const { requests } = setup({
      handler: (r) => (r.method === 'DELETE' ? (pending as unknown as Response) : undefined),
    });
    await userEvent.click(await openDrawerButton());
    const remove = await screen.findByRole('button', {
      name: `Remove Agent ${OTHER_ID.slice(0, 8)}`,
    });
    await userEvent.click(remove);
    await userEvent.click(remove);
    await waitFor(() => expect(remove).toHaveAttribute('data-loading', 'true'));
    expect(requests.filter((r) => r.method === 'DELETE')).toHaveLength(1);
    expect(screen.getByRole('button', { name: 'Remove Ada Agent' })).toBeEnabled();
    release(new Response(null, { status: 204 }));
    expect(
      await screen.findByText(`Agent ${OTHER_ID.slice(0, 8)} is not a member of the team now.`),
    ).toBeInTheDocument();
  });

  it('U20 shows the description below the name, "No description", and a right aligned member count', async () => {
    setup({
      teams: [
        teamOf({ memberCount: 1 }),
        teamOf({ id: OTHER_ID, name: 'Billing', memberCount: 0, description: undefined }),
      ],
    });
    await screen.findByRole('table', { name: 'Teams' });
    const rows = within(screen.getByRole('table', { name: 'Teams' })).getAllByRole('row');
    expect(rows[1]!.textContent).toContain('First line');
    expect(within(rows[1]!).getByText('1')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('0')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('No description')).toBeInTheDocument();
  });

  it('U31 shows no write control to a viewer, and the members stay', async () => {
    setup({ scopes: VIEWER_SCOPES });
    await userEvent.click(await openDrawerButton());
    const table = await screen.findByRole('table', { name: 'Members of Support' });
    expect(within(table).getByText('Ada Agent')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Remove/ })).toBeNull();
    expect(screen.queryByRole('button', { name: 'New team' })).toBeNull();
  });

  it('U30 shows the problem alert with "Try again" in the drawer for a members list that fails to load', async () => {
    let fail = true;
    setup({
      handler: (r) =>
        r.method === 'GET' && /\/members$/.test(r.url.pathname) && fail
          ? problemResponse(503, 'service_unavailable')
          : undefined,
    });
    await userEvent.click(await openDrawerButton());
    const retry = await screen.findByRole('button', { name: 'Try again' });
    fail = false;
    await userEvent.click(retry);
    expect(await screen.findByRole('table', { name: 'Members of Support' })).toBeInTheDocument();
  });

  it('U30 closes the drawer and shows "Team not found" when the members list gives team_not_found', async () => {
    setup({
      handler: (r) =>
        r.method === 'GET' && /\/members$/.test(r.url.pathname)
          ? problemResponse(404, 'team_not_found')
          : undefined,
    });
    await userEvent.click(await openDrawerButton());
    expect(await screen.findByText('Team not found')).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: 'Support' })).not.toBeInTheDocument(),
    );
  });

  it('U30 keeps the member and shows the red notification for a "Remove" that fails with 500', async () => {
    setup({
      handler: (r) => (r.method === 'DELETE' ? problemResponse(500, 'internal_error') : undefined),
    });
    await userEvent.click(await openDrawerButton());
    await userEvent.click(
      await screen.findByRole('button', { name: `Remove Agent ${OTHER_ID.slice(0, 8)}` }),
    );
    expect(await screen.findByText('The action failed')).toBeInTheDocument();
    expect(screen.queryByText('Member removed')).toBeNull();
    expect(
      screen.getByRole('button', { name: `Remove Agent ${OTHER_ID.slice(0, 8)}` }),
    ).toBeInTheDocument();
  });
});

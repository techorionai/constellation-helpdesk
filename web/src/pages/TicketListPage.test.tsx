import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  ADMIN_SCOPES,
  VIEWER_SCOPES,
  axeCheck,
  CUSTOMER_ID,
  fakeApi,
  jsonResponse,
  problemResponse,
  OTHER_ID,
  OTHER_TEAM_ID,
  UUID_USER,
  assignmentOf,
  renderRoute,
  setViewportWidth,
  teamOf,
  ticketOf,
  type Recorded,
} from '../test/render';
import type { AuthUser } from '@techorionai/constellation-ui-kit';
import { statusColor } from '../lib/status';
import { TicketListPage } from './TicketListPage';

export const TEAMS = [teamOf({ name: 'Support' }), teamOf({ id: OTHER_TEAM_ID, name: 'Billing' })];

function setup(
  path: string,
  handler?: Parameters<typeof fakeApi>[0],
  scopes: readonly string[] = ADMIN_SCOPES,
  user?: AuthUser,
) {
  const inner: Parameters<typeof fakeApi>[0] =
    handler ??
    ((r) =>
      r.url.searchParams.get('pageToken')
        ? jsonResponse({ items: [ticketOf(3)], nextPageToken: 'tok-3' })
        : jsonResponse({ items: [ticketOf(1), ticketOf(2)], nextPageToken: 'tok-2' }));
  // The filters load the teams. The ticket handlers do not see these requests.
  const requests: Recorded[] = [];
  const { api } = fakeApi((r) => {
    if (r.url.pathname === '/v1/teams') return jsonResponse({ items: TEAMS });
    requests.push(r);
    return inner(r);
  });
  renderRoute(<TicketListPage />, '/tickets', path, api, undefined, scopes, user);
  return requests;
}

const where = () => screen.getByTestId('where');
const link = (n: number) => `#${n} Subject ${n}`;

describe('TicketListPage', () => {
  it('shows the rows with links and a Next page button that sends the page token', async () => {
    const requests = setup('/tickets');
    expect(await screen.findByRole('link', { name: link(1) })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: link(2) })).toHaveAttribute(
      'href',
      `/tickets/${ticketOf(2).id}`,
    );
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      '/tickets/new',
    );
    expect(screen.getByText('Newest first.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByRole('link', { name: link(3) })).toBeInTheDocument();
    expect(requests.at(-1)?.url.searchParams.get('pageToken')).toBe('tok-2');
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('25');
  });

  // U1
  it('U1 reads the status filter and the page size from the URL', async () => {
    const requests = setup('/tickets?status=open&pageSize=50');
    expect(await screen.findByRole('link', { name: link(1) })).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get('status')).toBe('open');
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('50');
    expect(screen.getByRole('combobox', { name: 'Status' })).toHaveValue('open');
    expect(screen.getByRole('combobox', { name: 'Rows per page' })).toHaveValue('50');
  });

  // U2
  it('U2 puts the page in the URL, and a filter change clears it', async () => {
    const requests = setup('/tickets');
    await screen.findByRole('link', { name: link(1) });
    expect(screen.getByText('Page 1')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'First page' })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(where()).toHaveTextContent('pageToken=tok-2&page=2'));
    expect(await screen.findByText('Page 2')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('combobox', { name: 'Status' }));
    await userEvent.click(await screen.findByRole('option', { name: 'pending', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent('status=pending'));
    expect(where()).not.toHaveTextContent('pageToken');
    expect(where()).not.toHaveTextContent('page=');
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('status')).toBe('pending'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
  });

  it('a page size change goes to page 1 and keeps the filters', async () => {
    const requests = setup('/tickets?status=open&pageToken=tok-2&page=2');
    await screen.findByRole('link', { name: link(3) });
    await userEvent.click(screen.getByRole('combobox', { name: 'Rows per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '100', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent('/tickets?status=open&pageSize=100'));
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('pageSize')).toBe('100'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
  });

  // U3
  it('U3 sends the page size 25 for a value that is not in the list', async () => {
    const requests = setup('/tickets?pageSize=7');
    await screen.findByRole('link', { name: link(1) });
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('25');
  });

  // U4
  it('U4 shows the skeleton on the first load', () => {
    setup('/tickets', () => new Promise<Response>(() => {}));
    expect(screen.getByRole('status', { name: 'Loading tickets' })).toBeInTheDocument();
  });

  // U4
  it('U4 shows the problem alert with "Try again" for a 500', async () => {
    setup('/tickets', () => problemResponse(500, 'internal_error'));
    expect(await screen.findByText('Problem internal_error')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  // U4
  it('U4 shows the empty state with an icon and an h2 title', async () => {
    setup('/tickets', () => jsonResponse({ items: [] }));
    expect(
      await screen.findByRole('heading', { name: 'No tickets', level: 2 }),
    ).toBeInTheDocument();
    expect(document.querySelector('svg.tabler-icon-ticket-off')).not.toBeNull();
  });

  // U4
  it('U4 shows the empty state of a filter, and "Clear filters" removes the filters', async () => {
    const requests = setup('/tickets?status=closed&priority=low&pageSize=50', () =>
      jsonResponse({ items: [] }),
    );
    const heading = await screen.findByRole('heading', {
      name: 'No tickets match this filter.',
      level: 2,
    });
    const state = heading.parentElement!.parentElement!;
    await userEvent.click(within(state).getByRole('button', { name: 'Clear filters' }));
    await waitFor(() => expect(where()).toHaveTextContent('/tickets?pageSize=50'));
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.has('status')).toBe(false));
  });

  // U5 of #12
  it('reads the customer and priority filters from the URL', async () => {
    const requests = setup(`/tickets?customerId=${CUSTOMER_ID}&priority=high`);
    await screen.findByRole('link', { name: link(1) });
    expect(requests[0]?.url.searchParams.get('customerId')).toBe(CUSTOMER_ID);
    expect(requests[0]?.url.searchParams.get('priority')).toBe('high');
    expect(screen.getByRole('combobox', { name: 'Priority' })).toHaveValue('high');
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      `/tickets/new?customerId=${CUSTOMER_ID}`,
    );
  });

  // U28 of #12
  it('ignores a customerId that is not a UUID', async () => {
    const requests = setup('/tickets?customerId=not-a-uuid');
    await screen.findByRole('link', { name: link(1) });
    expect(requests.every((r) => !r.url.searchParams.has('customerId'))).toBe(true);
  });

  // U14 of #31
  it('shows each time in a time element with the absolute time in a tooltip', async () => {
    setup('/tickets');
    await screen.findByRole('link', { name: link(1) });
    const times = document.querySelectorAll('table time');
    expect(times).toHaveLength(2);
    const time = times[0]!;
    expect(time).toHaveAttribute('dateTime', '2026-11-01T10:00:00Z');
    expect(time.textContent).toMatch(/ago$/);
    await userEvent.hover(time);
    expect(await screen.findByText('1 Nov 2026, 10:00')).toBeInTheDocument();
  });

  it('shows the permission text for a 403 insufficient_scope', async () => {
    setup('/tickets', () =>
      problemResponse(403, 'insufficient_scope', { missingScopes: ['helpdesk:ticket:read'] }),
    );
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  // U6
  it('U6 shows no "New ticket" Button to a viewer', async () => {
    setup('/tickets', undefined, VIEWER_SCOPES);
    await screen.findByRole('link', { name: link(1) });
    expect(screen.queryByRole('link', { name: 'New ticket' })).not.toBeInTheDocument();
  });

  // U17
  it('U17 shows the text of a page link that is not valid, and "First page" keeps the filters', async () => {
    const requests = setup('/tickets?status=open&pageToken=bad&page=3', (r) =>
      r.url.searchParams.get('pageToken')
        ? problemResponse(400, 'invalid_page_token')
        : jsonResponse({ items: [ticketOf(1)] }),
    );
    expect(await screen.findByText('This page link is not valid.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'First page' }));
    await waitFor(() => expect(where()).toHaveTextContent(/^\/tickets\?status=open$/));
    await screen.findByRole('link', { name: link(1) });
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
    expect(requests.at(-1)?.url.searchParams.get('status')).toBe('open');
  });

  // U18
  it('U18 shows page 1 for a page with no token, and no page number for a bad page', async () => {
    const requests = setup('/tickets?page=3');
    await screen.findByRole('link', { name: link(1) });
    expect(screen.getByText('Page 1')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.has('pageToken')).toBe(false);
  });

  // U18
  it('U18 shows no page number when page is not an integer of 2 or more', async () => {
    setup('/tickets?pageToken=t&page=x');
    await screen.findByRole('link', { name: link(3) });
    expect(screen.queryByText(/^Page \d+$/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'First page' })).toBeEnabled();
  });

  // U19
  it('U19 the status badge has the status color and the header has the 7 columns', async () => {
    setViewportWidth(1200);
    setup('/tickets');
    await screen.findByRole('link', { name: link(1) });
    const table = screen.getByRole('table', { name: 'Tickets' });
    const headers = within(table)
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    expect(headers).toEqual([
      'Ticket',
      'Status',
      'Priority',
      'Assignee',
      'SLA',
      'Channel',
      'Created',
    ]);
    const badge = within(table).getAllByText('open')[0]!.closest('.mantine-Badge-root');
    expect(badge?.getAttribute('style') ?? '').toContain('constellation');
  });

  // U20
  it('U20 the "New ticket" Button has an icon of width 16', async () => {
    setup('/tickets');
    await screen.findByRole('link', { name: link(1) });
    const button = screen.getByRole('link', { name: 'New ticket' });
    expect(button.querySelector('svg')).toHaveAttribute('width', '16');
  });

  // U17
  it('U17 has no axe violation as an admin', async () => {
    setup('/tickets');
    await screen.findByRole('link', { name: link(1) });
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U17
  it('U17 has no axe violation as a viewer', async () => {
    setup('/tickets', undefined, VIEWER_SCOPES);
    await screen.findByRole('link', { name: link(1) });
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('statusColor', () => {
  // U19
  it('U19 gives the color of each status, and gray for an unknown status', () => {
    expect(['open', 'pending', 'resolved', 'closed', 'merged'].map(statusColor)).toEqual([
      'constellation',
      'orange',
      'green',
      'gray',
      'gray',
    ]);
  });
});

describe('TicketListPage assignment', () => {
  const assigned = ticketOf(1, { assignment: assignmentOf() });
  const unassigned = ticketOf(2);
  const unknownType = ticketOf(3, {
    assignment: assignmentOf({ assigneeId: OTHER_ID, assigneeType: 'service' }),
  });
  const handler = () => jsonResponse({ items: [assigned, unassigned, unknownType] });

  // U3
  it('U3 shows the Assignee column with the name, "Unassigned", and an unknown type as user', async () => {
    setViewportWidth(1200);
    setup('/tickets', handler, ADMIN_SCOPES, UUID_USER);
    await screen.findByRole('link', { name: link(1) });
    const table = screen.getByRole('table', { name: 'Tickets' });
    const headers = within(table)
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    expect(headers).toEqual([
      'Ticket',
      'Status',
      'Priority',
      'Assignee',
      'SLA',
      'Channel',
      'Created',
    ]);
    const rows = within(table).getAllByRole('row');
    expect(within(rows[1]!).getByText('Ada Agent')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Unassigned')).toBeInTheDocument();
    expect(within(rows[3]!).getByText(`User ${OTHER_ID.slice(0, 8)}`)).toBeInTheDocument();
  });

  // U4
  it('U4 filters "Assigned to me" and "Unassigned" in the URL and the call, and hides Channel below md', async () => {
    const requests = setup('/tickets?pageToken=t&page=2', handler);
    await screen.findByRole('link', { name: link(1) });
    const headers = within(screen.getByRole('table', { name: 'Tickets' }))
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    expect(headers).not.toContain('Channel');
    await userEvent.click(screen.getByRole('combobox', { name: 'Assignee' }));
    await userEvent.click(
      await screen.findByRole('option', { name: 'Assigned to me', hidden: true }),
    );
    await waitFor(() => expect(where()).toHaveTextContent('assigneeId=me'));
    expect(where()).not.toHaveTextContent('pageToken');
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('assigneeId')).toBe('me'));
    await userEvent.click(screen.getByRole('combobox', { name: 'Assignee' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Unassigned', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent('assigneeId=none'));
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('assigneeId')).toBe('none'));
  });

  // U5
  it('U5 filters by team, and "Clear filters" removes the assignee and the team', async () => {
    const requests = setup('/tickets?assigneeId=me', handler);
    await screen.findByRole('link', { name: link(1) });
    await userEvent.click(screen.getByRole('combobox', { name: 'Team' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Billing', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent(`teamId=${OTHER_TEAM_ID}`));
    await waitFor(() =>
      expect(requests.at(-1)?.url.searchParams.get('teamId')).toBe(OTHER_TEAM_ID),
    );
    expect(requests.at(-1)?.url.searchParams.get('assigneeId')).toBe('me');
    await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    await waitFor(() => expect(where()).not.toHaveTextContent('teamId'));
    expect(where()).not.toHaveTextContent('assigneeId');
  });
});

describe('TicketListPage SLA', () => {
  it('sends no slaBreached for "all", and true or false for the other values', async () => {
    const requests = setup('/tickets?pageToken=tok-2');
    await screen.findByRole('link', { name: link(3) });
    expect(requests[0]?.url.searchParams.has('slaBreached')).toBe(false);
    await userEvent.click(screen.getByRole('combobox', { name: 'SLA breached' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Breached', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent('slaBreached=true'));
    expect(where()).not.toHaveTextContent('pageToken');
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('slaBreached')).toBe('true'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
    await userEvent.click(screen.getByRole('combobox', { name: 'SLA breached' }));
    await userEvent.click(
      await screen.findByRole('option', { name: 'Not breached', hidden: true }),
    );
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('slaBreached')).toBe('false'));
    expect(where()).toHaveTextContent('slaBreached=false');
  });

  it('reads the filter from the URL and shows the SLA badge', async () => {
    const requests = setup('/tickets?slaBreached=true', () =>
      jsonResponse({
        items: [
          ticketOf(1, {
            sla: {
              firstResponse: { dueAt: '2026-11-01T10:00:00Z', breached: true, paused: false },
            },
          }),
        ],
      }),
    );
    await screen.findByRole('link', { name: link(1) });
    expect(requests[0]?.url.searchParams.get('slaBreached')).toBe('true');
    expect(screen.getByRole('combobox', { name: 'SLA breached' })).toHaveValue('Breached');
    expect(within(screen.getByRole('table')).getByText('Breached')).toBeInTheDocument();
  });
});

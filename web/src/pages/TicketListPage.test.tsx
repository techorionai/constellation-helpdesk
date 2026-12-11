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
  customerOf,
  renderRoute,
  setViewportWidth,
  teamOf,
  ticketOf,
  type Recorded,
} from '../test/render';
import type { AuthUser } from '@techorionai/constellation-ui-kit';
import { SCOPE } from '../lib/scopes';
import { statusColor } from '../lib/status';
import { TicketListPage } from './TicketListPage';

export const TEAMS = [teamOf({ name: 'Support' }), teamOf({ id: OTHER_TEAM_ID, name: 'Billing' })];

function setup(
  path: string,
  handler?: Parameters<typeof fakeApi>[0],
  scopes: readonly string[] = ADMIN_SCOPES,
  user?: AuthUser,
  policies: unknown[] = [],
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
    if (r.url.pathname === '/v1/sla-policies') return jsonResponse({ items: policies });
    if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
    requests.push(r);
    return inner(r);
  });
  renderRoute(<TicketListPage />, '/tickets', path, api, undefined, scopes, user);
  return requests;
}

const where = () => screen.getByTestId('where');
const link = (n: number) => `Subject ${n}`;
// Both views are in the DOM in jsdom, because the CSS of `hiddenFrom` does not load (D11).
// A test selects a link in the table.
const tableOf = () => screen.findByRole('table', { name: 'Tickets' });
const findLink = async (n: number) => within(await tableOf()).findByRole('link', { name: link(n) });

describe('TicketListPage', () => {
  it('U5 shows the rows with links and a Next page button that sends the page token', async () => {
    const requests = setup('/tickets');
    expect(await findLink(1)).toBeInTheDocument();
    expect(await findLink(2)).toHaveAttribute('href', `/tickets/${ticketOf(2).id}`);
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      '/tickets/new',
    );
    expect(screen.getByText('Newest first.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await findLink(3)).toBeInTheDocument();
    expect(requests.at(-1)?.url.searchParams.get('pageToken')).toBe('tok-2');
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('25');
  });

  // U1
  it('U1 reads the status filter and the page size from the URL', async () => {
    const requests = setup('/tickets?status=open&pageSize=50');
    expect(await findLink(1)).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get('status')).toBe('open');
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('50');
    expect(screen.getByRole('combobox', { name: 'Status' })).toHaveValue('Open');
    expect(screen.getByRole('combobox', { name: 'Rows per page' })).toHaveValue('50');
  });

  // U2
  it('U2 puts the page in the URL, and a filter change clears it', async () => {
    const requests = setup('/tickets');
    await findLink(1);
    expect(screen.getByText('1 to 2')).toBeInTheDocument();
    expect(screen.queryByText('Page 1')).toBeNull();
    expect(screen.queryByRole('button', { name: 'First page' })).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(where()).toHaveTextContent('pageToken=tok-2&page=2'));
    expect(await screen.findByText('26 to 26')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('combobox', { name: 'Status' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Pending', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent('status=pending'));
    expect(where()).not.toHaveTextContent('pageToken');
    expect(where()).not.toHaveTextContent('page=');
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('status')).toBe('pending'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
  });

  it('U5 a page size change goes to page 1 and keeps the filters', async () => {
    const requests = setup('/tickets?status=open&pageToken=tok-2&page=2');
    await findLink(3);
    await userEvent.click(screen.getByRole('combobox', { name: 'Rows per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '100', hidden: true }));
    await waitFor(() => expect(where()).toHaveTextContent('/tickets?status=open&pageSize=100'));
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('pageSize')).toBe('100'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
  });

  // U3
  it('U3 sends the page size 25 for a value that is not in the list', async () => {
    const requests = setup('/tickets?pageSize=7');
    await findLink(1);
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('25');
  });

  // U4
  it('U4 shows the skeleton on the first load', () => {
    setup('/tickets', () => new Promise<Response>(() => {}));
    expect(screen.getAllByRole('status', { name: 'Loading tickets' })).toHaveLength(1);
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
      name: 'No tickets match these filters',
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
    await findLink(1);
    expect(requests[0]?.url.searchParams.get('customerId')).toBe(CUSTOMER_ID);
    expect(requests[0]?.url.searchParams.get('priority')).toBe('high');
    expect(screen.getByRole('combobox', { name: 'Priority' })).toHaveValue('High');
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      `/tickets/new?customerId=${CUSTOMER_ID}`,
    );
  });

  // U28 of #12
  it('ignores a customerId that is not a UUID', async () => {
    const requests = setup('/tickets?customerId=not-a-uuid');
    await findLink(1);
    expect(requests.every((r) => !r.url.searchParams.has('customerId'))).toBe(true);
  });

  // U14 of #31
  it('shows each time in a time element with the absolute time in a tooltip', async () => {
    setup('/tickets');
    await findLink(1);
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
    await findLink(1);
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
    await findLink(1);
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
    expect(requests.at(-1)?.url.searchParams.get('status')).toBe('open');
  });

  // U18
  it('U18 shows the first range for a page with no token, and no range for a bad page', async () => {
    const requests = setup('/tickets?page=3');
    await findLink(1);
    expect(screen.getByText('1 to 2')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.has('pageToken')).toBe(false);
  });

  // U18
  it('U18 shows no page number when page is not an integer of 2 or more', async () => {
    setup('/tickets?pageToken=t&page=x');
    await findLink(3);
    expect(screen.queryByText(/^Page \d+$/)).not.toBeInTheDocument();
    expect(screen.queryByText(/^\d+ to \d+$/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'First page' })).toBeEnabled();
  });

  // U19
  it('U3 the status is a dot badge, the priority is a label, and the header has the 5 columns', async () => {
    setViewportWidth(1200);
    setup('/tickets');
    await findLink(1);
    const table = screen.getByRole('table', { name: 'Tickets' });
    const headers = within(table)
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    expect(headers).toEqual(['Ticket', 'Status', 'Priority', 'Assignee', 'SLA']);
    const badge = within(table).getAllByText('Open')[0]!.closest('.mantine-Badge-root');
    expect(badge).toHaveAttribute('data-variant', 'dot');
    expect(within(table).getAllByText('High').length).toBeGreaterThan(0);
    expect(within(table).queryByText('Web form')).toBeNull();
    expect(within(table).getAllByText(/^#\d+ · Created/).length).toBeGreaterThan(0);
  });

  // U20
  it('U20 the "New ticket" Button has an icon of width 16', async () => {
    setup('/tickets');
    await findLink(1);
    const button = screen.getByRole('link', { name: 'New ticket' });
    expect(button.querySelector('svg')).toHaveAttribute('width', '16');
  });

  // U17
  it('47-U19 U17 has no axe violation as an admin', async () => {
    setup('/tickets');
    await findLink(1);
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U17
  it('47-U19 U17 has no axe violation as a viewer', async () => {
    setup('/tickets', undefined, VIEWER_SCOPES);
    await findLink(1);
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
    await findLink(1);
    const table = screen.getByRole('table', { name: 'Tickets' });
    const headers = within(table)
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    expect(headers).toEqual(['Ticket', 'Status', 'Priority', 'Assignee', 'SLA']);
    const rows = within(table).getAllByRole('row');
    expect(within(rows[1]!).getByText('Ada Agent')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('Unassigned')).toBeInTheDocument();
    expect(within(rows[3]!).getByText(`User ${OTHER_ID.slice(0, 8)}`)).toBeInTheDocument();
  });

  // U4
  it('U4 filters "Assigned to me" and "Unassigned" in the URL and the call, and has no Channel column', async () => {
    const requests = setup('/tickets?pageToken=t&page=2', handler);
    await findLink(1);
    const headers = within(screen.getByRole('table', { name: 'Tickets' }))
      .getAllByRole('columnheader')
      .map((th) => th.textContent);
    expect(headers).not.toContain('Channel');
    expect(headers).not.toContain('Created');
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
    await findLink(1);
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
    await findLink(3);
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

  it('U16 reads the filter from the URL and shows the SLA badge', async () => {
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
    await findLink(1);
    expect(requests[0]?.url.searchParams.get('slaBreached')).toBe('true');
    expect(screen.getByRole('combobox', { name: 'SLA breached' })).toHaveValue('Breached');
    expect(within(screen.getByRole('table')).getByText(/^Breached/)).toBeInTheDocument();
  });
});

describe('TicketListPage cards, SLA, and pager (plan 024)', () => {
  const POLICY = {
    priority: 'high',
    firstResponseMinutes: 240,
    resolutionMinutes: 1440,
    updatedAt: '2026-11-01T10:00:00Z',
  };
  const soon = () => new Date(Date.now() + 31 * 60_000).toISOString();
  const withSla = ticketOf(1, {
    sla: { firstResponse: { dueAt: soon(), breached: false, paused: false } },
    assignment: assignmentOf(),
  });

  // 47-U15
  it('47-U15 renders a card list below sm and a table from sm, with the same content', async () => {
    setup(
      '/tickets',
      () => jsonResponse({ items: [withSla, ticketOf(2)] }),
      ADMIN_SCOPES,
      UUID_USER,
    );
    await findLink(1);
    // jsdom applies the media queries of the Mantine CSS at its 1024px width, so the cards are
    // hidden. The query for a hidden element finds them.
    const cards = document.querySelector<HTMLElement>('ul[aria-label="Tickets"]')!;
    expect(cards.className).toContain('mantine-hidden-from-sm');
    expect(
      screen.getByRole('table', { name: 'Tickets' }).closest('.mantine-visible-from-sm'),
    ).not.toBeNull();
    const items = within(cards).getAllByRole('listitem', { hidden: true });
    const card = items[0]!;
    expect(within(card).getByRole('link', { name: link(1), hidden: true })).toHaveAttribute(
      'href',
      `/tickets/${withSla.id}`,
    );
    expect(within(card).getByText('Open')).toBeInTheDocument();
    expect(within(card).getByText('Due in 30 minutes')).toBeInTheDocument();
    expect(card.textContent).toContain('#1 · Ada Agent · ');
    expect(items[1]!.textContent).toContain('#2 · Unassigned · ');
    // A card has the status, the priority, the SLA, and the meta line (UD4).
    expect(within(card).getByText('High')).toBeInTheDocument();
    expect(card.querySelector('time')).not.toBeNull();
  });

  // 47-U13
  it('47-U13 shows "Due in 30 minutes" in orange with the target name in the accessible name, and "No SLA"', async () => {
    setup(
      '/tickets',
      () => jsonResponse({ items: [withSla, ticketOf(2)] }),
      ADMIN_SCOPES,
      undefined,
      [POLICY],
    );
    const table = within(await tableOf());
    await findLink(1);
    const text = table.getByText('Due in 30 minutes').closest('[data-sla-status]')!;
    expect(text.textContent).toBe('First response: Due in 30 minutes');
    expect(text.getAttribute('style') ?? '').toContain('orange');
    expect(text.closest('.mantine-Badge-root')).toBeNull();
    expect(table.getByText('No SLA')).toBeInTheDocument();
  });

  // 47-U26
  it('47-U26 shows the priority text without the word "priority" and the status with a capital letter', async () => {
    setViewportWidth(1200);
    setup('/tickets');
    const table = within(await tableOf());
    await findLink(1);
    expect(table.getAllByText('High').length).toBeGreaterThan(0);
    expect(table.queryByText('High priority')).toBeNull();
    expect(table.queryByText('open')).toBeNull();
  });

  // 47-U16
  it('47-U16 shows no pager for one page, and the range text for a page with a next page', async () => {
    setup('/tickets', () => jsonResponse({ items: [ticketOf(1)] }));
    await findLink(1);
    expect(screen.queryByRole('navigation', { name: 'Pages of tickets' })).toBeNull();
  });

  it('47-U16 shows "1 to 2" and the pager with a next page', async () => {
    setup('/tickets');
    await findLink(1);
    expect(screen.getByText('1 to 2')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next page' })).toBeEnabled();
  });

  // 47-U15
  it('U3 the ticket cell has the subject and the meta line', async () => {
    setup('/tickets');
    const table = within(await tableOf());
    await findLink(1);
    const cell = table.getByRole('link', { name: link(1) }).closest('td')!;
    expect(cell.textContent).toMatch(/^Subject 1#1 · Created /);
  });

  // U4
  it('U4 each filter has a visible label, the placeholder "Any", and options with capital letters', async () => {
    setup('/tickets');
    await findLink(1);
    for (const name of ['Status', 'Priority', 'Assignee', 'Team', 'SLA breached']) {
      const input = screen.getByRole('combobox', { name });
      expect(input).toHaveAttribute('placeholder', 'Any');
      const label = document.querySelector(`label[for="${input.id}"]`);
      expect(label?.textContent).toContain(name);
    }
    expect(screen.queryByRole('button', { name: 'Clear filters' })).toBeNull();
    await userEvent.click(screen.getByRole('combobox', { name: 'Status' }));
    expect(await screen.findByRole('option', { name: 'Open', hidden: true })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'All', hidden: true })).toBeNull();
  });

  // U4
  it('U4 a filter with a value has a clear button, and "Clear filters" shows', async () => {
    setup('/tickets?status=open');
    await findLink(1);
    expect(document.querySelector('[aria-label="Clear Status"]')).not.toBeNull();
    // The chevron is not in the field (D8).
    const root = screen.getByRole('combobox', { name: 'Status' }).closest('.mantine-Select-root')!;
    expect(root.querySelector('[data-combobox-chevron]')).toBeNull();
    expect(screen.getByRole('button', { name: 'Clear filters' })).toBeInTheDocument();
  });

  // U25
  it('U25 the customer filter is a pill that the user removes', async () => {
    setup(`/tickets?customerId=${CUSTOMER_ID}&priority=high`);
    await findLink(1);
    expect((await screen.findAllByText('Carla Customer')).length).toBeGreaterThan(0);
    expect(screen.queryByRole('button', { name: 'Clear customer filter' })).toBeNull();
    await userEvent.click(
      screen.getAllByRole('button', { name: 'Remove the customer filter' })[0]!,
    );
    await waitFor(() => expect(where()).not.toHaveTextContent('customerId'));
    expect(where()).toHaveTextContent('priority=high');
  });

  // U25
  it('U25 shows "Filters (1)" below sm with a customer filter, and the pill below the button', async () => {
    setViewportWidth(375);
    setup(`/tickets?customerId=${CUSTOMER_ID}`);
    await findLink(1);
    expect(screen.getByRole('button', { name: 'Filters (1)', hidden: true })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Clear', hidden: true })).toBeInTheDocument();
  });

  // U25
  it('U25 shows "One customer" in the pill without the customer read scope', async () => {
    setup(`/tickets?customerId=${CUSTOMER_ID}`, undefined, [SCOPE.ticketRead]);
    await findLink(1);
    expect((await screen.findAllByText('One customer')).length).toBeGreaterThan(0);
    expect(screen.queryByText('Carla Customer')).toBeNull();
  });

  // R21
  it('R21 the sentence of an empty filtered list names the team and the customer, and ends with "and"', async () => {
    setup(`/tickets?status=pending&teamId=${TEAMS[1]!.id}&customerId=${CUSTOMER_ID}`, () =>
      jsonResponse({ items: [] }),
    );
    expect(
      await screen.findByText(
        'No ticket has the status Pending, is in the Billing team, and is for Carla Customer. Change or clear the filters.',
      ),
    ).toBeInTheDocument();
  });

  // R21
  it('R21 the sentence of two filter parts joins them with "and" and no comma', async () => {
    setup('/tickets?status=closed&priority=low', () => jsonResponse({ items: [] }));
    expect(
      await screen.findByText(
        'No ticket has the status Closed and has the priority Low. Change or clear the filters.',
      ),
    ).toBeInTheDocument();
  });

  // R22
  it('R22 a filter value has the full text in the title for the ellipsis', async () => {
    setup(`/tickets?teamId=${TEAMS[1]!.id}`);
    await findLink(1);
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Team' })).toHaveValue('Billing'),
    );
    expect(screen.getByRole('combobox', { name: 'Team' })).toHaveAttribute('title', 'Billing');
  });

  // U29
  it('U29 the ticket list shows the real column header row while it loads', () => {
    setup('/tickets', () => new Promise<Response>(() => {}));
    const status = screen.getByRole('status', { name: 'Loading tickets' });
    const headers = within(status)
      .getAllByRole('columnheader', { hidden: true })
      .map((th) => th.textContent);
    expect(headers).toEqual(['Ticket', 'Status', 'Priority', 'Assignee', 'SLA']);
  });

  // U26
  it('U26 an empty list has no toolbar and no header button', async () => {
    setup('/tickets', () => jsonResponse({ items: [] }));
    await screen.findByRole('heading', { name: 'No tickets', level: 2 });
    expect(screen.queryByRole('combobox', { name: 'Status' })).toBeNull();
    expect(screen.getAllByRole('link', { name: 'New ticket' })).toHaveLength(1);
  });
});

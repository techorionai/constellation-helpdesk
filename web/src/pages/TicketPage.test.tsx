import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  ADMIN_SCOPES,
  VIEWER_SCOPES,
  axeCheck,
  CUSTOMER_ID,
  TICKET_ID,
  assignmentOf,
  customerOf,
  fakeApi,
  setViewportWidth,
  jsonResponse,
  problemResponse,
  renderRoute,
  ticketOf,
  type Recorded,
} from '../test/render';
import { SCOPE } from '../lib/scopes';
import { TicketPage } from './TicketPage';

interface Options {
  ticket?: Record<string, unknown>;
  patch?: (r: Recorded) => Response | undefined;
  path?: string;
  scopes?: readonly string[];
  customer?: () => Response;
  policies?: unknown[];
  messages?: unknown[];
}

function setup({
  ticket = ticketOf(1),
  patch,
  path = `/tickets/${TICKET_ID}`,
  scopes,
  customer = () => jsonResponse(customerOf()),
  policies = [],
  messages = [],
}: Options = {}) {
  let current = ticket;
  const { api, requests } = fakeApi((r) => {
    if (r.method === 'PATCH') {
      const custom = patch?.(r);
      if (custom) return custom;
      current = { ...current, ...(r.body as object), updatedAt: '2026-11-02T10:00:00Z' };
      return jsonResponse(current);
    }
    if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: messages });
    if (r.url.pathname.startsWith('/v1/customers/')) return customer();
    if (r.url.pathname === '/v1/sla-policies') return jsonResponse({ items: policies });
    if (r.url.pathname === '/v1/teams') return jsonResponse({ items: [] });
    return jsonResponse(current);
  });
  const view = renderRoute(<TicketPage />, '/tickets/:ticketId', path, api, undefined, scopes);
  return { requests, ...view };
}

const patches = (requests: Recorded[]) => requests.filter((r) => r.method === 'PATCH');
const loaded = () => screen.findByRole('heading', { level: 1, name: '#1 Subject 1' });

/** UD7: "Edit subject" is an item of the menu "More actions". */
async function editSubject() {
  await userEvent.click(screen.getByRole('button', { name: 'More actions' }));
  await userEvent.click(await screen.findByRole('menuitem', { name: 'Edit subject' }));
}

async function pick(button: string, option: string) {
  await userEvent.click(await screen.findByRole('button', { name: button }));
  await userEvent.click(await screen.findByRole('option', { name: option, hidden: true }));
}

describe('TicketPage', () => {
  // 47-U1
  it('47-U1 shows the record detail layout with the badges, and no "Label: value" line or "Save" button', async () => {
    setup();
    const h1 = await loaded();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(h1).toBeInTheDocument();
    const breadcrumb = screen.getByRole('navigation', { name: 'Breadcrumb' });
    expect(within(breadcrumb).getByRole('link', { name: 'Tickets' })).toHaveAttribute(
      'href',
      '/tickets',
    );
    expect(screen.getByRole('button', { name: /^Status: Open/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^Priority: High/ })).toBeInTheDocument();
    expect(screen.getByRole('complementary', { name: 'Details' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
    for (const line of ['Status:', 'Priority:', 'Channel:', 'Customer:', 'Created:', 'Changed:']) {
      expect(screen.queryByText(line, { exact: false })).toBeNull();
    }
  });

  // 47-U2
  it('47-U2 shows each value in one place', async () => {
    setup({ ticket: ticketOf(1, { assignment: assignmentOf() }) });
    await loaded();
    expect(screen.queryAllByText('Subject 1')).toHaveLength(0);
    expect(screen.getAllByText(/Subject 1/)).toHaveLength(1);
    // The options of the dropdown are not values of the ticket.
    const shown = screen.getAllByText('High').filter((el) => !el.closest('[role="listbox"]'));
    expect(shown).toHaveLength(1);
    const side = screen.getByRole('complementary', { name: 'Details' });
    expect(within(side).queryByText('Open')).toBeNull();
    expect(within(side).queryByText('High')).toBeNull();
  });

  // 47-U3
  it('47-U3 changes the status with the badge, sends only the status, and shows Undo', async () => {
    const { requests } = setup();
    await loaded();
    await pick('Status: Open. Change status', 'Pending');
    expect(await screen.findByText('Status changed')).toBeInTheDocument();
    expect(screen.getByText('The status is Pending.')).toBeInTheDocument();
    expect(patches(requests)).toHaveLength(1);
    expect(patches(requests)[0]?.body).toEqual({ status: 'pending' });
    expect(await screen.findByRole('button', { name: /^Status: Pending/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Undo' })).toBeInTheDocument();
  });

  // 47-U4
  it('47-U4 sends the old status again on Undo', async () => {
    const { requests } = setup();
    await loaded();
    await pick('Status: Open. Change status', 'Pending');
    await userEvent.click(await screen.findByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(patches(requests)).toHaveLength(2));
    expect(patches(requests)[1]?.body).toEqual({ status: 'open' });
    expect(await screen.findByRole('button', { name: /^Status: Open/ })).toBeInTheDocument();
  });

  // 47-R6
  it('47-R6 shows a notification when the Undo of a status change fails', async () => {
    let calls = 0;
    const { requests } = setup({
      patch: () => {
        calls += 1;
        return calls === 1 ? undefined : problemResponse(500, 'internal');
      },
    });
    await loaded();
    await pick('Status: Open. Change status', 'Pending');
    await userEvent.click(await screen.findByRole('button', { name: 'Undo' }));
    await waitFor(() => expect(patches(requests)).toHaveLength(2));
    expect(await screen.findByText('The action failed')).toBeInTheDocument();
  });

  // 47-U5
  it('47-U5 changes the status to closed with no confirmation dialog', async () => {
    const { requests } = setup();
    await loaded();
    await pick('Status: Open. Change status', 'Closed');
    expect(await screen.findByText('Status changed')).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(patches(requests)).toHaveLength(1);
    expect(patches(requests)[0]?.body).toEqual({ status: 'closed' });
    expect(screen.getByRole('button', { name: 'Undo' })).toBeInTheDocument();
  });

  // 47-U27
  it('47-U27 tells the user that Undo keeps the SLA timers stopped for resolved and closed, and not for pending', async () => {
    const sla = { resolution: { dueAt: '2026-12-30T10:00:00Z', breached: false, paused: false } };
    setup({ ticket: ticketOf(1, { sla }) });
    await loaded();
    await pick('Status: Open. Change status', 'Closed');
    expect(
      await screen.findByText(
        'The status is Closed. Undo changes only the status. The SLA timers stay stopped.',
      ),
    ).toBeInTheDocument();
  });

  it('47-U27 gives the SLA sentence for a change from pending to resolved', async () => {
    const sla = { resolution: { dueAt: '2026-12-30T10:00:00Z', breached: false, paused: false } };
    setup({ ticket: ticketOf(1, { sla, status: 'pending' }) });
    await loaded();
    await pick('Status: Pending. Change status', 'Resolved');
    expect(
      await screen.findByText(
        'The status is Resolved. Undo changes only the status. The SLA timers stay stopped.',
      ),
    ).toBeInTheDocument();
  });

  it('47-U27 gives the short message for pending on a ticket with an SLA', async () => {
    const sla = { resolution: { dueAt: '2026-12-30T10:00:00Z', breached: false, paused: false } };
    setup({ ticket: ticketOf(1, { sla }) });
    await loaded();
    await pick('Status: Open. Change status', 'Pending');
    expect(await screen.findByText('The status is Pending.')).toBeInTheDocument();
    expect(screen.queryByText(/SLA timers stay stopped/)).toBeNull();
  });

  // 47-U3
  it('47-U3 changes the priority and shows "Priority changed"', async () => {
    const { requests } = setup();
    await loaded();
    await pick('Priority: High. Change priority', 'Urgent');
    expect(await screen.findByText('Priority changed')).toBeInTheDocument();
    expect(screen.getByText('The priority is Urgent.')).toBeInTheDocument();
    expect(patches(requests)[0]?.body).toEqual({ priority: 'urgent' });
  });

  it('U6 shows the error below the badge for a failed status change and keeps the old value', async () => {
    setup({ patch: () => problemResponse(500, 'internal') });
    await loaded();
    await pick('Status: Open. Change status', 'Pending');
    expect(await screen.findByText('The change was not saved. Try again.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^Status: Open/ })).toBeInTheDocument();
  });

  // 47-U7
  it('47-U7 edits the subject, sends only the subject, and Cancel sends nothing', async () => {
    const { requests } = setup();
    await loaded();
    await editSubject();
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), ' more');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(patches(requests)).toHaveLength(0);
    expect(screen.getByRole('button', { name: 'More actions' })).toHaveFocus();
    await editSubject();
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), ' more');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Subject changed')).toBeInTheDocument();
    expect(patches(requests)).toHaveLength(1);
    expect(patches(requests)[0]?.body).toEqual({ subject: 'Subject 1 more' });
    expect(
      await screen.findByRole('heading', { level: 1, name: '#1 Subject 1 more' }),
    ).toBeInTheDocument();
  });

  // 47-U7
  it('47-U7 edits the description, and gives an error and no request for an empty text', async () => {
    const { requests } = setup();
    await loaded();
    await userEvent.click(screen.getByRole('button', { name: 'Edit description' }));
    const box = screen.getByRole('textbox', { name: 'Description' });
    await userEvent.clear(box);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The description cannot be removed.')).toBeInTheDocument();
    expect(patches(requests)).toHaveLength(0);
    await userEvent.type(box, 'New text');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Description changed')).toBeInTheDocument();
    expect(patches(requests)[0]?.body).toEqual({ description: 'New text' });
  });

  // 47-U7
  it('47-U7 closes the edit view with no request for an empty text of a ticket with no description', async () => {
    const { requests } = setup({ ticket: ticketOf(1, { description: undefined }) });
    await loaded();
    expect(screen.getByText('No description')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Edit description' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Description' })).toBeNull());
    expect(patches(requests)).toHaveLength(0);
  });

  // 47-U28
  it('47-U28 closes the subject edit with Escape and puts the focus on "More actions"', async () => {
    const { requests } = setup();
    await loaded();
    await editSubject();
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'x{Escape}');
    expect(screen.queryByRole('textbox', { name: 'Subject' })).toBeNull();
    expect(screen.getByRole('button', { name: 'More actions' })).toHaveFocus();
    expect(patches(requests)).toHaveLength(0);
  });

  // 47-U28
  it('47-U28 keeps the subject edit and the text after a failed save, with the error and aria-invalid', async () => {
    setup({
      patch: () =>
        problemResponse(422, 'validation_failed', {
          errors: [{ field: '/subject', code: 'x', message: 'The server rejects this subject.' }],
        }),
    });
    await loaded();
    await editSubject();
    const input = screen.getByRole('textbox', { name: 'Subject' });
    await userEvent.type(input, 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The server rejects this subject.')).toBeInTheDocument();
    expect(input).toHaveValue('Subject 1x');
    expect(input).toHaveAttribute('aria-invalid', 'true');
  });

  // 47-U28
  it('47-U28 shows the subject rule error with no request for an empty subject', async () => {
    const { requests } = setup();
    await loaded();
    await editSubject();
    await userEvent.clear(screen.getByRole('textbox', { name: 'Subject' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Enter a subject.')).toBeInTheDocument();
    expect(patches(requests)).toHaveLength(0);
  });

  // 47-U8
  it('47-U8 shows the read views and no control to a viewer, and has no axe violation', async () => {
    setup({ scopes: VIEWER_SCOPES });
    await loaded();
    await screen.findByText('carla@example.com');
    expect(screen.queryByRole('combobox')).toBeNull();
    expect(screen.queryByRole('button', { name: /^Edit / })).toBeNull();
    expect(screen.queryByRole('button', { name: /Change/ })).toBeNull();
    expect(screen.queryByRole('textbox', { name: 'Reply' })).toBeNull();
    // The badges are plain, with a hidden label for a screen reader.
    expect(screen.getByText('Open')).toBeInTheDocument();
    expect(screen.getByText('High')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });

  // 47-U21
  it('47-U21 shows the composer with "Send" and no menu to a user with the reply scope only', async () => {
    setup({ scopes: [SCOPE.ticketRead, SCOPE.ticketReply, SCOPE.customerRead] });
    await loaded();
    expect(await screen.findByRole('textbox', { name: 'Reply' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Send' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Send and set status' })).toBeNull();
    expect(screen.queryByRole('button', { name: /^Status:/ })).toBeNull();
    expect(screen.queryByRole('button', { name: 'More actions' })).toBeNull();
    expect(screen.queryByRole('combobox')).toBeNull();
  });

  // 47-U22
  it('47-U22 shows the closed text in place of the composer, and the status badge stays a button', async () => {
    setup({ ticket: ticketOf(1, { status: 'closed' }) });
    await loaded();
    expect(
      await screen.findByText('This ticket is closed. Change the status to reply.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Reply' })).toBeNull();
    expect(screen.getByRole('button', { name: /^Status: Closed/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Assign to me' })).toBeNull();
  });

  // 47-U22a
  it('47-U22a shows only "This ticket is closed." and a plain badge without the write scope', async () => {
    setup({
      ticket: ticketOf(1, { status: 'closed' }),
      scopes: [SCOPE.ticketRead, SCOPE.ticketReply, SCOPE.customerRead],
    });
    await loaded();
    expect(await screen.findByText('This ticket is closed.')).toBeInTheDocument();
    expect(screen.queryByText(/Change the status to reply/)).toBeNull();
    expect(screen.queryByRole('button', { name: /^Status:/ })).toBeNull();
  });

  // 47-U37
  it('47-U37 keeps the composer text through a change to closed and an Undo', async () => {
    setup();
    await loaded();
    await userEvent.click(await screen.findByRole('textbox', { name: 'Reply' }));
    await userEvent.paste('Draft text');
    await pick('Status: Open. Change status', 'Closed');
    await screen.findByText('This ticket is closed. Change the status to reply.');
    await userEvent.click(await screen.findByRole('button', { name: 'Undo' }));
    expect(await screen.findByRole('textbox', { name: 'Reply' })).toHaveValue('Draft text');
  });

  // 47-U25
  it('47-U25 shows one loading container with a name, and the breadcrumb and "Try again" after an error', async () => {
    const { api } = fakeApi(() => new Promise<Response>(() => {}));
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(screen.getAllByRole('status', { name: 'Loading the ticket' })).toHaveLength(1);
  });

  // U29
  it('U29 shows the triage card skeleton and the tab row skeleton at 375 px, and neither at 1280 px', () => {
    const pending = () => fakeApi(() => new Promise<Response>(() => {})).api;
    setViewportWidth(375);
    const small = renderRoute(
      <TicketPage />,
      '/tickets/:ticketId',
      `/tickets/${TICKET_ID}`,
      pending(),
    );
    const root = screen.getByRole('status', { name: 'Loading the ticket' });
    expect(root.querySelector('.mantine-Paper-root')).not.toBeNull();
    expect(root.querySelector('[class*="tabsLine"]')).not.toBeNull();
    small.unmount();
    setViewportWidth(1280);
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, pending());
    expect(
      screen
        .getByRole('status', { name: 'Loading the ticket' })
        .querySelector('[class*="tabsLine"]'),
    ).toBeNull();
  });

  // 47-U25
  it('47-U25 shows the breadcrumb "Tickets" and "Try again" for a 503, and the ticket after the click', async () => {
    let calls = 0;
    const { api } = fakeApi((r) => {
      if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      if (r.url.pathname === '/v1/sla-policies') return jsonResponse({ items: [] });
      calls += 1;
      return calls === 1 ? problemResponse(503, 'unavailable') : jsonResponse(ticketOf(1));
    });
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(await screen.findByText('Problem unavailable')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Tickets' })).toHaveAttribute('href', '/tickets');
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await loaded()).toBeInTheDocument();
  });

  // U6
  it('U6 shows the permission text and no "Try again" for a 403', async () => {
    const { api } = fakeApi(() => problemResponse(403, 'insufficient_scope'));
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  });

  // U6
  it('U6 shows the NotFoundPage text for a 404', async () => {
    const { api } = fakeApi(() => problemResponse(404, 'ticket_not_found'));
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(screen.getByText(/^The page that you want does not exist\./)).toBeInTheDocument();
  });

  // U11
  it('U11 shows the not found page for a route parameter that is not a UUID, with no request', async () => {
    const { requests } = setup({ path: '/tickets/not-a-uuid' });
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(requests).toHaveLength(0);
  });

  // 47-U26
  it('47-U26 shows the status and priority texts with a capital letter', async () => {
    setup({ ticket: ticketOf(1, { priority: 'low' }) });
    await loaded();
    expect(screen.getAllByText('Open').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Low').length).toBeGreaterThan(0);
    expect(screen.queryByText('open')).toBeNull();
  });

  // 47-U30
  it.each([
    ['email', 'Email'],
    ['web', 'Web form'],
    ['api', 'API'],
  ])('47-U30 shows the channel %s as text, and the times in the details', async (channel, text) => {
    setup({ ticket: ticketOf(1, { channel }) });
    await loaded();
    const side = screen.getByRole('complementary', { name: 'Details' });
    expect(within(side).getByText(text)).toBeInTheDocument();
    expect(side.querySelectorAll('time')).toHaveLength(2);
    expect(side).toHaveTextContent('Created');
    expect(side).toHaveTextContent('Changed');
  });

  // 47-U31
  it('47-U31 shows the customer name link and the email with the read scope', async () => {
    setup();
    await loaded();
    expect(await screen.findByRole('link', { name: 'Carla Customer' })).toHaveAttribute(
      'href',
      `/customers/${CUSTOMER_ID}`,
    );
    expect(screen.getByText('carla@example.com')).toBeInTheDocument();
  });

  // R15
  it('R15 the customer link is underlined, so it differs from the email line without color', async () => {
    setup();
    await loaded();
    const link = await screen.findByRole('link', { name: 'Carla Customer' });
    expect(link).toHaveAttribute('data-underline', 'always');
  });

  // 47-U31
  it('47-U31 loads no customer and shows the permission text without customer:read', async () => {
    const { requests } = setup({ scopes: [SCOPE.ticketRead] });
    await loaded();
    expect(screen.getByText('You do not have permission to see the customer.')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /Customer/ })).toBeNull();
    expect(requests.some((r) => r.url.pathname.startsWith('/v1/customers/'))).toBe(false);
  });

  // 47-U31
  it('47-U31 shows a load error with "Try again" when the customer request fails', async () => {
    let fail = true;
    setup({
      customer: () => (fail ? problemResponse(500, 'internal') : jsonResponse(customerOf())),
    });
    await loaded();
    expect(await screen.findByText('The customer data did not load.')).toBeInTheDocument();
    fail = false;
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('link', { name: 'Carla Customer' })).toBeInTheDocument();
  });

  // 47-U31
  it('47-U31 shows only the text label "Customer" on a customer message with no customer data', async () => {
    setup({
      scopes: [SCOPE.ticketRead],
      messages: [
        {
          id: '0190f0e0-0000-7000-8000-000000000101',
          ticketId: TICKET_ID,
          kind: 'customer_email',
          senderVerified: true,
          text: 'I need help',
          textTruncated: false,
          attachments: [],
          createdAt: '2026-11-01T10:00:00Z',
        },
      ],
    });
    await loaded();
    const item = await screen.findByRole('listitem');
    expect(item).toHaveTextContent('Customer');
    expect(item.querySelector('.mantine-Avatar-root')).toBeNull();
  });

  // 47-U13
  it('47-U13 shows the timers in the side panel with the progress of the policy total', async () => {
    const due = new Date(Date.now() + 31 * 60_000).toISOString();
    setup({
      ticket: ticketOf(1, {
        sla: { firstResponse: { dueAt: due, breached: false, paused: false } },
      }),
      policies: [
        {
          priority: 'high',
          firstResponseMinutes: 240,
          resolutionMinutes: 1440,
          updatedAt: '2026-11-01T10:00:00Z',
        },
      ],
    });
    await loaded();
    const side = screen.getByRole('complementary', { name: 'Details' });
    expect(await within(side).findByText('Due in 30 minutes')).toBeInTheDocument();
    expect(within(side).getByText('No target')).toBeInTheDocument();
    expect(within(side).getAllByRole('progressbar')).toHaveLength(1);
  });

  it('47-U13 shows one "No SLA" text for a ticket with no SLA', async () => {
    setup();
    await loaded();
    const side = screen.getByRole('complementary', { name: 'Details' });
    expect(within(side).getByText('No SLA')).toBeInTheDocument();
    expect(within(side).queryByText('First response')).toBeNull();
  });

  // 47-U39
  it('47-U39 keeps the loaded messages and shows "Try again" when the next messages fail', async () => {
    const { api } = fakeApi((r) => {
      if (r.url.pathname.endsWith('/messages')) {
        return r.url.searchParams.get('pageToken')
          ? problemResponse(500, 'internal')
          : jsonResponse({
              items: [
                {
                  id: '0190f0e0-0000-7000-8000-000000000101',
                  ticketId: TICKET_ID,
                  kind: 'customer_email',
                  senderVerified: true,
                  text: 'I need help',
                  textTruncated: false,
                  attachments: [],
                  createdAt: '2026-11-01T10:00:00Z',
                },
              ],
              nextPageToken: 'next',
            });
      }
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      if (r.url.pathname === '/v1/sla-policies') return jsonResponse({ items: [] });
      return jsonResponse(ticketOf(1));
    });
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    await userEvent.click(await screen.findByRole('button', { name: 'Load more' }));
    expect(await screen.findByText('Problem internal')).toBeInTheDocument();
    expect(screen.getByText('I need help')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  // 47-U19
  it('47-U19 has no axe violation with the admin scopes, also with an open edit view and an error', async () => {
    setup({ scopes: ADMIN_SCOPES });
    await loaded();
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(await axeCheck()).toHaveNoViolations();
    await editSubject();
    await userEvent.clear(screen.getByRole('textbox', { name: 'Subject' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Enter a subject.')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('TicketPage description', () => {
  // 47-U29
  it('47-U29 shows a long description in a Spoiler with "Show all", and the "Edit description" button in both states', async () => {
    // jsdom has no layout. The stub gives the `Spoiler` a content height of 400 px.
    const original = window.ResizeObserver;
    class Tall {
      constructor(private callback: ResizeObserverCallback) {}
      observe(target: Element) {
        const rect = { width: 300, height: 400 } as DOMRectReadOnly;
        const box = [{ inlineSize: 300, blockSize: 400 }];
        this.callback(
          [
            {
              target,
              contentRect: rect,
              borderBoxSize: box,
              contentBoxSize: box,
              devicePixelContentBoxSize: box,
            },
          ] as unknown as ResizeObserverEntry[],
          this as unknown as ResizeObserver,
        );
      }
      unobserve() {}
      disconnect() {}
    }
    window.ResizeObserver = Tall as unknown as typeof ResizeObserver;
    try {
      setup({
        ticket: ticketOf(1, {
          description: Array.from({ length: 10 }, (_, i) => `Line ${i}`).join('\n'),
        }),
      });
      await loaded();
      const show = await screen.findByRole('button', { name: 'Show all' });
      expect(screen.getByRole('button', { name: 'Edit description' })).toBeInTheDocument();
      await userEvent.click(show);
      expect(await screen.findByRole('button', { name: 'Show less' })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Edit description' })).toBeInTheDocument();
    } finally {
      window.ResizeObserver = original;
    }
  });
});

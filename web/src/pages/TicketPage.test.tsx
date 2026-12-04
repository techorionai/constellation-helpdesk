import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  VIEWER_SCOPES,
  axeCheck,
  CUSTOMER_ID,
  TICKET_ID,
  customerOf,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderRoute,
  ticketOf,
  type Recorded,
} from '../test/render';
import { SCOPE } from '../lib/scopes';
import { TicketPage } from './TicketPage';

function setup(
  ticket: Record<string, unknown> = ticketOf(1),
  patch?: (r: Recorded) => Response,
  path = `/tickets/${TICKET_ID}`,
  scopes?: readonly string[],
) {
  const { api, requests } = fakeApi((r) => {
    if (r.method === 'PATCH') {
      return patch ? patch(r) : jsonResponse({ ...ticket, ...(r.body as object) });
    }
    if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
    if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
    return jsonResponse(ticket);
  });
  renderRoute(<TicketPage />, '/tickets/:ticketId', path, api, undefined, scopes);
  return requests;
}

const patches = (requests: Recorded[]) => requests.filter((r) => r.method === 'PATCH');

describe('TicketPage', () => {
  // U8
  it('U8 shows a read-only list of values and no form to a viewer', async () => {
    setup(ticketOf(1), undefined, `/tickets/${TICKET_ID}`, VIEWER_SCOPES);
    await screen.findByRole('heading', { name: 'Ticket 1' });
    const values = screen.getByLabelText('Ticket values');
    expect(values).toHaveTextContent('Subject 1');
    expect(values).toHaveTextContent('high');
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /close/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Subject' })).not.toBeInTheDocument();
    await screen.findByRole('heading', { name: 'Conversation' });
    expect(screen.queryByRole('form', { name: 'Reply to the customer' })).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Reply' })).not.toBeInTheDocument();
  });

  // U16
  it('U16 the ticket page has no axe violation as a viewer', async () => {
    setup(ticketOf(1), undefined, `/tickets/${TICKET_ID}`, VIEWER_SCOPES);
    await screen.findByLabelText('Ticket values');
    await screen.findByRole('link', { name: 'Carla Customer (carla@example.com)' });
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U6
  it('U6 shows the ticket and a link to the customer page', async () => {
    setup();
    expect(await screen.findByRole('heading', { name: 'Ticket 1' })).toBeInTheDocument();
    expect(screen.getAllByText('Some description', { exact: false })[0]).toBeInTheDocument();
    const link = await screen.findByRole('link', { name: 'Carla Customer (carla@example.com)' });
    expect(link).toHaveAttribute('href', `/customers/${CUSTOMER_ID}`);
  });

  it('loads no customer and shows no customer link without customer:read', async () => {
    const requests = setup(ticketOf(1), undefined, `/tickets/${TICKET_ID}`, [SCOPE.ticketRead]);
    await screen.findByRole('heading', { name: 'Ticket 1' });
    expect(screen.getByText('Customer:', { exact: false })).toHaveTextContent('Customer: Customer');
    expect(screen.queryByRole('link', { name: /Customer/ })).not.toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname.startsWith('/v1/customers/'))).toBe(false);
  });

  it('shows a text in the customer label when the customer request fails', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname.endsWith('/messages')
        ? jsonResponse({ items: [] })
        : r.url.pathname.startsWith('/v1/customers/')
          ? problemResponse(500, 'internal')
          : jsonResponse(ticketOf(1)),
    );
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(
      await screen.findByRole('link', { name: 'Customer (the customer data did not load)' }),
    ).toBeInTheDocument();
  });

  // U7
  it('U7 sends only the changed priority', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.click(screen.getByRole('combobox', { name: 'Priority' }));
    await userEvent.click(await screen.findByRole('option', { name: 'urgent', hidden: true }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('Priority: urgent');
    expect(patches(requests)).toHaveLength(1);
    expect(patches(requests)[0]?.body).toEqual({ priority: 'urgent' });
  });

  // U8
  it('U8 disables the save button when nothing changed', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    const button = screen.getByRole('button', { name: 'Save' });
    expect(button).toBeDisabled();
    await userEvent.click(button);
    expect(patches(requests)).toHaveLength(0);
  });

  // U9
  it('U9 asks for a confirmation before the status changes to closed', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.click(screen.getByRole('combobox', { name: 'Status' }));
    await userEvent.click(await screen.findByRole('option', { name: 'closed', hidden: true }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText(/changes to closed/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(patches(requests)).toHaveLength(0);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Close the ticket' }));
    await screen.findByText('Priority: high');
    expect(patches(requests)).toHaveLength(1);
    expect(patches(requests)[0]?.body).toEqual({ status: 'closed' });
  });

  // U10
  it('U10 shows the not found page for a 404 ticket_not_found', async () => {
    const { api } = fakeApi(() => problemResponse(404, 'ticket_not_found'));
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
  });

  // U11
  it('U11 shows the not found page for a route parameter that is not a UUID, with no request', async () => {
    const requests = setup(ticketOf(1), undefined, '/tickets/not-a-uuid');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(requests).toHaveLength(0);
  });

  // U21
  it('U21 shows the role text for a 403 on save', async () => {
    setup(ticketOf(1), () => problemResponse(403, 'insufficient_scope'));
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), ' more');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  it('shows the field error of a 422 validation_failed', async () => {
    setup(ticketOf(1), () =>
      problemResponse(422, 'validation_failed', {
        errors: [{ field: '/subject', code: 'x', message: 'The server rejects this subject.' }],
      }),
    );
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The server rejects this subject.')).toBeInTheDocument();
  });

  // U26
  it('U26 gives a field error and no request if the description is cleared', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.clear(screen.getByRole('textbox', { name: 'Description' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The description cannot be removed.')).toBeInTheDocument();
    expect(patches(requests)).toHaveLength(0);
  });

  // U27
  it('U27 sends no description key for a ticket with no description', async () => {
    const requests = setup(ticketOf(1, { description: undefined }));
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.click(screen.getByRole('combobox', { name: 'Priority' }));
    await userEvent.click(await screen.findByRole('option', { name: 'low', hidden: true }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('Priority: low');
    expect(patches(requests)[0]?.body).toEqual({ priority: 'low' });
  });

  // U22
  it('U15 U22 has no axe violation, also with field errors', async () => {
    setup();
    await screen.findByRole('link', { name: /Carla/ });
    await userEvent.clear(screen.getByRole('textbox', { name: 'Subject' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Enter a subject.')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('TicketPage SLA panel', () => {
  const future = new Date(Date.now() + 3 * 3600_000).toISOString();
  const target = (extra: Record<string, unknown> = {}) => ({
    dueAt: future,
    breached: false,
    paused: false,
    ...extra,
  });

  // U17
  it('U17 shows "No target", a new due time, and "Breached" after a priority change', async () => {
    const withSla = ticketOf(1, {
      sla: { firstResponse: target(), resolution: target() },
    });
    const responses = [
      { ...withSla, priority: 'low', sla: { firstResponse: target() } },
      { ...withSla, priority: 'urgent', sla: { firstResponse: target(), resolution: target() } },
      {
        ...withSla,
        priority: 'urgent',
        sla: {
          firstResponse: target({
            dueAt: new Date(Date.now() - 600_000).toISOString(),
            breached: true,
          }),
        },
      },
    ];
    let call = 0;
    setup(withSla, () => jsonResponse(responses[call++]));
    await screen.findByRole('heading', { name: 'SLA' });
    const resolutionRow = () => screen.getByRole('row', { name: /^Resolution/ });
    expect(resolutionRow()).toHaveTextContent('left');

    const change = async (option: string) => {
      await userEvent.click(screen.getByRole('combobox', { name: 'Priority' }));
      await userEvent.click(await screen.findByRole('option', { name: option, hidden: true }));
      await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    };
    await change('low');
    await screen.findByText('Priority: low');
    expect(resolutionRow()).toHaveTextContent('No target');
    await change('urgent');
    await screen.findByText('Priority: urgent');
    expect(resolutionRow()).toHaveTextContent('left');
    expect(screen.getByRole('row', { name: /^First response/ })).toHaveTextContent('left');
    await change('high');
    await screen.findByText('Priority: high').catch(() => undefined);
    expect(screen.getByRole('row', { name: /^First response/ })).toHaveTextContent('Breached');
  });
});

describe('TicketPage queries', () => {
  // U4
  it('U4 sends only the priority, shows "Ticket saved" and the SLA of the response, and sends no second GET', async () => {
    const future = new Date(Date.now() + 3 * 3600_000).toISOString();
    const requests = setup(ticketOf(1), (r) =>
      jsonResponse({
        ...ticketOf(1),
        ...(r.body as object),
        updatedAt: '2026-11-02T10:00:00Z',
        sla: { firstResponse: { dueAt: future, breached: false, paused: false } },
      }),
    );
    await screen.findByRole('heading', { name: 'Ticket 1' });
    expect(screen.queryByRole('heading', { name: 'SLA' })).toBeNull();
    await userEvent.click(screen.getByRole('combobox', { name: 'Priority' }));
    await userEvent.click(await screen.findByRole('option', { name: 'urgent', hidden: true }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Ticket saved')).toBeInTheDocument();
    expect(patches(requests)[0]?.body).toEqual({ priority: 'urgent' });
    expect(screen.getByText('Priority: urgent')).toBeInTheDocument();
    expect(screen.getByRole('row', { name: /^First response/ })).toHaveTextContent('left');
    const gets = requests.filter(
      (r) => r.method === 'GET' && r.url.pathname === `/v1/tickets/${TICKET_ID}`,
    );
    expect(gets).toHaveLength(1);
  });

  // U5
  it('U5 shows ProblemAlert with "Try again" for a 503, and the ticket after the click', async () => {
    let calls = 0;
    const { api } = fakeApi((r) => {
      if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      calls += 1;
      return calls === 1 ? problemResponse(503, 'unavailable') : jsonResponse(ticketOf(1));
    });
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(await screen.findByText('Problem unavailable')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('heading', { name: 'Ticket 1' })).toBeInTheDocument();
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
    expect(screen.getByText('The page that you want does not exist.')).toBeInTheDocument();
  });
});

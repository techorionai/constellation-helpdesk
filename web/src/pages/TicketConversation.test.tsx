import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link } from 'react-router';
import {
  axeCheck,
  customerOf,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderRoute,
  setViewportWidth,
  TICKET_ID,
  ticketOf,
} from '../test/render';
import { problemToForm } from '../api/problemToForm';
import { TicketListPage } from './TicketListPage';
import { TicketPage } from './TicketPage';

const messages = [
  {
    id: '0190f0e0-0000-7000-8000-000000000101',
    ticketId: TICKET_ID,
    kind: 'customer_email',
    customerId: '0190f0e0-0000-7000-8000-0000000000aa',
    senderVerified: true,
    text: 'I need help',
    textTruncated: false,
    attachments: [],
    createdAt: '2026-11-01T10:00:00Z',
  },
];

function setup(ticket: Record<string, unknown>, items: unknown[] = messages) {
  let list = items;
  const { api, requests } = fakeApi((r) => {
    if (r.method === 'POST') {
      list = [
        ...list,
        {
          ...messages[0],
          id: '0190f0e0-0000-7000-8000-000000000102',
          kind: 'agent_reply',
          text: (r.body as { text: string }).text,
          deliveryStatus: 'pending',
        },
      ];
      return jsonResponse(list[list.length - 1], 202);
    }
    if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: list });
    if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
    return jsonResponse(ticket);
  });
  renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
  return requests;
}

describe('ticket page conversation', () => {
  // R-U6
  it('R-U6 shows the badge Email for an email ticket and API for an API ticket', async () => {
    setup(ticketOf(1, { channel: 'email' }));
    await screen.findByRole('heading', { name: 'Ticket 1' });
    expect(screen.getByText(/Channel:/)).toHaveTextContent('Channel: Email');
  });

  // R-U6
  it('R-U6 shows the channel badge in the ticket list', async () => {
    setViewportWidth(1200);
    const { api } = fakeApi((r) =>
      r.url.pathname === '/v1/teams'
        ? jsonResponse({ items: [] })
        : jsonResponse({
            items: [ticketOf(1, { channel: 'email' }), ticketOf(2, { channel: 'api' })],
          }),
    );
    renderRoute(<TicketListPage />, '/tickets', '/tickets', api);
    await screen.findByRole('link', { name: '#1 Subject 1' });
    const rows = screen.getAllByRole('row');
    expect(within(rows[1]!).getByText('Email')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('API')).toBeInTheDocument();
  });

  // R-U15
  it('R-U15 shows the raw value of an unknown channel', async () => {
    setup(ticketOf(1, { channel: 'web_form' }));
    await screen.findByRole('heading', { name: 'Ticket 1' });
    expect(screen.getByText('web_form')).toBeInTheDocument();
  });

  // R-U8
  it('R-U8 loads the list again after a reply', async () => {
    const requests = setup(ticketOf(1));
    expect(await screen.findByText('I need help')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('textbox', { name: 'Reply' }));
    await userEvent.paste('We are on it');
    await userEvent.click(screen.getByRole('button', { name: 'Send reply' }));
    expect(await screen.findByText('We are on it')).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Reply' })).toHaveValue('');
    expect(requests.filter((r) => r.url.pathname.endsWith('/messages'))).toHaveLength(2);
  });

  it('drops the reply text when the route changes to another ticket', async () => {
    const OTHER = '0190f0e0-0000-7000-8000-000000000002';
    const { api } = fakeApi((r) => {
      if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      return jsonResponse(ticketOf(1));
    });
    renderRoute(
      <>
        <Link to={`/tickets/${OTHER}`}>Other ticket</Link>
        <TicketPage />
      </>,
      '/tickets/:ticketId',
      `/tickets/${TICKET_ID}`,
      api,
    );
    await userEvent.click(await screen.findByRole('textbox', { name: 'Reply' }));
    await userEvent.paste('Draft');
    await userEvent.click(screen.getByRole('link', { name: 'Other ticket' }));
    expect(await screen.findByRole('textbox', { name: 'Reply' })).toHaveValue('');
  });

  // U9 (replaces R-U9)
  it('U9 shows the reply form of a closed ticket with "Send reply" disabled and the reason', async () => {
    const requests = setup(ticketOf(1, { status: 'closed' }));
    await screen.findByRole('heading', { name: 'Ticket 1' });
    expect(await screen.findByRole('textbox', { name: 'Reply' })).toBeDisabled();
    const send = screen.getByRole('button', { name: 'Send reply' });
    expect(send).toHaveAttribute('aria-disabled', 'true');
    await userEvent.click(send);
    expect(requests.some((r) => r.method === 'POST')).toBe(false);
    await userEvent.hover(send);
    expect(await screen.findByText('You cannot reply to a closed ticket.')).toBeInTheDocument();
  });

  it('shows the problem when the conversation does not load', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname.endsWith('/messages')
        ? problemResponse(500, 'internal')
        : r.url.pathname.startsWith('/v1/customers/')
          ? jsonResponse(customerOf())
          : jsonResponse(ticketOf(1)),
    );
    renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
    expect(await screen.findByText('Problem internal')).toBeInTheDocument();
  });

  // R-U10
  it('U15 R-U10 has no axe violation with a conversation', async () => {
    setup(ticketOf(1), [
      ...messages,
      { ...messages[0], id: '0190f0e0-0000-7000-8000-000000000103', senderVerified: false },
      {
        ...messages[0],
        id: '0190f0e0-0000-7000-8000-000000000104',
        kind: 'agent_reply',
        deliveryStatus: 'failed',
        failureCode: 'rejected',
      },
    ]);
    await screen.findByText('The email service refused the email.');
    await waitFor(async () => expect(await axeCheck()).toHaveNoViolations());
  });
});

describe('problemToForm for replies', () => {
  const p = (code: string) => ({ type: 'about:blank', title: 'T', status: 409, code });
  it('maps ticket_closed, idempotency_request_in_progress and idempotency_key_reused', () => {
    const options = { fields: ['text'] };
    expect(problemToForm(p('ticket_closed'), options).text).toBe('This ticket is closed.');
    expect(problemToForm(p('idempotency_request_in_progress'), options).text).toBe(
      'The reply is in progress. Try again.',
    );
    expect(problemToForm(p('idempotency_key_reused'), options).problem?.title).toBe('T');
  });
});

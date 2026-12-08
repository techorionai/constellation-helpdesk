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
  it('R-U6 shows the channel in the details text and no channel badge on the ticket page', async () => {
    setup(ticketOf(1, { channel: 'email' }));
    await screen.findByRole('heading', { level: 1, name: '#1 Subject 1' });
    expect(screen.getByRole('complementary', { name: 'Ticket details' })).toHaveTextContent(
      'by email',
    );
    expect(screen.queryByText('Email')).toBeNull();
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
    await screen.findByRole('table', { name: 'Tickets' });
    const rows = within(screen.getByRole('table', { name: 'Tickets' })).getAllByRole('row');
    expect(within(rows[1]!).getByText('Email')).toBeInTheDocument();
    expect(within(rows[2]!).getByText('API')).toBeInTheDocument();
  });

  // R-U15
  it('R-U15 shows no channel words for an unknown channel and no error', async () => {
    setup(ticketOf(1, { channel: 'web_form' }));
    await screen.findByRole('heading', { level: 1, name: '#1 Subject 1' });
    expect(screen.getByRole('complementary', { name: 'Ticket details' })).toHaveTextContent(
      /Created .*\. Changed /,
    );
  });

  // R-U8
  it('R-U8 loads the list again after a reply', async () => {
    const requests = setup(ticketOf(1));
    expect(await screen.findByText('I need help')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('textbox', { name: 'Reply' }));
    await userEvent.paste('We are on it');
    await userEvent.click(screen.getByRole('button', { name: 'Send' }));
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
    // The guard asks, because the composer has a text (47-U18).
    await userEvent.click(await screen.findByRole('button', { name: 'Leave page' }));
    await waitFor(() => expect(screen.getByRole('textbox', { name: 'Reply' })).toHaveValue(''));
  });

  // 47-U22
  it('47-U22 shows the closed text in place of the reply form of a closed ticket', async () => {
    const requests = setup(ticketOf(1, { status: 'closed' }));
    await screen.findByRole('heading', { level: 1, name: '#1 Subject 1' });
    expect(
      await screen.findByText('This ticket is closed. Change the status to reply.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Reply' })).toBeNull();
    expect(requests.some((r) => r.method === 'POST')).toBe(false);
  });

  // 47-U9
  it('47-U9 shows the customer message with the customer name and a text label, and the reply with a label', async () => {
    setup(ticketOf(1), [
      ...messages,
      {
        ...messages[0],
        id: '0190f0e0-0000-7000-8000-000000000105',
        kind: 'agent_reply',
        authorId: '0190f0e0-0000-7000-8000-00000000a001',
        authorType: 'user',
        deliveryStatus: 'sent',
      },
    ]);
    const items = await screen.findAllByRole('listitem');
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent('Carla Customer');
    expect(items[0]).toHaveTextContent('Customer');
    expect(items[1]).toHaveTextContent('Reply');
    expect(items[1]).toHaveTextContent('User 0190f0e0');
    expect(items[0]!.className).not.toBe(items[1]!.className);
    // Only the delivery state is a badge. The authors are person labels.
    expect(items[0]!.querySelectorAll('.mantine-Badge-root')).toHaveLength(0);
    expect(items[1]!.querySelectorAll('.mantine-Badge-root')).toHaveLength(1);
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

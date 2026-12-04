import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  axeCheck,
  CUSTOMER_ID,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderRoute,
  ticketOf,
} from '../test/render';
import { TicketListPage } from './TicketListPage';

function setup(path: string, handler?: Parameters<typeof fakeApi>[0]) {
  const { api, requests } = fakeApi(
    handler ??
      ((r) =>
        r.url.searchParams.get('pageToken')
          ? jsonResponse({ items: [ticketOf(3)] })
          : jsonResponse({ items: [ticketOf(1), ticketOf(2)], nextPageToken: 'tok-2' })),
  );
  renderRoute(<TicketListPage />, '/tickets', path, api);
  return requests;
}

describe('TicketListPage', () => {
  it('shows the rows with links and a Next page button that sends the page token', async () => {
    const requests = setup('/tickets');
    expect(await screen.findByText('Subject 1')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Subject 2' })).toHaveAttribute(
      'href',
      `/tickets/${ticketOf(2).id}`,
    );
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      '/tickets/new',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByText('Subject 3')).toBeInTheDocument();
    expect(requests.at(-1)?.url.searchParams.get('pageToken')).toBe('tok-2');
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('50');
  });

  // U4
  it('U4 sets the status filter in the URL and clears the page token', async () => {
    const requests = setup('/tickets?pageToken=tok-2');
    expect(await screen.findByText('Subject 3')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('combobox', { name: 'Status' }));
    await userEvent.click(await screen.findByRole('option', { name: 'pending', hidden: true }));
    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('status=pending'));
    expect(screen.getByTestId('where')).not.toHaveTextContent('pageToken');
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('status')).toBe('pending'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
  });

  // U5
  it('U5 reads the filters from the URL', async () => {
    const requests = setup(`/tickets?customerId=${CUSTOMER_ID}&priority=high`);
    expect(await screen.findByText('Subject 1')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get('customerId')).toBe(CUSTOMER_ID);
    expect(requests[0]?.url.searchParams.get('priority')).toBe('high');
    expect(screen.getByRole('combobox', { name: 'Priority' })).toHaveValue('high');
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      `/tickets/new?customerId=${CUSTOMER_ID}`,
    );
  });

  // U28
  it('U28 ignores a customerId that is not a UUID', async () => {
    const requests = setup('/tickets?customerId=not-a-uuid');
    expect(await screen.findByText('Subject 1')).toBeInTheDocument();
    expect(requests.every((r) => !r.url.searchParams.has('customerId'))).toBe(true);
  });

  // U19
  it('U19 shows the empty state with an h2 title', async () => {
    setup('/tickets', () => jsonResponse({ items: [] }));
    expect(
      await screen.findByRole('heading', { name: 'No tickets', level: 2 }),
    ).toBeInTheDocument();
  });

  it('shows the empty state text of a filter', async () => {
    setup('/tickets?status=closed', () => jsonResponse({ items: [] }));
    expect(
      await screen.findByRole('heading', { name: 'No tickets match this filter.', level: 2 }),
    ).toBeInTheDocument();
  });

  // U14
  it('U14 shows each time in a time element with the absolute time in a tooltip', async () => {
    setup('/tickets');
    await screen.findByText('Subject 1');
    const times = document.querySelectorAll('table time');
    expect(times).toHaveLength(2);
    const time = times[0]!;
    expect(time).toHaveAttribute('dateTime', '2026-11-01T10:00:00Z');
    expect(time.textContent).toMatch(/ago$/);
    await userEvent.hover(time);
    expect(await screen.findByText('1 Nov 2026, 10:00')).toBeInTheDocument();
  });

  // U21
  it('U21 shows the permission text for a 403 insufficient_scope', async () => {
    setup('/tickets', () =>
      problemResponse(403, 'insufficient_scope', { missingScopes: ['helpdesk:ticket:read'] }),
    );
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  it('shows the problem alert for a 500', async () => {
    setup('/tickets', () => problemResponse(500, 'internal_error'));
    expect(await screen.findByText('Problem internal_error')).toBeInTheDocument();
  });

  // U22
  it('U15 U22 has no axe violation', async () => {
    setup('/tickets');
    await screen.findByText('Subject 1');
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('TicketListPage SLA', () => {
  // U5
  it('U5 sends no slaBreached for "all", and true or false for the other values', async () => {
    const requests = setup('/tickets?pageToken=tok-2');
    expect(await screen.findByText('Subject 3')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.has('slaBreached')).toBe(false);
    await userEvent.click(screen.getByRole('combobox', { name: 'SLA breached' }));
    await userEvent.click(await screen.findByRole('option', { name: 'Breached', hidden: true }));
    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('slaBreached=true'));
    expect(screen.getByTestId('where')).not.toHaveTextContent('pageToken');
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('slaBreached')).toBe('true'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
    await userEvent.click(screen.getByRole('combobox', { name: 'SLA breached' }));
    await userEvent.click(
      await screen.findByRole('option', { name: 'Not breached', hidden: true }),
    );
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('slaBreached')).toBe('false'));
    expect(screen.getByTestId('where')).toHaveTextContent('slaBreached=false');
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
    expect(await screen.findByText('Subject 1')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get('slaBreached')).toBe('true');
    expect(screen.getByRole('combobox', { name: 'SLA breached' })).toHaveValue('Breached');
    expect(within(screen.getByRole('table')).getByText('Breached')).toBeInTheDocument();
  });
});

import { describe, expect, it } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'vitest-axe';
import { createApi } from '../api/client';
import { jsonResponse, renderWithTheme } from '../test/render';
import { TicketListPage } from './TicketListPage';

function ticket(n: number) {
  return {
    id: `0190f0e0-0000-7000-8000-00000000000${n}`,
    number: n,
    subject: `Subject ${n}`,
    status: 'open',
    priority: 'high',
    customerId: '0190f0e0-0000-7000-8000-0000000000aa',
    createdAt: '2026-11-01T10:00:00Z',
    updatedAt: '2026-11-01T10:00:00Z',
  };
}

function apiFor(handler: (url: URL) => Response) {
  const requests: URL[] = [];
  const fake: typeof fetch = async (input) => {
    const url = new URL(input instanceof Request ? input.url : String(input));
    requests.push(url);
    return handler(url);
  };
  return { api: createApi(fake), requests };
}

describe('TicketListPage', () => {
  // U19
  it('U19 shows the rows and a Next page button that sends the page token', async () => {
    const { api, requests } = apiFor((url) =>
      url.searchParams.get('pageToken')
        ? jsonResponse({ items: [ticket(3)] })
        : jsonResponse({ items: [ticket(1), ticket(2)], nextPageToken: 'tok-2' }),
    );
    renderWithTheme(<TicketListPage api={api} />);
    expect(await screen.findByText('Subject 1')).toBeInTheDocument();
    expect(screen.getByText('Subject 2')).toBeInTheDocument();
    expect(screen.getAllByText('open')).toHaveLength(2);
    expect(screen.getAllByText('high')).toHaveLength(2);
    expect(screen.getAllByRole('row')).toHaveLength(3);
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByText('Subject 3')).toBeInTheDocument();
    expect(requests.at(-1)?.searchParams.get('pageToken')).toBe('tok-2');
    expect(requests[0]?.searchParams.get('pageSize')).toBe('50');
    expect(screen.queryByRole('button', { name: 'Next page' })).not.toBeInTheDocument();
  });

  // U20
  it('U20 shows the empty state', async () => {
    const { api } = apiFor(() => jsonResponse({ items: [] }));
    renderWithTheme(<TicketListPage api={api} />);
    expect(await screen.findByRole('heading', { name: 'No tickets' })).toBeInTheDocument();
  });

  // U21
  it('U21 shows the role text for a 403 insufficient_scope', async () => {
    const { api } = apiFor(() =>
      jsonResponse(
        {
          type: 'about:blank',
          title: 'Forbidden',
          status: 403,
          code: 'insufficient_scope',
          missingScopes: ['helpdesk:ticket:read'],
        },
        403,
        'application/problem+json',
      ),
    );
    renderWithTheme(<TicketListPage api={api} />);
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  it('U21 shows the problem alert for a 500', async () => {
    const { api } = apiFor(() =>
      jsonResponse(
        { type: 'about:blank', title: 'Server broke', status: 500, code: 'internal' },
        500,
        'application/problem+json',
      ),
    );
    renderWithTheme(<TicketListPage api={api} />);
    expect(await screen.findByText('Server broke')).toBeInTheDocument();
  });

  // U22
  it('U22 has no axe violation', async () => {
    const { api } = apiFor(() => jsonResponse({ items: [ticket(1)], nextPageToken: 'x' }));
    const { container } = renderWithTheme(<TicketListPage api={api} />);
    await waitFor(() => expect(screen.getByText('Subject 1')).toBeInTheDocument());
    expect(await axe(container)).toHaveNoViolations();
  });
});

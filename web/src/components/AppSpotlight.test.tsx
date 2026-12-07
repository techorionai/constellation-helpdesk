import { describe, expect, it } from 'vitest';
import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { spotlight } from '@mantine/spotlight';
import { Route, Routes, useLocation } from 'react-router';
import {
  ADMIN_SCOPES,
  CUSTOMER_ID,
  TICKET_ID,
  VIEWER_SCOPES,
  axeCheck,
  customerOf,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderApp,
  testQueryClient,
  ticketOf,
  type Recorded,
} from '../test/render';
import { SCOPE } from '../lib/scopes';
import { AppSpotlight } from './AppSpotlight';

function Where() {
  const location = useLocation();
  return <output data-testid="where">{location.pathname}</output>;
}

function setup(
  handler: (r: Recorded) => Response | Promise<Response> = () => problemResponse(404, 'not_found'),
  scopes: readonly string[] = ADMIN_SCOPES,
) {
  const { api, requests } = fakeApi(handler);
  renderApp(
    <>
      <AppSpotlight />
      <Routes>
        <Route path="*" element={<Where />} />
      </Routes>
    </>,
    { api, scopes },
  );
  act(() => spotlight.open());
  return requests;
}

const search = () => screen.getByRole('textbox', { name: 'Search' });
const actionNames = () =>
  [...document.querySelectorAll('.mantine-Spotlight-actionLabel')].map((e) => e.textContent);

const found = (r: Recorded) => {
  if (r.url.pathname === `/v1/tickets/${TICKET_ID}`) return jsonResponse(ticketOf(1));
  if (r.url.pathname === '/v1/customers:lookup') return jsonResponse(customerOf());
  return problemResponse(404, 'customer_not_found');
};

describe('AppSpotlight', () => {
  // U13
  it('U13 U16 shows the 4 nav actions and the 3 create actions to an admin', async () => {
    setup();
    await screen.findByRole('textbox', { name: 'Search' });
    expect(actionNames()).toEqual([
      'Tickets',
      'Customers',
      'Teams',
      'SLA policies',
      'New ticket',
      'New team',
      'New customer',
    ]);
    expect(document.querySelectorAll('.mantine-Spotlight-action svg')).toHaveLength(7);
  });

  // U13
  it('U13 U16 shows the 4 nav actions and no create action to a viewer', async () => {
    setup(undefined, VIEWER_SCOPES);
    await screen.findByRole('textbox', { name: 'Search' });
    expect(actionNames()).toEqual(['Tickets', 'Customers', 'Teams', 'SLA policies']);
  });

  it('goes to the page of a nav action', async () => {
    setup();
    await userEvent.click(await screen.findByText('SLA policies'));
    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('/settings/sla'));
  });

  // U14
  it('U14 a UUID calls Tickets_get and Customers_get after the debounce and shows the ticket', async () => {
    const requests = setup(found);
    await userEvent.type(search(), TICKET_ID);
    expect(requests).toEqual([]);
    expect(await screen.findByText('Ticket #1')).toBeInTheDocument();
    const paths = requests.map((r) => r.url.pathname).sort();
    expect(paths).toEqual([`/v1/customers/${TICKET_ID}`, `/v1/tickets/${TICKET_ID}`]);
    await userEvent.click(screen.getByText('Ticket #1'));
    await waitFor(() =>
      expect(screen.getByTestId('where')).toHaveTextContent(`/tickets/${ticketOf(1).id}`),
    );
  });

  // U14
  it('U14 an email address calls Customers_lookup and shows the customer', async () => {
    const requests = setup(found);
    await userEvent.type(search(), 'carla@example.com');
    expect(await screen.findByText('Carla Customer')).toBeInTheDocument();
    expect(requests.map((r) => r.url.pathname)).toEqual(['/v1/customers:lookup']);
    expect(requests[0]?.body).toEqual({ email: 'carla@example.com' });
    await userEvent.click(screen.getByText('Carla Customer'));
    await waitFor(() =>
      expect(screen.getByTestId('where')).toHaveTextContent(`/customers/${CUSTOMER_ID}`),
    );
  });

  // U14
  it('U14 another text shows the help text and makes no request', async () => {
    const requests = setup(found);
    await userEvent.type(search(), 'printer');
    expect(
      await screen.findByText('Type a ticket ID or a customer email address.'),
    ).toBeInTheDocument();
    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(requests).toEqual([]);
  });

  // U15
  it('U15 skips Customers_get without helpdesk:customer:read', async () => {
    const requests = setup(found, [SCOPE.ticketRead]);
    await userEvent.type(search(), TICKET_ID);
    expect(await screen.findByText('Ticket #1')).toBeInTheDocument();
    expect(requests.map((r) => r.url.pathname)).toEqual([`/v1/tickets/${TICKET_ID}`]);
  });

  // U22
  it('U22 shows the empty text when no call finds a record', async () => {
    setup((r) =>
      r.url.pathname.startsWith('/v1/tickets/')
        ? problemResponse(404, 'ticket_not_found')
        : problemResponse(404, 'customer_not_found'),
    );
    await userEvent.type(search(), TICKET_ID);
    expect(await screen.findByText('No ticket or customer found.')).toBeInTheDocument();
  });

  // U23
  it('U23 shows the failure text when Tickets_get gives 503', async () => {
    setup((r) =>
      r.url.pathname.startsWith('/v1/tickets/')
        ? problemResponse(503, 'unavailable')
        : problemResponse(404, 'customer_not_found'),
    );
    await userEvent.type(search(), TICKET_ID);
    expect(await screen.findByText('The search failed. Try again.')).toBeInTheDocument();
  });

  it('shows the failure text when Customers_lookup gives 500', async () => {
    setup(() => problemResponse(500, 'internal'));
    await userEvent.type(search(), 'carla@example.com');
    expect(await screen.findByText('The search failed. Try again.')).toBeInTheDocument();
  });

  it('shows the found ticket and the failure text when Customers_get gives 503', async () => {
    setup((r) =>
      r.url.pathname.startsWith('/v1/tickets/')
        ? jsonResponse(ticketOf(1))
        : problemResponse(503, 'unavailable'),
    );
    await userEvent.type(search(), TICKET_ID);
    expect(await screen.findByText('Ticket #1')).toBeInTheDocument();
    expect(screen.getByText('The search failed. Try again.')).toBeInTheDocument();
  });

  it('shows the permission text and makes no request for an email without customer:read', async () => {
    const requests = setup(found, [SCOPE.ticketRead]);
    await userEvent.type(search(), 'carla@example.com');
    expect(
      await screen.findByText('You do not have the permission to search for this value.'),
    ).toBeInTheDocument();
    expect(screen.queryByText('No ticket or customer found.')).toBeNull();
    expect(requests).toEqual([]);
  });

  it('searches again after a "not found" lookup, also with the global staleTime', async () => {
    let created = false;
    const { api } = fakeApi(() =>
      created ? jsonResponse(customerOf()) : problemResponse(404, 'customer_not_found'),
    );
    const queryClient = testQueryClient();
    queryClient.setDefaultOptions({ queries: { retry: false, staleTime: 30_000 } });
    renderApp(<AppSpotlight />, { api, queryClient });
    act(() => spotlight.open());
    await userEvent.type(search(), 'carla@example.com');
    expect(await screen.findByText('No ticket or customer found.')).toBeInTheDocument();
    created = true;
    await userEvent.clear(search());
    await userEvent.type(search(), 'carla@example.com');
    expect(await screen.findByText('Carla Customer')).toBeInTheDocument();
  });

  it('cancels the lookup request when the search text is cleared', async () => {
    const signals: AbortSignal[] = [];
    setup((r) => {
      signals.push(r.signal);
      return new Promise<Response>(() => undefined);
    });
    await userEvent.type(search(), 'carla@example.com');
    await waitFor(() => expect(signals).toHaveLength(1));
    await userEvent.clear(search());
    await waitFor(() => expect(signals[0]?.aborted).toBe(true));
  });

  // U16
  it('U16 the open Spotlight has no axe violation', async () => {
    setup(found);
    await userEvent.type(search(), TICKET_ID);
    await screen.findByText('Ticket #1');
    expect(await axeCheck()).toHaveNoViolations();
  });
});

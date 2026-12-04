import { describe, expect, it } from 'vitest';
import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { customerKeys } from '../api/customers';
import { slaPolicyKeys } from '../api/slaPolicies';
import { ticketKeys } from '../api/tickets';
import { UNSAVED_TEXT, UNSAVED_TITLE } from '../forms/useUnsavedChangesGuard';
import { formatDateTime } from '../lib/format';
import {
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
import { CustomerPage } from './CustomerPage';
import { NewTicketPage } from './NewTicketPage';
import { SlaPoliciesPage } from './SlaPoliciesPage';
import { TicketPage } from './TicketPage';

const LATER = '2026-12-01T10:00:00Z';

/** A ticket API. `current` is the ticket that the next GET gives. */
function ticketApi() {
  const state = { current: ticketOf(1, { id: TICKET_ID }) as Record<string, unknown> };
  const fake = fakeApi((r) => {
    if (r.method === 'PATCH') {
      state.current = { ...state.current, ...(r.body as object), updatedAt: LATER };
      return jsonResponse(state.current);
    }
    if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
    if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
    return jsonResponse(state.current);
  });
  return { ...fake, state };
}

function renderTicket() {
  const { api, requests, state } = ticketApi();
  const result = renderRoute(<TicketPage />, '/tickets/:ticketId', `/tickets/${TICKET_ID}`, api);
  return { ...result, requests, state };
}

const subject = () => screen.getByRole('textbox', { name: 'Subject' });

async function confirmModal() {
  return within(await screen.findByRole('dialog', { name: UNSAVED_TITLE }));
}

describe('The ticket form after new data of the ticket (R8)', () => {
  it('keeps a change that is not saved when a refetch gives a new updatedAt', async () => {
    const { queryClient, state } = renderTicket();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.type(subject(), ' more');
    state.current = { ...state.current, priority: 'low', updatedAt: LATER };
    await act(() => queryClient.invalidateQueries({ queryKey: ticketKeys.detail(TICKET_ID) }));
    await screen.findByText('Priority: low');
    expect(subject()).toHaveValue('Subject 1 more');
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('shows the new values in a form with no change', async () => {
    const { queryClient, state } = renderTicket();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    state.current = { ...state.current, subject: 'New subject', updatedAt: LATER };
    await act(() => queryClient.invalidateQueries({ queryKey: ticketKeys.detail(TICKET_ID) }));
    await waitFor(() => expect(subject()).toHaveValue('New subject'));
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('sends only the change of the user, not an old value of another field', async () => {
    const { queryClient, requests, state } = renderTicket();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.type(subject(), ' more');
    state.current = { ...state.current, priority: 'low', updatedAt: LATER };
    await act(() => queryClient.invalidateQueries({ queryKey: ticketKeys.detail(TICKET_ID) }));
    await screen.findByText('Priority: low');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('The ticket is saved.');
    const patch = requests.filter((r: Recorded) => r.method === 'PATCH');
    expect(patch).toHaveLength(1);
    expect(patch[0]?.body).toEqual({ subject: 'Subject 1 more' });
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});

describe('The unsaved changes guard (R11, guideline 7.4)', () => {
  it('asks before the user leaves the ticket page with a changed form', async () => {
    const { router } = renderTicket();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.type(subject(), ' more');

    await act(() => router.navigate('/tickets'));
    const modal = await confirmModal();
    expect(modal.getByText(UNSAVED_TEXT)).toBeInTheDocument();
    await userEvent.click(modal.getByRole('button', { name: 'Stay on page' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(router.state.location.pathname).toBe(`/tickets/${TICKET_ID}`);
    expect(subject()).toHaveValue('Subject 1 more');

    await act(() => router.navigate('/tickets'));
    await userEvent.click((await confirmModal()).getByRole('button', { name: 'Leave page' }));
    await screen.findByText('Other page');
    expect(router.state.location.pathname).toBe('/tickets');
  });

  it('does not ask for a form with no change, or after a save', async () => {
    const { router } = renderTicket();
    await screen.findByRole('heading', { name: 'Ticket 1' });
    await userEvent.type(subject(), ' more');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('The ticket is saved.');
    await act(() => router.navigate('/tickets'));
    await screen.findByText('Other page');
    expect(screen.queryByRole('dialog', { name: UNSAVED_TITLE })).toBeNull();
  });

  it('asks before the user leaves the customer page with a changed form', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname === '/v1/tickets' ? jsonResponse({ items: [] }) : jsonResponse(customerOf()),
    );
    const { router } = renderRoute(
      <CustomerPage />,
      '/customers/:customerId',
      `/customers/${CUSTOMER_ID}`,
      api,
    );
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), ' B');
    await act(() => router.navigate('/customers'));
    await userEvent.click((await confirmModal()).getByRole('button', { name: 'Stay on page' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(router.state.location.pathname).toBe(`/customers/${CUSTOMER_ID}`);
  });

  it('asks before the user leaves the SLA policies page with a changed row', async () => {
    const { api } = fakeApi(() =>
      jsonResponse({
        items: [{ priority: 'urgent', firstResponseMinutes: 15, updatedAt: LATER }],
      }),
    );
    const { router } = renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    await screen.findByRole('textbox', { name: 'First response (minutes)' });
    await act(() => router.navigate('/tickets'));
    await screen.findByText('Other page');
    expect(screen.queryByRole('dialog', { name: UNSAVED_TITLE })).toBeNull();

    await act(() => router.navigate('/settings/sla'));
    await userEvent.type(
      await screen.findByRole('textbox', { name: 'First response (minutes)' }),
      '0',
    );
    await act(() => router.navigate('/tickets'));
    await userEvent.click((await confirmModal()).getByRole('button', { name: 'Leave page' }));
    await screen.findByText('Other page');
  });
});

describe('The customer form after new data of the customer (R9)', () => {
  it('keeps a change that is not saved when a refetch gives a new updatedAt', async () => {
    const state = { current: customerOf() as Record<string, unknown> };
    const { api } = fakeApi((r) =>
      r.url.pathname === '/v1/tickets' ? jsonResponse({ items: [] }) : jsonResponse(state.current),
    );
    const { queryClient } = renderRoute(
      <CustomerPage />,
      '/customers/:customerId',
      `/customers/${CUSTOMER_ID}`,
      api,
    );
    await screen.findByRole('heading', { name: 'Carla Customer' });
    const name = screen.getByRole('textbox', { name: 'Name' });
    await userEvent.type(name, ' B');
    state.current = { ...state.current, phone: '+49 999', updatedAt: LATER };
    await act(() => queryClient.invalidateQueries({ queryKey: customerKeys.detail(CUSTOMER_ID) }));
    await screen.findByText('Phone: +49 999');
    expect(screen.getByRole('textbox', { name: 'Name' })).toHaveValue('Carla Customer B');
    // The user did not change the phone number, so the field shows the new value.
    expect(screen.getByRole('textbox', { name: 'Phone' })).toHaveValue('+49 999');
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });
});

describe('The SLA policy rows after new data of the policies (R10)', () => {
  it('keeps the typed minutes when a refetch gives a new updatedAt', async () => {
    const state = {
      current: [{ priority: 'urgent', firstResponseMinutes: 15, updatedAt: LATER }] as Record<
        string,
        unknown
      >[],
    };
    const { api } = fakeApi(() => jsonResponse({ items: state.current }));
    const { queryClient } = renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    const input = await screen.findByRole('textbox', { name: 'First response (minutes)' });
    await userEvent.clear(input);
    await userEvent.type(input, '30');
    state.current = [
      {
        priority: 'urgent',
        firstResponseMinutes: 15,
        resolutionMinutes: 60,
        updatedAt: '2026-12-02T10:00:00Z',
      },
    ];
    await act(() => queryClient.invalidateQueries({ queryKey: slaPolicyKeys.all }));
    await screen.findByText(formatDateTime('2026-12-02T10:00:00Z'));
    expect(screen.getByRole('textbox', { name: 'First response (minutes)' })).toHaveValue('30');
    // The user did not change the resolution field, so it shows the new value.
    expect(screen.getByRole('textbox', { name: 'Resolution (minutes)' })).toHaveValue('60');
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
  });
});

describe('The customer field when the customer list fails (R12)', () => {
  it('loads the chosen customer alone and shows the error of the list', async () => {
    const { api, requests } = fakeApi((r) => {
      if (r.url.pathname === '/v1/customers') return problemResponse(500, 'internal');
      if (r.url.pathname === `/v1/customers/${CUSTOMER_ID}`) return jsonResponse(customerOf());
      return jsonResponse({}, 404);
    });
    renderRoute(<NewTicketPage />, '/tickets/new', `/tickets/new?customerId=${CUSTOMER_ID}`, api);
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.getByRole('combobox', { name: 'Customer' })).toHaveValue(
        'Carla Customer (carla@example.com)',
      ),
    );
    expect(requests.some((r) => r.url.pathname === `/v1/customers/${CUSTOMER_ID}`)).toBe(true);
  });
});

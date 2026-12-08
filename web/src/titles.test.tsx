import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Outlet } from 'react-router';
import { TestAuthProvider } from '@techorionai/constellation-ui-kit/testing';
import { createApi } from './api/client';
import {
  ADMIN_SCOPES,
  CUSTOMER_ID,
  TICKET_ID,
  axeCheck,
  customerOf,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderApp,
  ticketOf,
} from './test/render';
import { SCOPE } from './lib/scopes';
import { notifyError, notifySuccess } from '@techorionai/constellation-ui-kit';

vi.mock('@techorionai/constellation-ui-kit', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@techorionai/constellation-ui-kit')>();
  return {
    ...actual,
    RequireAuth: ({ children }: { children?: ReactNode }) => <>{children}</>,
    AuthCallback: () => <p>Callback</p>,
  };
});

import { APP_ROUTES, AuthedApp } from './App';

function listApi() {
  return createApi(async () => new Response(JSON.stringify({ items: [] }), { status: 200 }));
}

function renderAuthed(path: string, scopes: readonly string[] = ADMIN_SCOPES, api = listApi()) {
  const shell = (
    <TestAuthProvider scopes={scopes}>
      <AuthedApp issuer="http://localhost:8080" />
    </TestAuthProvider>
  );
  return renderApp(null, {
    api,
    path,
    scopes,
    routes: [{ element: shell, children: APP_ROUTES }],
  });
}

function renderRoutes(path: string, api = listApi()) {
  return renderApp(null, {
    api,
    path,
    routes: [{ element: <Outlet />, children: APP_ROUTES }],
  });
}

describe('page titles', () => {
  // 45-U2
  it.each([
    ['/tickets', 'Tickets'],
    ['/tickets/new', 'New ticket'],
    ['/customers', 'Customers'],
    ['/customers/new', 'New customer'],
    ['/teams', 'Teams'],
    ['/settings/sla', 'SLA policies'],
  ])('45-U2 %s has the title "%s - Helpdesk"', async (path, name) => {
    renderRoutes(path);
    await screen.findByRole('heading', { name });
    expect(document.title).toBe(`${name} - Helpdesk`);
  });

  // 45-U3
  it('45-U3 47-U20 the ticket title has the number and not the subject, in each state', async () => {
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    const { api } = fakeApi(async (r) => {
      if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      await gate;
      return jsonResponse(ticketOf(12));
    });
    renderRoutes(`/tickets/${TICKET_ID}`, api);
    await waitFor(() => expect(document.title).toBe('Ticket - Helpdesk'));
    release();
    await screen.findByRole('heading', { level: 1, name: '#12 Subject 12' });
    expect(document.title).toBe('Ticket 12 - Helpdesk');
    expect(document.title).not.toContain('Subject');
  });

  it('45-U3 the ticket title is "Ticket - Helpdesk" after a 500 error', async () => {
    const { api } = fakeApi(() => problemResponse(500, 'internal'));
    renderRoutes(`/tickets/${TICKET_ID}`, api);
    await screen.findByRole('button', { name: /try again|retry/i });
    expect(document.title).toBe('Ticket - Helpdesk');
  });

  // 45-U4
  it('45-U4 the customer title has no name', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname.includes('/tickets')
        ? jsonResponse({ items: [] })
        : jsonResponse(customerOf({ name: 'Ada Lovelace' })),
    );
    renderRoutes(`/customers/${CUSTOMER_ID}`, api);
    await waitFor(() => expect(document.title).toBe('Customer - Helpdesk'));
    await screen.findByRole('heading', { name: 'Ada Lovelace' });
    expect(document.title).toBe('Customer - Helpdesk');
    expect(document.title).not.toContain('Ada');
  });

  // 45-U5
  it('45-U5 an unknown path and an unknown ticket show "Page not found - Helpdesk"', async () => {
    const first = renderRoutes('/nowhere');
    await screen.findByRole('heading', { name: 'Page not found' });
    expect(document.title).toBe('Page not found - Helpdesk');
    first.unmount();
    document.title = 'Other';
    const { api } = fakeApi(() => problemResponse(404, 'ticket_not_found'));
    renderRoutes(`/tickets/${TICKET_ID}`, api);
    await screen.findByRole('heading', { name: 'Page not found' });
    expect(document.title).toBe('Page not found - Helpdesk');
  });

  it('45-U5 a 404 on a refetch after the data shows "Page not found - Helpdesk"', async () => {
    let missing = false;
    const { api } = fakeApi((r) => {
      if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      return missing ? problemResponse(404, 'ticket_not_found') : jsonResponse(ticketOf(12));
    });
    const view = renderRoutes(`/tickets/${TICKET_ID}`, api);
    await screen.findByRole('heading', { level: 1, name: '#12 Subject 12' });
    missing = true;
    await act(async () => {
      await view.queryClient.refetchQueries();
    });
    await screen.findByRole('heading', { name: 'Page not found' });
    expect(document.title).toBe('Page not found - Helpdesk');
  });

  it('45-U5 a customer that does not exist, or has an incorrect ID, shows "Page not found - Helpdesk"', async () => {
    const { api } = fakeApi(() => problemResponse(404, 'customer_not_found'));
    const first = renderRoutes(`/customers/${CUSTOMER_ID}`, api);
    await screen.findByRole('heading', { name: 'Page not found' });
    expect(document.title).toBe('Page not found - Helpdesk');
    first.unmount();
    document.title = 'Other';
    renderRoutes('/customers/not-a-uuid');
    await screen.findByRole('heading', { name: 'Page not found' });
    expect(document.title).toBe('Page not found - Helpdesk');
  });

  it('45-U5 a 404 on a refetch of a customer shows "Page not found - Helpdesk"', async () => {
    let missing = false;
    const { api } = fakeApi((r) => {
      if (r.url.pathname.includes('/tickets')) return jsonResponse({ items: [] });
      return missing
        ? problemResponse(404, 'customer_not_found')
        : jsonResponse(customerOf({ name: 'Ada Lovelace' }));
    });
    const view = renderRoutes(`/customers/${CUSTOMER_ID}`, api);
    await waitFor(() => expect(document.title).toBe('Customer - Helpdesk'));
    await screen.findByRole('heading', { name: 'Ada Lovelace' });
    missing = true;
    await act(async () => {
      await view.queryClient.refetchQueries();
    });
    await screen.findByRole('heading', { name: 'Page not found' });
    expect(document.title).toBe('Page not found - Helpdesk');
  });

  // 45-U6
  it('45-U6 the permission text of /teams sets the title of /teams', async () => {
    renderAuthed('/tickets');
    await screen.findByRole('heading', { name: 'Tickets' });
    expect(document.title).toBe('Tickets - Helpdesk');
    const { router } = renderAuthed('/tickets', [SCOPE.customerRead]);
    await screen.findByText('You do not have permission to see this page.');
    expect(document.title).toBe('Tickets - Helpdesk');
    await act(async () => {
      await router.navigate('/teams');
    });
    await screen.findByText('You do not have permission to see this page.');
    expect(document.title).toBe('Teams - Helpdesk');
  });
});

describe('skip link', () => {
  // 45-U9
  it('45-U9 the first Tab stop is the skip link, and a click moves the focus to main', async () => {
    const { router } = renderAuthed('/tickets');
    await screen.findByRole('heading', { name: 'Tickets' });
    await userEvent.tab();
    const link = screen.getByRole('link', { name: 'Skip to main content' });
    expect(link).toHaveFocus();
    const before = router.state.location.key;
    await userEvent.click(link);
    expect(screen.getByRole('main')).toHaveFocus();
    expect(router.state.location.pathname).toBe('/tickets');
    expect(router.state.location.key).toBe(before);
  });
});

describe('notifications', () => {
  // 45-U10
  it('45-U10 a success and an error notification have no axe violation and a named close button', async () => {
    function Page() {
      return (
        <button
          type="button"
          onClick={() => {
            notifySuccess('Saved', 'The ticket is saved.');
            notifyError('Failed', 'The request failed.');
          }}
        >
          Notify
        </button>
      );
    }
    renderApp(<Page />);
    await userEvent.click(screen.getByRole('button', { name: 'Notify' }));
    await screen.findByText('Failed');
    expect(screen.getAllByRole('button', { name: 'Close notification' }).length).toBeGreaterThan(0);
    expect(await axeCheck()).toHaveNoViolations();
  });
});

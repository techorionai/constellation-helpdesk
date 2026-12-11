import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import { Outlet, useLocation, useNavigationType } from 'react-router';
import { TestAuthProvider } from '@techorionai/constellation-ui-kit/testing';
import { createApi } from './api/client';
import { ADMIN_SCOPES, axeCheck, renderApp } from './test/render';
import { SCOPE } from './lib/scopes';

// The kit parts that need a login service. The test replaces them with simple parts. The mocked
// AuthProvider keeps its `navigate` prop, so the test can call it like the kit callback does.
const kit = vi.hoisted(() => ({ navigate: null as ((path: string) => void) | null }));
vi.mock('@techorionai/constellation-ui-kit', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@techorionai/constellation-ui-kit')>();
  const { TestAuthProvider: Auth } = await import('@techorionai/constellation-ui-kit/testing');
  return {
    ...actual,
    RequireAuth: ({ children }: { children?: ReactNode }) => <>{children}</>,
    AuthCallback: () => <p>Callback</p>,
    AuthProvider: ({
      navigate,
      children,
    }: {
      navigate?: (path: string) => void;
      children?: ReactNode;
    }) => {
      kit.navigate = navigate ?? null;
      return <Auth>{children}</Auth>;
    },
  };
});

import { APP_ROUTES, AuthShell, AuthedApp } from './App';

function Where() {
  const location = useLocation();
  const type = useNavigationType();
  return <output data-testid="where">{`${type} ${location.pathname}`}</output>;
}

const emptyApi = () =>
  createApi(async () => new Response(JSON.stringify({ items: [] }), { status: 200 }));

/** Render the routes of the app below a layout route that shows the location. */
function renderAt(path: string) {
  const layout = (
    <>
      <Outlet />
      <Where />
    </>
  );
  return renderApp(null, {
    api: emptyApi(),
    path,
    routes: [{ element: layout, children: APP_ROUTES }],
  });
}

describe('APP_ROUTES', () => {
  // U23 of #12
  it('U23 redirects / to /tickets', async () => {
    renderAt('/');
    expect(await screen.findByRole('heading', { name: 'Tickets' })).toBeInTheDocument();
    expect(screen.getByTestId('where')).toHaveTextContent('/tickets');
  });

  it('shows the callback component at /auth/callback', () => {
    renderAt('/auth/callback');
    expect(screen.getByText('Callback')).toBeInTheDocument();
  });

  // U11 of #12
  it('U11 shows the not found page for ids that are not UUIDs', async () => {
    const first = renderAt('/tickets/not-a-uuid');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    first.unmount();
    renderAt('/customers/not-a-uuid');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
  });

  it('opens the pages of the routes', async () => {
    renderAt('/tickets/new');
    expect(await screen.findByRole('heading', { name: 'New ticket' })).toBeInTheDocument();
  });

  // U22 of #12
  it('U22 the not found page has no axe violation', async () => {
    const { container } = renderAt('/nowhere');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(await axeCheck(container)).toHaveNoViolations();
  });
});

describe('AuthShell', () => {
  // U17
  it('U17 goes to the return path of the login with the router and with no page load', async () => {
    const assign = vi.fn();
    const location = window.location;
    vi.stubGlobal('location', { ...location, assign });
    try {
      const shell = (
        <>
          <AuthShell config={{ issuer: 'http://localhost:8080', clientId: 'helpdesk-ui' }} />
          <Where />
        </>
      );
      renderApp(null, {
        api: emptyApi(),
        path: '/auth/callback',
        routes: [{ element: shell, children: APP_ROUTES }],
      });
      expect(await screen.findByText('Callback')).toBeInTheDocument();
      expect(kit.navigate).not.toBeNull();
      kit.navigate?.('/tickets/1');
      await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('/tickets/1'));
      expect(screen.getByTestId('where')).toHaveTextContent('REPLACE /tickets/1');
      expect(assign).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

/** Render the shell of a logged-in user with the routes of the app in its `Outlet`. */
function renderAuthed(path: string, scopes: readonly string[] = ADMIN_SCOPES) {
  const requests: string[] = [];
  const api = createApi(async (input) => {
    requests.push((input as Request).url);
    return new Response(JSON.stringify({ items: [] }), { status: 200 });
  });
  const shell = (
    <TestAuthProvider scopes={scopes}>
      <AuthedApp issuer="http://localhost:8080" />
    </TestAuthProvider>
  );
  const result = renderApp(null, {
    api,
    path,
    scopes,
    routes: [{ element: shell, children: APP_ROUTES }],
  });
  return { ...result, requests };
}

describe('AuthedApp', () => {
  // U18
  it('U18 the header has the mark, the name, the Spotlight button, and the scheme toggle in order, and the navbar has the user menu', async () => {
    renderAuthed('/tickets');
    await screen.findByRole('heading', { name: 'Tickets' });
    const header = screen.getByRole('banner');
    const parts = [
      within(header).getByText('Help desk'),
      within(header).getByRole('button', { name: /search/i }),
      within(header).getByRole('button', { name: /color scheme/i }),
    ];
    // U1: the user menu is in the navigation landmark, not in the banner.
    expect(within(header).queryByRole('button', { name: /User menu/ })).not.toBeInTheDocument();
    expect(
      within(screen.getByRole('navigation')).getByRole('button', { name: /User menu/ }),
    ).toBeInTheDocument();
    for (const part of parts) expect(part).not.toBeNull();
    for (let i = 1; i < parts.length; i += 1) {
      const order = parts[i - 1]!.compareDocumentPosition(parts[i]!);
      expect(order & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    }
    expect(document.querySelectorAll('[aria-label="Page load progress"]')).toHaveLength(1);
  });

  it('U2 marks the link of the current page as active', async () => {
    renderAuthed('/customers');
    const link = await screen.findByRole('link', { name: 'Customers' });
    expect(link).toHaveAttribute('data-active');
    expect(screen.getByRole('link', { name: 'Tickets' })).not.toHaveAttribute('data-active');
  });

  // U11
  it('U11 hides the Customers nav item and shows the permission text with no API request', async () => {
    const { requests } = renderAuthed('/customers', [SCOPE.ticketRead]);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Customers' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Tickets' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'SLA policies' })).toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  // U16
  it('U16 shows the Teams nav item to a reader, and the page at /teams', async () => {
    renderAuthed('/teams', [SCOPE.ticketRead]);
    expect(await screen.findByRole('heading', { name: 'Teams' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Teams' })).toBeInTheDocument();
  });

  // U16
  it('U16 hides the Teams nav item and shows the permission text without the read scope', async () => {
    const { requests } = renderAuthed('/teams', [SCOPE.customerRead]);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Teams' })).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it('shows the permission text for the new ticket page without the write scope', async () => {
    renderAuthed('/tickets/new', [SCOPE.ticketRead, SCOPE.customerRead]);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'New ticket' })).not.toBeInTheDocument();
  });

  // U20
  it('U2 each nav item has an icon of width 18 and the navbar has the sections', async () => {
    renderAuthed('/tickets');
    await screen.findByRole('heading', { name: 'Tickets' });
    for (const name of ['Tickets', 'Customers', 'Teams', 'SLA policies']) {
      const link = screen.getByRole('link', { name });
      expect(link.querySelector('svg')).toHaveAttribute('width', '18');
    }
    expect(screen.getByText('Directory')).toBeInTheDocument();
    expect(screen.getByText('Settings')).toBeInTheDocument();
  });
});

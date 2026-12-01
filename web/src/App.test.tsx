import { describe, expect, it, vi } from 'vitest';
import { screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { axe } from 'vitest-axe';
import { createApi } from './api/client';
import { renderWithTheme } from './test/render';

// RequireAuth and AuthCallback need a login service. The test replaces them with simple parts.
vi.mock('@techorionai/constellation-ui-kit', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@techorionai/constellation-ui-kit')>();
  return {
    ...actual,
    RequireAuth: ({ children }: { children?: React.ReactNode }) => <>{children}</>,
    AuthCallback: () => <p>Callback</p>,
  };
});

import { AppRoutes } from './App';

function Where() {
  const location = useLocation();
  return <output data-testid="where">{location.pathname}</output>;
}

function renderAt(path: string) {
  const api = createApi(async () => new Response(JSON.stringify({ items: [] }), { status: 200 }));
  return renderWithTheme(
    <MemoryRouter initialEntries={[path]}>
      <AppRoutes api={api} />
      <Where />
    </MemoryRouter>,
  );
}

describe('AppRoutes', () => {
  // U23
  it('U23 redirects / to /tickets', async () => {
    renderAt('/');
    expect(await screen.findByRole('heading', { name: 'Tickets' })).toBeInTheDocument();
    expect(screen.getByTestId('where')).toHaveTextContent('/tickets');
  });

  it('shows the callback component at /auth/callback', () => {
    renderAt('/auth/callback');
    expect(screen.getByText('Callback')).toBeInTheDocument();
  });

  // U11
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

  // U22
  it('U22 the not found page has no axe violation', async () => {
    const { container } = renderAt('/nowhere');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(await axe(container)).toHaveNoViolations();
  });
});

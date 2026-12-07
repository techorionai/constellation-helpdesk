import type { ReactNode } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import { useLocation } from 'react-router';
import { createApi } from './api/client';
import { renderApp } from './test/render';

const kit = vi.hoisted(() => ({ error: null as { code: string; description?: string } | null }));
vi.mock('@techorionai/constellation-ui-kit', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@techorionai/constellation-ui-kit')>();
  return {
    ...actual,
    RequireAuth: ({ children }: { children?: ReactNode }) => <>{children}</>,
    AuthCallback: () => <p>Callback</p>,
    useAuth: () => {
      const real = actual.useAuth();
      return kit.error
        ? { ...real, status: 'error' as const, error: kit.error, scopes: [], hasScope: () => false }
        : real;
    },
  };
});

import { APP_ROUTES, AuthedApp } from './App';

function Where() {
  const location = useLocation();
  return <output data-testid="where">{location.pathname}</output>;
}

function renderAuthed(path: string) {
  const api = createApi(async () => new Response(JSON.stringify({ items: [] }), { status: 200 }));
  const shell = (
    <>
      <AuthedApp issuer="http://localhost:8080" />
      <Where />
    </>
  );
  return renderApp(null, {
    api,
    path,
    routes: [{ element: shell, children: APP_ROUTES }],
  });
}

describe('AuthedApp with an auth error', () => {
  // U6
  it('U6 renders NoRolePage with no layout for invalid_scope', async () => {
    kit.error = { code: 'invalid_scope', description: 'No permission.' };
    renderAuthed('/tickets');
    expect(await screen.findByRole('heading', { name: 'No help desk role' })).toBeVisible();
    expect(screen.queryByRole('banner')).not.toBeInTheDocument();
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument();
    expect(screen.queryByText('Callback')).not.toBeInTheDocument();
  });

  // U7
  it('U7 keeps the layout and the route for another error code', async () => {
    kit.error = { code: 'login_failed' };
    renderAuthed('/auth/callback');
    expect(await screen.findByText('Callback')).toBeInTheDocument();
    expect(screen.getByRole('banner')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'No help desk role' })).not.toBeInTheDocument();
  });

  // U9
  it('U9 replaces the callback address with /tickets and keeps the page', async () => {
    kit.error = { code: 'invalid_scope', description: 'No permission.' };
    renderAuthed('/auth/callback?error=invalid_scope&state=x');
    await waitFor(() => expect(screen.getByTestId('where')).toHaveTextContent('/tickets'));
    expect(screen.getByRole('heading', { name: 'No help desk role' })).toBeVisible();
  });
});

import type { ReactElement, ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  Route,
  RouterProvider,
  Routes,
  createMemoryRouter,
  useLocation,
  type RouteObject,
} from 'react-router';
import { renderWithProviders } from '@techorionai/constellation-ui-kit/testing';
import { axe } from 'vitest-axe';
import { ApiProvider } from '../api/ApiContext';
import { createApi, type Api } from '../api/client';
import { SCOPES } from '../config';
import { SCOPE } from '../lib/scopes';

// The scopes of the roles of the permission manifest (step 9). Identity grants the requested
// scopes that the role has.
export const ADMIN_SCOPES: readonly string[] = SCOPES;
export const AGENT_SCOPES: readonly string[] = SCOPES.filter((s) => s !== SCOPE.slaPolicyWrite);
export const VIEWER_SCOPES: readonly string[] = [SCOPE.ticketRead, SCOPE.customerRead];

/** A new query client for each test. A failed query does not retry (guideline section 16.3). */
export function testQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: 0 } },
  });
}

/** An API that answers each request with 404. Use `fakeApi` to record the requests. */
const NO_API = createApi(async () => new Response('{}', { status: 404 }), 'http://localhost');

export interface RenderAppOptions {
  /** The API of the hooks. The default answers each request with 404. */
  api?: Api;
  /** The path of the router. The default is "/". */
  path?: string;
  /** The query client. The default is a new client. */
  queryClient?: QueryClient;
  /**
   * The routes of the router. The default is one route for each path that renders `ui`. Use it to
   * test a layout route with an `Outlet`.
   */
  routes?: RouteObject[];
  /**
   * The granted scopes of the logged-in user. The kit `renderWithProviders` gives them to `useAuth`
   * and `ScopeGate`. The default is `ADMIN_SCOPES`.
   */
  scopes?: readonly string[];
}

/**
 * Render inside the providers of the app (D14). The kit `renderWithProviders` gives
 * `ConstellationProvider` with `env="test"`, `DatesProvider`, and `ModalsProvider`. The wrapper
 * adds a new query client and the API. The router is a data router, as in the app, so the
 * `useBlocker` hook works (guideline 7.4). The result has the router, so a test can navigate.
 */
export function renderApp(ui: ReactNode, options: RenderAppOptions = {}) {
  const queryClient = options.queryClient ?? testQueryClient();
  const api = options.api ?? NO_API;
  const router = createMemoryRouter(options.routes ?? [{ path: '*', element: ui }], {
    initialEntries: [options.path ?? '/'],
  });
  function Wrapper({ children }: { children: ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>
        <ApiProvider api={api}>{children}</ApiProvider>
      </QueryClientProvider>
    );
  }
  return {
    ...renderWithProviders(<RouterProvider router={router} />, {
      wrapper: Wrapper,
      auth: { scopes: options.scopes ?? ADMIN_SCOPES },
    }),
    queryClient,
    router,
  };
}

export function jsonResponse(body: unknown, status = 200, contentType = 'application/json') {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': contentType } });
}

export function problemResponse(status: number, code: string, extra: Record<string, unknown> = {}) {
  return jsonResponse(
    { type: 'about:blank', title: `Problem ${code}`, status, code, ...extra },
    status,
    'application/problem+json',
  );
}

export interface Recorded {
  method: string;
  url: URL;
  body: unknown;
  signal: AbortSignal;
}

/** A test API. The handler gets each request and gives a response. */
export function fakeApi(handler: (request: Recorded) => Response | Promise<Response>) {
  const requests: Recorded[] = [];
  const fake: typeof fetch = async (input) => {
    const request = input as Request;
    const text = await request.clone().text();
    const recorded: Recorded = {
      method: request.method,
      url: new URL(request.url),
      body: text ? JSON.parse(text) : undefined,
      signal: request.signal,
    };
    requests.push(recorded);
    return handler(recorded);
  };
  return { api: createApi(fake, 'http://localhost'), requests };
}

function Where() {
  const location = useLocation();
  return <output data-testid="where">{location.pathname + location.search}</output>;
}

/** Render a page at a route pattern and a path. `data-testid="where"` shows the location. */
export function renderRoute(
  element: ReactElement,
  pattern: string,
  path: string,
  api?: Api,
  queryClient?: QueryClient,
  scopes?: readonly string[],
) {
  return renderApp(
    <>
      <Routes>
        <Route path={pattern} element={element} />
        <Route path="*" element={<p>Other page</p>} />
      </Routes>
      <Where />
    </>,
    {
      path,
      ...(api ? { api } : {}),
      ...(queryClient ? { queryClient } : {}),
      ...(scopes ? { scopes } : {}),
    },
  );
}

export const CUSTOMER_ID = '0190f0e0-0000-7000-8000-0000000000aa';
export const TICKET_ID = '0190f0e0-0000-7000-8000-000000000001';

export function ticketOf(n: number, extra: Record<string, unknown> = {}) {
  return {
    id: `0190f0e0-0000-7000-8000-00000000000${n}`,
    number: n,
    subject: `Subject ${n}`,
    description: 'Some description',
    status: 'open',
    priority: 'high',
    customerId: CUSTOMER_ID,
    channel: 'api',
    createdAt: '2026-11-01T10:00:00Z',
    updatedAt: '2026-11-01T10:00:00Z',
    ...extra,
  };
}

export function customerOf(extra: Record<string, unknown> = {}) {
  return {
    id: CUSTOMER_ID,
    name: 'Carla Customer',
    email: 'carla@example.com',
    phone: '+49 123',
    createdAt: '2026-11-01T10:00:00Z',
    updatedAt: '2026-11-01T10:00:00Z',
    ...extra,
  };
}

/**
 * Run axe on the page in the light and the dark scheme. The `region` rule is off, because the app
 * shell gives the landmarks. The result has the violations of both schemes.
 */
export async function axeCheck(element: Element = document.body) {
  const root = document.documentElement;
  const before = root.getAttribute('data-mantine-color-scheme');
  const options = { rules: { region: { enabled: false } } };
  try {
    root.setAttribute('data-mantine-color-scheme', 'light');
    const light = await axe(element, options);
    root.setAttribute('data-mantine-color-scheme', 'dark');
    const dark = await axe(element, options);
    return { ...dark, violations: [...light.violations, ...dark.violations] };
  } finally {
    if (before === null) root.removeAttribute('data-mantine-color-scheme');
    else root.setAttribute('data-mantine-color-scheme', before);
  }
}

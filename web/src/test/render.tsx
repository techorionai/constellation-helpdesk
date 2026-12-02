import type { ReactElement } from 'react';
import { render } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router';
import { ConstellationProvider } from '@techorionai/constellation-ui-kit';
import { axe } from 'vitest-axe';
import { createApi } from '../api/client';

/** Render inside the provider of the kit. */
export function renderWithTheme(ui: ReactElement) {
  return render(<ConstellationProvider>{ui}</ConstellationProvider>);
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
export function renderRoute(element: ReactElement, pattern: string, path: string) {
  return renderWithTheme(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={pattern} element={element} />
        <Route path="*" element={<p>Other page</p>} />
      </Routes>
      <Where />
    </MemoryRouter>,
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

/** Run axe on the page. The `region` rule is off, because the app shell gives the landmarks. */
export function axeCheck(element: Element = document.body) {
  return axe(element, { rules: { region: { enabled: false } } });
}

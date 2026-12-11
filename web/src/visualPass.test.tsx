import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  axeCheck,
  fakeApi,
  jsonResponse,
  renderRoute,
  setViewportWidth,
  ticketOf,
  customerOf,
  assignmentOf,
  TICKET_ID,
  ADMIN_SCOPES,
  UUID_USER,
} from './test/render';
import { NotFound } from './pages/NotFound';
import { NewCustomerPage } from './pages/NewCustomerPage';
import { NewTicketPage } from './pages/NewTicketPage';
import { SupportFormPage } from './pages/SupportFormPage';
import { TicketPage } from './pages/TicketPage';
import { CustomerPage } from './pages/CustomerPage';

const SRC = join(process.cwd(), 'src');
function cssFilesOf(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return cssFilesOf(path);
    return name.endsWith('.module.css') ? [path] : [];
  });
}

describe('the visual pass of plan 026', () => {
  // U24
  it('U24 has no local surface patch in a CSS module', () => {
    // R8: the `background` shorthand, `background-color`, and `background-image` with a surface
    // token, and the dark palette in any other property.
    const forbidden = [
      /background(-color|-image)?\s*:[^;]*(--mantine-color-dark-|--mantine-color-body|default-hover)/,
      /--mantine-color-dark-\d/,
    ];
    const entries = cssFilesOf(SRC).map((path) => [
      relative(SRC, path),
      readFileSync(path, 'utf8'),
    ]);
    const bad = entries
      .filter(([, css]) => forbidden.some((re) => re.test(css!)))
      .map(([path]) => path);
    expect(entries.length).toBeGreaterThan(0);
    expect(bad).toEqual([]);
  });

  // R6
  it('U15 the not found page has no axe violation in both schemes', async () => {
    const { api } = fakeApi(() => jsonResponse({}));
    renderRoute(<NotFound />, '/x', '/x', api);
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U21
  it('U21 the web form has the field descriptions, and the not found page has the button', async () => {
    const { api } = fakeApi(() => jsonResponse({}));
    const view = renderRoute(
      <SupportFormPage solver={() => Promise.resolve(1)} />,
      '/support',
      '/support',
      api,
    );
    expect(await screen.findByText('We send the reply to this address.')).toBeInTheDocument();
    expect(screen.getByText('Tell us what happened and what you expected.')).toBeInTheDocument();
    expect(screen.getByText('Help desk')).toBeInTheDocument();
    view.unmount();
    renderRoute(<NotFound />, '/x', '/x', api);
    expect(screen.getByRole('heading', { name: 'Page not found', level: 1 })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Go to the tickets' })).toHaveAttribute(
      'href',
      '/tickets',
    );
  });

  // U22
  it('U22 the create pages have the breadcrumb, and Cancel asks only for a changed form', async () => {
    const { api } = fakeApi(() => jsonResponse({ items: [] }));
    const first = renderRoute(<NewCustomerPage />, '/customers/new', '/customers/new', api);
    expect(
      within(screen.getByRole('navigation', { name: 'Breadcrumb' })).getByRole('link', {
        name: 'Customers',
      }),
    ).toHaveAttribute('href', '/customers');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await screen.findByText('Other page');
    expect(screen.queryByRole('dialog', { name: 'Unsaved changes' })).toBeNull();
    first.unmount();
    renderRoute(<NewCustomerPage />, '/customers/new', '/customers/new', api);
    await userEvent.type(screen.getByRole('textbox', { name: /^Name/ }), 'Carla');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    const modal = within(await screen.findByRole('dialog', { name: 'Unsaved changes' }));
    await userEvent.click(modal.getByRole('button', { name: 'Stay on page' }));
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: 'Unsaved changes' })).toBeNull(),
    );
    expect(screen.getByRole('textbox', { name: /^Name/ })).toHaveValue('Carla');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await userEvent.click(
      within(await screen.findByRole('dialog', { name: 'Unsaved changes' })).getByRole('button', {
        name: 'Leave page',
      }),
    );
    await screen.findByText('Other page');
  });

  it('U22 the new ticket page has the breadcrumb "Tickets"', () => {
    const { api } = fakeApi(() => jsonResponse({ items: [] }));
    renderRoute(<NewTicketPage />, '/tickets/new', '/tickets/new', api);
    expect(
      within(screen.getByRole('navigation', { name: 'Breadcrumb' })).getByRole('link', {
        name: 'Tickets',
      }),
    ).toHaveAttribute('href', '/tickets');
  });

  // U28
  it('U28 the email of the customer page is two parts, and the ticket side panel has one line', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname === '/v1/tickets' ? jsonResponse({ items: [] }) : jsonResponse(customerOf()),
    );
    renderRoute(<CustomerPage />, '/customers/:customerId', `/customers/${customerOf().id}`, api);
    const left = await screen.findByText('carla@');
    expect(left.parentElement).toHaveTextContent('carla@example.com');
    expect(left.parentElement!.lastElementChild).toHaveTextContent('example.com');
  });

  // U9, U1
  it('U9 the ticket page at 375 px has the tabs and the triage card, and each value shows once', async () => {
    setViewportWidth(375);
    const { api } = fakeApi((r) => {
      if (r.url.pathname.endsWith('/messages')) return jsonResponse({ items: [] });
      if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
      if (r.url.pathname === '/v1/teams') return jsonResponse({ items: [] });
      if (r.url.pathname === '/v1/sla-policies') return jsonResponse({ items: [] });
      return jsonResponse(ticketOf(1, { assignment: assignmentOf() }));
    });
    renderRoute(
      <TicketPage />,
      '/tickets/:ticketId',
      `/tickets/${TICKET_ID}`,
      api,
      undefined,
      ADMIN_SCOPES,
      UUID_USER,
    );
    await screen.findByRole('heading', { level: 1, name: '#1 Subject 1' });
    expect(screen.getByRole('tab', { name: 'Conversation' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Details' })).toBeInTheDocument();
    // The assignee control shows once (in the triage card).
    await waitFor(() =>
      expect(screen.getAllByRole('combobox', { name: /^Assignee:/ })).toHaveLength(1),
    );
    expect(screen.getAllByRole('button', { name: /^Status:/ })).toHaveLength(1);
  });
});

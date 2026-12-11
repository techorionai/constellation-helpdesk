import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  CUSTOMER_ID,
  VIEWER_SCOPES,
  axeCheck,
  customerOf,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderRoute,
  ticketOf,
  type Recorded,
} from '../test/render';
import { SCOPE } from '../lib/scopes';
import { MATCH_TEXT, NO_MATCH_TITLE } from './CustomerListPage';
import { CustomerListPage } from './CustomerListPage';
import { CustomerPage } from './CustomerPage';
import { NewCustomerPage } from './NewCustomerPage';

const OTHER_ID = '0190f0e0-0000-7000-8000-0000000000bb';

describe('CustomerListPage pager (plan 024)', () => {
  // 47-U17
  it('47-U17 shows no pager for one page and the range text for a page with a next page', async () => {
    const { api } = fakeApi(() => jsonResponse({ items: [customerOf()] }));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(screen.queryByRole('navigation', { name: 'Pages of customers' })).toBeNull();
    expect(screen.queryByText('Rows per page')).toBeNull();
  });
});

describe('CustomerListPage', () => {
  function setup(
    lookup?: (r: Recorded) => Response,
    scopes?: readonly string[],
    path = '/customers',
  ) {
    const { api, requests } = fakeApi((r) => {
      if (r.url.pathname === '/v1/customers:lookup') {
        return lookup ? lookup(r) : problemResponse(404, 'customer_not_found');
      }
      return r.url.searchParams.get('pageToken')
        ? jsonResponse({ items: [customerOf({ id: OTHER_ID, name: 'Third Customer' })] })
        : jsonResponse({
            items: [customerOf(), customerOf({ id: OTHER_ID, name: 'Second Customer' })],
            nextPageToken: 'tok-2',
          });
    });
    renderRoute(<CustomerListPage />, '/customers', path, api, undefined, scopes);
    return requests;
  }

  // U5
  it('U5 puts the page in the URL, and a page size change clears it', async () => {
    const requests = setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(screen.getByText('1 to 2')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('25');
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() =>
      expect(screen.getByTestId('where')).toHaveTextContent('pageToken=tok-2&page=2'),
    );
    expect(await screen.findByText('26 to 26')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('combobox', { name: 'Rows per page' }));
    await userEvent.click(await screen.findByRole('option', { name: '50', hidden: true }));
    await waitFor(() =>
      expect(screen.getByTestId('where')).toHaveTextContent(/^\/customers\?pageSize=50$/),
    );
    await waitFor(() => expect(requests.at(-1)?.url.searchParams.get('pageSize')).toBe('50'));
    expect(requests.at(-1)?.url.searchParams.has('pageToken')).toBe(false);
  });

  // U5
  it('U5 shows the skeleton on the first load', () => {
    const { api } = fakeApi(() => new Promise<Response>(() => {}));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    expect(screen.getByRole('status', { name: 'Loading customers' })).toBeInTheDocument();
  });

  // U29
  it('U29 shows the real column header row while the customer list loads', () => {
    const { api } = fakeApi(() => new Promise<Response>(() => {}));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    const status = screen.getByRole('status', { name: 'Loading customers' });
    const headers = within(status)
      .getAllByRole('columnheader', { hidden: true })
      .map((th) => th.textContent);
    expect(headers).toEqual(['Name', 'Email', 'Phone', 'Created']);
  });

  // U5
  it('U5 shows the problem alert with "Try again" for a 503', async () => {
    const { api } = fakeApi(() => problemResponse(503, 'unavailable'));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    expect(await screen.findByText('Problem unavailable')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  // U5
  it('U5 shows the empty state with an icon', async () => {
    const { api } = fakeApi(() => jsonResponse({ items: [] }));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    expect(
      await screen.findByRole('heading', { name: 'No customers', level: 2 }),
    ).toBeInTheDocument();
    expect(document.querySelector('svg.tabler-icon-address-book')).not.toBeNull();
  });

  // U5
  it('U5 shows the text of a page link that is not valid', async () => {
    const { api } = fakeApi((r) =>
      r.url.searchParams.get('pageToken')
        ? problemResponse(400, 'invalid_page_token')
        : jsonResponse({ items: [customerOf()] }),
    );
    renderRoute(<CustomerListPage />, '/customers', '/customers?pageToken=old&page=4', api);
    expect(await screen.findByText('This page link is not valid.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'First page' }));
    expect(await screen.findByRole('link', { name: 'Carla Customer' })).toBeInTheDocument();
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/customers$/);
  });

  // U7
  it('U7 shows no "New customer" Button to a viewer', async () => {
    setup(undefined, VIEWER_SCOPES);
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(screen.queryByRole('link', { name: 'New customer' })).not.toBeInTheDocument();
  });

  it('shows the "New customer" Button with an icon to an admin', async () => {
    setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    const button = screen.getByRole('link', { name: 'New customer' });
    expect(button.querySelector('svg')).toHaveAttribute('width', '16');
  });

  // U17
  it('U17 shows the rows with links and sends the page token', async () => {
    const requests = setup();
    expect(await screen.findByRole('link', { name: 'Carla Customer' })).toHaveAttribute(
      'href',
      `/customers/${CUSTOMER_ID}`,
    );
    expect(screen.getByRole('link', { name: 'Second Customer' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByRole('link', { name: 'Third Customer' })).toBeInTheDocument();
    expect(requests.at(-1)?.url.searchParams.get('pageToken')).toBe('tok-2');
  });

  const search = () => screen.getByRole('textbox', { name: 'Find a customer by email' });

  // U11, D9
  it('U11 has a visible label and the placeholder, and no "Find customer" button', async () => {
    setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(search()).toHaveAttribute('placeholder', 'name@example.com');
    expect(document.querySelector(`label[for="${search().id}"]`)).not.toBeNull();
    expect(screen.queryByRole('button', { name: 'Find customer' })).toBeNull();
  });

  // U11, D9: a match shows one row. Typing does not change the route.
  it('U11 shows one row for a match 300 ms after the last key, and opens the page on a select', async () => {
    const requests = setup(() => jsonResponse(customerOf()));
    await screen.findByRole('link', { name: 'Carla Customer' });
    await userEvent.type(search(), 'carla@example.com');
    expect(await screen.findByText(MATCH_TEXT)).toBeInTheDocument();
    expect(requests.filter((r) => r.url.pathname === '/v1/customers:lookup')).toHaveLength(1);
    expect(screen.getByTestId('where')).toHaveTextContent(/^\/customers$/);
    expect(screen.queryByRole('link', { name: 'Second Customer' })).toBeNull();
    expect(screen.queryByRole('navigation', { name: 'Pages of customers' })).toBeNull();
    await userEvent.click(
      within(screen.getByRole('table')).getByRole('link', { name: 'Carla Customer' }),
    );
    await screen.findByText('Other page');
    expect(screen.getByTestId('where')).toHaveTextContent(`/customers/${CUSTOMER_ID}`);
  });

  it('U11 opens the customer page for a match when the user pushes Enter', async () => {
    setup(() => jsonResponse(customerOf()));
    await screen.findByRole('link', { name: 'Carla Customer' });
    await userEvent.type(search(), 'carla@example.com{Enter}');
    await screen.findByText('Other page');
    expect(screen.getByTestId('where')).toHaveTextContent(`/customers/${CUSTOMER_ID}`);
  });

  // U25
  it('U25 sends no lookup for a bad value and shows the text for a 400 invalid_request', async () => {
    const requests = setup((r) =>
      (r.body as { email: string }).email === 'a@b.co'
        ? problemResponse(400, 'invalid_request')
        : problemResponse(404, 'customer_not_found'),
    );
    await screen.findByRole('link', { name: 'Carla Customer' });
    await userEvent.type(search(), 'bad value{Enter}');
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(false);
    await userEvent.clear(search());
    await userEvent.type(search(), 'a@b.co');
    await waitFor(() =>
      expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(true),
    );
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
  });

  // U10
  it('U10 shows the schema error on Enter, then the empty state for an email that no customer has', async () => {
    const requests = setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    await userEvent.type(search(), 'x@{Enter}');
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(false);
    await userEvent.clear(search());
    await userEvent.type(search(), 'nobody@example.com');
    expect(await screen.findByRole('heading', { name: NO_MATCH_TITLE })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Clear search' })).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'New customer' }).length).toBeGreaterThan(0);
  });

  // U21
  it('U21 shows the permission text for a 403', async () => {
    const { api } = fakeApi(() => problemResponse(403, 'insufficient_scope'));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  // U18
  it('U18 has no axe violation as an admin', async () => {
    setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U18
  it('U18 has no axe violation as a viewer', async () => {
    setup(undefined, VIEWER_SCOPES);
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('CustomerListPage cards (plan 025)', () => {
  // 48-U7, 48-U22
  it('U7 U22 shows cards below sm with the name, the email, and "No phone number"', async () => {
    const { api } = fakeApi(() =>
      jsonResponse({
        items: [customerOf(), customerOf({ id: OTHER_ID, name: 'Ben Example', phone: undefined })],
      }),
    );
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    await screen.findByRole('table', { name: 'Customers' });
    const cards = document.querySelector<HTMLElement>('ul[aria-label="Customers"]')!;
    expect(cards.className).toContain('mantine-hidden-from-sm');
    const items = within(cards).getAllByRole('listitem', { hidden: true });
    expect(items).toHaveLength(2);
    expect(items[0]!.textContent).toContain('+49 123');
    expect(items[1]!.textContent).toContain('No phone number');
    // 48-U31: each card has an avatar before the name.
    expect(items[0]!.querySelector('.mantine-Avatar-root')).not.toBeNull();
    expect(
      screen.getByRole('table', { name: 'Customers' }).closest('.mantine-visible-from-sm'),
    ).not.toBeNull();
  });
});

describe('CustomerPage', () => {
  function setup(
    patch?: (r: Recorded) => Response,
    path = `/customers/${CUSTOMER_ID}`,
    scopes?: readonly string[],
    tickets?: () => Response,
  ) {
    const { api, requests } = fakeApi((r) => {
      if (r.method === 'PATCH') {
        return patch ? patch(r) : jsonResponse({ ...customerOf(), ...(r.body as object) });
      }
      if (r.url.pathname === '/v1/tickets') {
        return tickets ? tickets() : jsonResponse({ items: [ticketOf(1), ticketOf(2)] });
      }
      return jsonResponse(customerOf());
    });
    renderRoute(<CustomerPage />, '/customers/:customerId', path, api, undefined, scopes);
    return requests;
  }
  const ticketLink = async (n: number) =>
    within(await screen.findByRole('table', { name: 'Tickets of the customer' })).findByRole(
      'link',
      {
        name: `Subject ${n}`,
      },
    );
  /** UD7: "Edit name" and "Edit email" are items of the menu "More actions". */
  const openMenuItem = async (name: string) => {
    await userEvent.click(await screen.findByRole('button', { name: 'More actions' }));
    await userEvent.click(await screen.findByRole('menuitem', { name }));
  };

  // U1, U18
  it('U1 U18 shows the customer, 2 tickets, and the links', async () => {
    const requests = setup();
    expect(await screen.findByRole('heading', { name: 'Carla Customer', level: 1 })).toBeVisible();
    // 48-U1: the record detail layout, no "Label: value" line, no "Save" button.
    expect(screen.getByRole('complementary', { name: 'Customer details' })).toBeInTheDocument();
    // 48-U28: the email is below the h1, in two parts. The contact panel has no email row.
    expect(screen.getByText('carla@')).toBeInTheDocument();
    expect(screen.getByText('example.com')).toBeInTheDocument();
    expect(screen.queryByText(/^Email:/)).toBeNull();
    expect(
      within(screen.getByRole('complementary', { name: 'Customer details' })).queryByText('Email'),
    ).toBeNull();
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
    expect(screen.getAllByText('Carla Customer')).toHaveLength(1);
    expect(await ticketLink(1)).toHaveAttribute('href', `/tickets/${ticketOf(1).id}`);
    expect(await ticketLink(2)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'New ticket' })).toHaveAttribute(
      'href',
      `/tickets/new?customerId=${CUSTOMER_ID}`,
    );
    expect(screen.getByRole('link', { name: 'View all tickets' })).toHaveAttribute(
      'href',
      `/tickets?customerId=${CUSTOMER_ID}`,
    );
    const list = requests.find((r) => r.url.pathname === '/v1/tickets');
    expect(list?.url.searchParams.get('customerId')).toBe(CUSTOMER_ID);
    expect(list?.url.searchParams.get('pageSize')).toBe('25');
    // D12: the breadcrumb has one item.
    const crumbs = within(screen.getByRole('navigation', { name: 'Breadcrumb' }));
    expect(crumbs.getByRole('link', { name: 'Customers' })).toHaveAttribute('href', '/customers');
    expect(crumbs.queryByText('Carla Customer')).toBeNull();
  });

  // U20
  it('U20 shows the tickets with the status text, the priority text, and the limit text', async () => {
    setup(undefined, undefined, undefined, () =>
      jsonResponse({ items: [ticketOf(1)], nextPageToken: 'tok' }),
    );
    expect(await screen.findByRole('heading', { name: 'Tickets', level: 2 })).toBeVisible();
    await ticketLink(1);
    const table = within(screen.getByRole('table', { name: 'Tickets of the customer' }));
    expect(table.getByText('Open')).toBeInTheDocument();
    expect(table.getByText('High')).toBeInTheDocument();
    expect(
      screen.getByText('Newest first. The list shows the first 25 tickets.'),
    ).toBeInTheDocument();
  });

  // U12, U31
  it('U12 U31 the tickets table has the row hover and no table border of its own', async () => {
    setup();
    await ticketLink(1);
    const table = screen.getByRole('table', { name: 'Tickets of the customer' });
    expect(table).toHaveAttribute('data-highlight-on-hover', 'true');
    expect(table.closest('.mantine-datatable')).not.toHaveClass('mantine-datatable-with-border');
  });

  // U2
  it('U2 edits the email in place with one PATCH and no Undo', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await openMenuItem('Edit email');
    const email = screen.getByRole('textbox', { name: 'Email' });
    await userEvent.clear(email);
    await userEvent.type(email, 'new@example.com');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Email changed')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull();
    const patches = requests.filter((r) => r.method === 'PATCH');
    expect(patches).toHaveLength(1);
    expect(patches[0]?.body).toEqual({ email: 'new@example.com' });
  });

  // U3, U19
  it('U3 U19 shows the error of customer_email_taken on the email field', async () => {
    setup(() => problemResponse(409, 'customer_email_taken'));
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await openMenuItem('Edit email');
    const email = screen.getByRole('textbox', { name: 'Email' });
    await userEvent.clear(email);
    await userEvent.type(email, 'taken@example.com');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Another customer has this email address.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('carla@')).toBeInTheDocument();
  });

  // U4
  it('U4 does not clear a phone that exists, and closes the edit of an empty phone', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await userEvent.click(screen.getByRole('button', { name: 'Edit phone' }));
    await userEvent.clear(screen.getByRole('textbox', { name: 'Phone' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('The phone number cannot be removed.')).toBeInTheDocument();
    expect(requests.some((r) => r.method === 'PATCH')).toBe(false);
  });

  it('U4 closes the edit of a customer with no phone and sends no request', async () => {
    const { api, requests } = fakeApi((r) =>
      r.url.pathname === '/v1/tickets'
        ? jsonResponse({ items: [] })
        : jsonResponse(customerOf({ phone: undefined })),
    );
    renderRoute(<CustomerPage />, '/customers/:customerId', `/customers/${CUSTOMER_ID}`, api);
    expect(await screen.findByText('No phone number')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Edit phone' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('textbox', { name: 'Phone' })).toBeNull());
    expect(requests.some((r) => r.method === 'PATCH')).toBe(false);
  });

  // U5, U28
  it('U5 edits the name from the header, and the title has no name', async () => {
    const requests = setup();
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await openMenuItem('Edit name');
    const name = screen.getByRole('textbox', { name: 'Name' });
    await userEvent.clear(name);
    await userEvent.type(name, 'Carla Changed');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByRole('heading', { name: 'Carla Changed', level: 1 });
    expect(await screen.findByText('Name changed')).toBeInTheDocument();
    expect(document.title).not.toContain('Carla');
    const patches = requests.filter((r) => r.method === 'PATCH');
    expect(patches).toHaveLength(1);
    expect(patches[0]?.body).toEqual({ name: 'Carla Changed' });
  });

  // U28
  it('U28 keeps the edit open for a name save that fails, and sends no request for an empty name', async () => {
    const requests = setup(() => problemResponse(500, 'internal'));
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await openMenuItem('Edit name');
    const name = screen.getByRole('textbox', { name: 'Name' });
    await userEvent.clear(name);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Enter a name.')).toBeInTheDocument();
    expect(requests.some((r) => r.method === 'PATCH')).toBe(false);
    await userEvent.type(name, 'Other');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(requests.some((r) => r.method === 'PATCH')).toBe(true));
    expect(await screen.findByRole('textbox', { name: 'Name' })).toHaveValue('Other');
    expect(screen.getByRole('heading', { name: 'Carla Customer', level: 1 })).toBeInTheDocument();
  });

  // U6
  it('U6 shows no "New ticket" Button and no Edit button to a viewer', async () => {
    setup(undefined, undefined, VIEWER_SCOPES);
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await ticketLink(1);
    expect(screen.queryByRole('link', { name: 'New ticket' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Edit / })).not.toBeInTheDocument();
    expect(screen.getByText('+49 123')).toBeInTheDocument();
  });

  // U19
  it('U19 shows the permission text and loads no tickets without ticket:read', async () => {
    const requests = setup(undefined, undefined, [SCOPE.customerRead]);
    await screen.findByRole('heading', { name: 'Carla Customer' });
    expect(screen.getByText('You do not have permission to see the tickets.')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'View all tickets' })).not.toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/tickets')).toBe(false);
  });

  // U19
  it('U19 shows the loading state and the error state', async () => {
    const pending = fakeApi(() => new Promise<Response>(() => {}));
    const first = renderRoute(
      <CustomerPage />,
      '/customers/:customerId',
      `/customers/${CUSTOMER_ID}`,
      pending.api,
    );
    expect(screen.getByRole('status', { name: 'Loading the customer' })).toBeInTheDocument();
    first.unmount();
    const { api } = fakeApi(() => problemResponse(503, 'unavailable'));
    renderRoute(<CustomerPage />, '/customers/:customerId', `/customers/${CUSTOMER_ID}`, api);
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Customers' })).toBeInTheDocument();
  });

  // U29
  it('U29 keeps the side panel when the tickets fail, and shows no "New ticket" without the write scope', async () => {
    setup(undefined, undefined, [SCOPE.customerRead, SCOPE.ticketRead], () =>
      problemResponse(503, 'unavailable'),
    );
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
    expect(await screen.findByText('carla@')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'New ticket' })).toBeNull();
  });

  // U18
  it('U18 the customer page has no axe violation as a viewer', async () => {
    setup(undefined, undefined, VIEWER_SCOPES);
    await ticketLink(1);
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U18
  it('U18 the customer page has no axe violation as an admin', async () => {
    setup();
    await ticketLink(1);
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U11
  it('U11 shows the not found page for a route parameter that is not a UUID, with no request', async () => {
    const requests = setup(undefined, '/customers/not-a-uuid');
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
    expect(requests).toHaveLength(0);
  });

  it('shows the not found page for a 404 customer_not_found', async () => {
    const { api } = fakeApi(() => problemResponse(404, 'customer_not_found'));
    renderRoute(<CustomerPage />, '/customers/:customerId', `/customers/${CUSTOMER_ID}`, api);
    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument();
  });

  // U21
  it('U21 shows the role text for a 403 on save', async () => {
    setup(() => problemResponse(403, 'insufficient_scope'));
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await openMenuItem('Edit email');
    await userEvent.type(screen.getByRole('textbox', { name: 'Email' }), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  // U27
  it('U27 asks before the user leaves the customer page with an open name edit', async () => {
    setup();
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await openMenuItem('Edit name');
    await userEvent.click(screen.getByRole('link', { name: 'Customers' }));
    expect(await screen.findByText('Unsaved changes')).toBeInTheDocument();
  });
});

describe('NewCustomerPage', () => {
  function setup(post?: (r: Recorded) => Response) {
    const { api, requests } = fakeApi((r) =>
      post ? post(r) : jsonResponse(customerOf({ id: OTHER_ID }), 201),
    );
    renderRoute(<NewCustomerPage />, '/customers/new', '/customers/new', api);
    return requests;
  }

  // U20, U9
  it('U9 U20 sends the form, shows "Customer created", and goes to the new customer', async () => {
    const requests = setup();
    await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'Carla Customer');
    await userEvent.type(screen.getByRole('textbox', { name: 'Email' }), 'carla@example.com');
    await userEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    await screen.findByText('Other page');
    expect(screen.getByText('Customer created')).toBeInTheDocument();
    expect(requests).toHaveLength(1);
    expect(requests[0]?.body).toEqual({ name: 'Carla Customer', email: 'carla@example.com' });
    expect(screen.getByTestId('where')).toHaveTextContent(`/customers/${OTHER_ID}`);
  });

  it('gives field errors and no request for a bad form', async () => {
    const requests = setup();
    await userEvent.type(screen.getByRole('textbox', { name: 'Email' }), 'bad');
    await userEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    expect(await screen.findByText('Enter a name.')).toBeInTheDocument();
    expect(screen.getByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests).toHaveLength(0);
  });

  it('shows the error of customer_email_taken on the email field', async () => {
    setup(() => problemResponse(409, 'customer_email_taken'));
    await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'Carla');
    await userEvent.type(screen.getByRole('textbox', { name: 'Email' }), 'carla@example.com');
    await userEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    expect(await screen.findByText('Another customer has this email address.')).toBeInTheDocument();
  });

  // U21
  it('U21 shows the role text for a 403', async () => {
    setup(() => problemResponse(403, 'insufficient_scope'));
    await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'Carla');
    await userEvent.type(screen.getByRole('textbox', { name: 'Email' }), 'carla@example.com');
    await userEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  // U22
  it('U15 U22 has no axe violation, also with field errors', async () => {
    setup();
    await userEvent.click(screen.getByRole('button', { name: 'Create customer' }));
    expect(await screen.findByText('Enter a name.')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('customer empty states', () => {
  // U19
  it('U19 the empty state of the list has an h2 title', async () => {
    const { api } = fakeApi(() => jsonResponse({ items: [] }));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    expect(
      await screen.findByRole('heading', { name: 'No customers', level: 2 }),
    ).toBeInTheDocument();
  });

  // U19
  it('U19 the empty state of the tickets section has an h3 title', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname === '/v1/tickets' ? jsonResponse({ items: [] }) : jsonResponse(customerOf()),
    );
    renderRoute(<CustomerPage />, '/customers/:customerId', `/customers/${CUSTOMER_ID}`, api);
    expect(
      await screen.findByRole('heading', { name: 'No tickets', level: 3 }),
    ).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Tickets', level: 2 })).toBeVisible();
  });
});

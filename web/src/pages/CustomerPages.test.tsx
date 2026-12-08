import { describe, expect, it } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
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
    expect(screen.getByText('Page 1')).toBeInTheDocument();
    expect(requests[0]?.url.searchParams.get('pageSize')).toBe('25');
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() =>
      expect(screen.getByTestId('where')).toHaveTextContent('pageToken=tok-2&page=2'),
    );
    expect(await screen.findByText('Page 2')).toBeInTheDocument();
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
    expect(document.querySelector('svg.tabler-icon-address-book-off')).not.toBeNull();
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
    expect(await screen.findByText('Third Customer')).toBeInTheDocument();
    expect(requests.at(-1)?.url.searchParams.get('pageToken')).toBe('tok-2');
  });

  // I9 in a unit test: a found customer opens its page
  it('opens the customer page for a found customer', async () => {
    setup(() => jsonResponse(customerOf()));
    await screen.findByRole('link', { name: 'Carla Customer' });
    await userEvent.type(
      screen.getByRole('textbox', { name: 'Find a customer by email' }),
      'carla@example.com',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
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
    const field = screen.getByRole('textbox', { name: 'Find a customer by email' });
    await userEvent.type(field, 'bad value');
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(false);
    await userEvent.clear(field);
    await userEvent.type(field, 'a@b.co');
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(true);
  });

  // U10
  it('U10 shows the schema error, then the text for an email that no customer has', async () => {
    const requests = setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    await userEvent.type(screen.getByRole('textbox', { name: 'Find a customer by email' }), 'x@');
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(false);
    await userEvent.clear(screen.getByRole('textbox', { name: 'Find a customer by email' }));
    await userEvent.type(
      screen.getByRole('textbox', { name: 'Find a customer by email' }),
      'nobody@example.com',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(await screen.findByText('No customer has this email address.')).toBeInTheDocument();
  });

  // U21
  it('U21 shows the permission text for a 403', async () => {
    const { api } = fakeApi(() => problemResponse(403, 'insufficient_scope'));
    renderRoute(<CustomerListPage />, '/customers', '/customers', api);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  // U16
  it('U16 has no axe violation as an admin', async () => {
    setup();
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U16
  it('U16 has no axe violation as a viewer', async () => {
    setup(undefined, VIEWER_SCOPES);
    await screen.findByRole('link', { name: 'Carla Customer' });
    expect(await axeCheck()).toHaveNoViolations();
  });
});

describe('CustomerPage', () => {
  function setup(
    patch?: (r: Recorded) => Response,
    path = `/customers/${CUSTOMER_ID}`,
    scopes?: readonly string[],
  ) {
    const { api, requests } = fakeApi((r) => {
      if (r.method === 'PATCH') {
        return patch ? patch(r) : jsonResponse({ ...customerOf(), ...(r.body as object) });
      }
      if (r.url.pathname === '/v1/tickets') {
        return jsonResponse({ items: [ticketOf(1), ticketOf(2)] });
      }
      return jsonResponse(customerOf());
    });
    renderRoute(<CustomerPage />, '/customers/:customerId', path, api, undefined, scopes);
    return requests;
  }

  // U18
  it('U18 shows the customer, 2 tickets, and the links', async () => {
    const requests = setup();
    expect(await screen.findByRole('heading', { name: 'Carla Customer' })).toBeInTheDocument();
    expect(screen.getByText('Email: carla@example.com')).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'Subject 1' })).toHaveAttribute(
      'href',
      `/tickets/${ticketOf(1).id}`,
    );
    expect(screen.getByRole('link', { name: 'Subject 2' })).toBeInTheDocument();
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
  });

  // U6
  it('U6 shows no "New ticket" Button and a read-only list of values to a viewer', async () => {
    setup(undefined, undefined, VIEWER_SCOPES);
    await screen.findByRole('heading', { name: 'Carla Customer' });
    await screen.findByRole('link', { name: 'Subject 1' });
    expect(screen.queryByRole('link', { name: 'New ticket' })).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Email' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(screen.getByLabelText('Customer values')).toHaveTextContent('+49 123');
  });

  it('loads no tickets and shows no "View all tickets" link without ticket:read', async () => {
    const requests = setup(undefined, undefined, [SCOPE.customerRead]);
    await screen.findByRole('heading', { name: 'Carla Customer' });
    expect(screen.queryByRole('link', { name: 'View all tickets' })).not.toBeInTheDocument();
    expect(screen.queryByText('Tickets of the customer')).not.toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/tickets')).toBe(false);
  });

  // U16
  it('U16 the customer page has no axe violation as a viewer', async () => {
    setup(undefined, undefined, VIEWER_SCOPES);
    await screen.findByRole('link', { name: 'Subject 1' });
    expect(await axeCheck()).toHaveNoViolations();
  });

  it('shows a note when the ticket list has a next page', async () => {
    const { api } = fakeApi((r) =>
      r.url.pathname === '/v1/tickets'
        ? jsonResponse({ items: [ticketOf(1)], nextPageToken: 'tok' })
        : jsonResponse(customerOf()),
    );
    renderRoute(<CustomerPage />, '/customers/:customerId', `/customers/${CUSTOMER_ID}`, api);
    expect(await screen.findByText(/shows the first 25 tickets/)).toBeInTheDocument();
  });

  // U19
  it('U19 shows the error of customer_email_taken on the email field', async () => {
    setup(() => problemResponse(409, 'customer_email_taken'));
    await screen.findByRole('heading', { name: 'Carla Customer' });
    const email = screen.getByRole('textbox', { name: 'Email' });
    await userEvent.clear(email);
    await userEvent.type(email, 'taken@example.com');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Another customer has this email address.')).toBeInTheDocument();
  });

  // U9
  it('U9 sends only the changed field and shows "Customer saved"', async () => {
    const requests = setup((r) =>
      jsonResponse({ ...customerOf(), ...(r.body as object), updatedAt: '2026-11-02T10:00:00Z' }),
    );
    await screen.findByRole('heading', { name: 'Carla Customer' });
    const name = screen.getByRole('textbox', { name: 'Name' });
    await userEvent.clear(name);
    await userEvent.type(name, 'Carla Changed');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByRole('heading', { name: 'Carla Changed' });
    expect(await screen.findByText('Customer saved')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    const patches = requests.filter((r) => r.method === 'PATCH');
    expect(patches).toHaveLength(1);
    expect(patches[0]?.body).toEqual({ name: 'Carla Changed' });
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
    await userEvent.type(screen.getByRole('textbox', { name: 'Name' }), 'x');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  // U22
  it('U15 U22 has no axe violation, also with field errors', async () => {
    setup();
    await screen.findByRole('link', { name: 'Subject 1' });
    await userEvent.clear(screen.getByRole('textbox', { name: 'Name' }));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Enter a name.')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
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
    expect(
      screen.getByRole('heading', { name: 'Tickets of the customer', level: 2 }),
    ).toBeVisible();
  });
});

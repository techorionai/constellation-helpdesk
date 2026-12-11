import { describe, expect, it, vi } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  CUSTOMER_ID,
  TICKET_ID,
  axeCheck,
  customerOf,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderRoute,
  testQueryClient,
  ticketOf,
  type Recorded,
} from '../test/render';
import { ticketKeys } from '../api/tickets';
import { NewTicketPage } from './NewTicketPage';

function setup(
  path = '/tickets/new',
  post?: (r: Recorded) => Response,
  queryClient = testQueryClient(),
) {
  const { api, requests } = fakeApi((r) => {
    if (r.url.pathname === '/v1/customers:lookup') {
      return (r.body as { email: string }).email === 'carla@example.com'
        ? jsonResponse(customerOf())
        : problemResponse(404, 'customer_not_found');
    }
    if (r.url.pathname === '/v1/customers') return jsonResponse({ items: [customerOf()] });
    if (r.url.pathname.startsWith('/v1/customers/')) return jsonResponse(customerOf());
    return post ? post(r) : jsonResponse(ticketOf(1, { id: TICKET_ID }), 201);
  });
  renderRoute(<NewTicketPage />, '/tickets/new', path, api, queryClient);
  return requests;
}

const posts = (requests: Recorded[]) =>
  requests.filter((r) => r.method === 'POST' && r.url.pathname === '/v1/tickets');

async function chooseCustomer() {
  await userEvent.click(screen.getByRole('combobox', { name: 'Customer' }));
  await userEvent.click(
    await screen.findByRole('option', { name: /^Carla Customer/, hidden: true }),
  );
}

describe('NewTicketPage', () => {
  // U12
  it('U12 gives a field error and no request for an empty subject', async () => {
    const requests = setup();
    await chooseCustomer();
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('Enter a subject.')).toBeInTheDocument();
    expect(posts(requests)).toHaveLength(0);
  });

  // U13
  it('U13 sends the form and goes to the new ticket', async () => {
    const requests = setup();
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'Printer is broken');
    await userEvent.type(screen.getByRole('textbox', { name: 'Description' }), 'No paper');
    await chooseCustomer();
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    await screen.findByText('Other page');
    expect(posts(requests)).toHaveLength(1);
    expect(posts(requests)[0]?.body).toEqual({
      subject: 'Printer is broken',
      description: 'No paper',
      priority: 'normal',
      customerId: CUSTOMER_ID,
    });
    expect(screen.getByTestId('where')).toHaveTextContent(`/tickets/${TICKET_ID}`);
  });

  // U14
  it('U14 shows the error of customer_unknown on the customer field', async () => {
    setup('/tickets/new', () => problemResponse(422, 'customer_unknown'));
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'A subject');
    await chooseCustomer();
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('This customer does not exist.')).toBeInTheDocument();
  });

  // U27
  it('U27 the option shows the name and the email, and the value shows the name only', async () => {
    setup();
    await userEvent.click(screen.getByRole('combobox', { name: 'Customer' }));
    const option = await screen.findByRole('option', { name: /^Carla Customer/, hidden: true });
    expect(option).toHaveTextContent('Carla Customer');
    expect(option).toHaveTextContent('carla@example.com');
    await userEvent.click(option);
    expect(screen.getByRole('combobox', { name: 'Customer' })).toHaveValue('Carla Customer');
  });

  // U27, R16
  it('U27 R16 the customer field in the error state keeps the placeholder color rule', async () => {
    setup();
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'A subject');
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('Choose a customer.')).toBeInTheDocument();
    const input = screen.getByRole('combobox', { name: 'Customer' });
    expect(input).toHaveAttribute('data-error', 'true');
    expect(input.className).toContain('keepPlaceholder');
  });

  // R20
  it('R20 the email lookup is one row with a field and a button that share the width rule', () => {
    setup();
    const field = screen.getByRole('textbox', { name: 'Find a customer by email' });
    const row = field.closest('[class*="lookupField"]')!.parentElement!;
    expect(row.className).toContain('lookup');
    expect(row.querySelector('button[class*="lookupButton"]')).toHaveTextContent('Find customer');
  });

  // U15
  it('U15 sets the customer from the query string', async () => {
    setup(`/tickets/new?customerId=${CUSTOMER_ID}`);
    expect(await screen.findByDisplayValue('Carla Customer')).toBeInTheDocument();
  });

  // U16
  it('U16 finds a customer by exact email, and shows the text for a 404', async () => {
    setup();
    await userEvent.type(
      screen.getByRole('textbox', { name: 'Find a customer by email' }),
      'nobody@example.com',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(await screen.findByText('No customer has this email address.')).toBeInTheDocument();
    await userEvent.clear(screen.getByRole('textbox', { name: 'Find a customer by email' }));
    await userEvent.type(
      screen.getByRole('textbox', { name: 'Find a customer by email' }),
      'carla@example.com',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(
      await screen.findByText('Found: Carla Customer (carla@example.com)'),
    ).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Customer' })).toHaveValue('Carla Customer');
  });

  // U24
  it('U24 accepts a subject of 200 characters and refuses 201 characters', async () => {
    const requests = setup();
    await chooseCustomer();
    const subject = screen.getByRole('textbox', { name: 'Subject' });
    await userEvent.click(subject);
    await userEvent.paste('a'.repeat(201));
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(
      await screen.findByText('The subject has a maximum of 200 characters.'),
    ).toBeInTheDocument();
    expect(posts(requests)).toHaveLength(0);
    await userEvent.clear(subject);
    await userEvent.click(subject);
    await userEvent.paste('a'.repeat(200));
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    await screen.findByText('Other page');
    expect(posts(requests)).toHaveLength(1);
  });

  // U25
  it('U25 sends no lookup for a value that is not a plain email address', async () => {
    const requests = setup();
    await userEvent.type(screen.getByRole('textbox', { name: 'Find a customer by email' }), 'bad');
    await userEvent.click(screen.getByRole('button', { name: 'Find customer' }));
    expect(await screen.findByText('Enter a valid email address.')).toBeInTheDocument();
    expect(requests.some((r) => r.url.pathname === '/v1/customers:lookup')).toBe(false);
  });

  // U28
  it('U28 leaves the customer field empty for a customerId that is not a UUID', async () => {
    const requests = setup('/tickets/new?customerId=not-a-uuid');
    await screen.findByRole('combobox', { name: 'Customer' });
    expect(screen.getByRole('combobox', { name: 'Customer' })).toHaveValue('');
    expect(requests.every((r) => !r.url.href.includes('not-a-uuid'))).toBe(true);
  });

  // U21
  it('U21 shows the role text for a 403 on create', async () => {
    setup('/tickets/new', () => problemResponse(403, 'insufficient_scope'));
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'A subject');
    await chooseCustomer();
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  // U22
  it('U15 U22 has no axe violation, also with field errors', async () => {
    setup();
    await screen.findByRole('combobox', { name: 'Customer' });
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('Enter a subject.')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U1
  it('U1 shows the subject error on blur, and the length error on submit with no request', async () => {
    const requests = setup();
    const subject = screen.getByRole('textbox', { name: 'Subject' });
    await userEvent.click(subject);
    await userEvent.tab();
    expect(await screen.findByText('Enter a subject.')).toBeInTheDocument();
    await chooseCustomer();
    await userEvent.click(subject);
    // 201 code points: each emoji is 2 UTF-16 units and 1 code point.
    await userEvent.paste('\u{1F600}'.repeat(201));
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(
      await screen.findByText('The subject has a maximum of 200 characters.'),
    ).toBeInTheDocument();
    expect(posts(requests)).toHaveLength(0);
  });

  // U2
  it('U2 shows the field error of a 422 under the subject and no notification', async () => {
    setup('/tickets/new', () =>
      problemResponse(422, 'validation_failed', {
        errors: [{ field: '/subject', code: 'x', message: 'The server rejects this subject.' }],
      }),
    );
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'A subject');
    await chooseCustomer();
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('The server rejects this subject.')).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Subject' })).toHaveAttribute(
      'aria-invalid',
      'true',
    );
    expect(screen.queryByText('Ticket created')).toBeNull();
  });

  // U3
  it('U3 shows "Ticket created", goes to the ticket, and loads the lists again', async () => {
    const queryClient = testQueryClient();
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries');
    setup('/tickets/new', undefined, queryClient);
    await userEvent.type(screen.getByRole('textbox', { name: 'Subject' }), 'Printer is broken');
    await chooseCustomer();
    await userEvent.click(screen.getByRole('button', { name: 'Create ticket' }));
    expect(await screen.findByText('Ticket created')).toBeInTheDocument();
    expect(screen.getByTestId('where')).toHaveTextContent(`/tickets/${TICKET_ID}`);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ticketKeys.lists() });
  });
});

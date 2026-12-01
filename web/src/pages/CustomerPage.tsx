import { useState, type FormEvent } from 'react';
import { Anchor, Badge, Button, Group, Stack, Table, Text, TextInput } from '@mantine/core';
import { Link, useParams } from 'react-router';
import { EmptyState, LoadingState, PageHeader } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import { isNotFound, problemToForm, type FormErrors } from '../api/problemToForm';
import { useApi } from '../api/useApi';
import type { components } from '../api/schema';
import { FormMessage, LoadError, formatTime } from '../components/messages';
import { checkEmail, checkName, checkPhone, compact, isUuid } from '../forms/validate';
import { NotFound } from './NotFound';

type Customer = components['schemas']['Customer'];
type CustomerUpdate = components['schemas']['CustomerUpdate'];

const FIELDS = ['name', 'email', 'phone'];

/** The customer page at /customers/:customerId. */
export function CustomerPage({ api }: { api: Api }) {
  const { customerId } = useParams();
  if (!isUuid(customerId)) return <NotFound />;
  return <CustomerView api={api} customerId={customerId} />;
}

function CustomerView({ api, customerId }: { api: Api; customerId: string }) {
  const customer = useApi(`customer:${customerId}`, (signal) =>
    settle(api.GET('/v1/customers/{customerId}', { params: { path: { customerId } }, signal })),
  );
  const tickets = useApi(`customer-tickets:${customerId}`, (signal) =>
    settle(api.GET('/v1/tickets', { params: { query: { customerId, pageSize: 50 } }, signal })),
  );

  if (customer.state.kind === 'loading' || customer.state.kind === 'idle') {
    return <LoadingState text="Loading the customer" />;
  }
  if (customer.state.kind === 'error') {
    return isNotFound(customer.state.problem) ? (
      <NotFound />
    ) : (
      <LoadError problem={customer.state.problem} />
    );
  }
  const data = customer.state.data;

  let ticketBody;
  if (tickets.state.kind === 'loading' || tickets.state.kind === 'idle') {
    ticketBody = <LoadingState text="Loading the tickets" />;
  } else if (tickets.state.kind === 'error') {
    ticketBody = <LoadError problem={tickets.state.problem} />;
  } else if (tickets.state.data.items.length === 0) {
    ticketBody = <EmptyState title="No tickets" text="This customer has no ticket." />;
  } else {
    ticketBody = (
      <Table.ScrollContainer minWidth={500}>
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Number</Table.Th>
              <Table.Th>Subject</Table.Th>
              <Table.Th>Status</Table.Th>
              <Table.Th>Priority</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {tickets.state.data.items.map((ticket) => (
              <Table.Tr key={ticket.id}>
                <Table.Td>{ticket.number}</Table.Td>
                <Table.Td>
                  <Anchor component={Link} to={`/tickets/${ticket.id}`}>
                    {ticket.subject}
                  </Anchor>
                </Table.Td>
                <Table.Td>
                  <Badge variant="light">{ticket.status}</Badge>
                </Table.Td>
                <Table.Td>{ticket.priority}</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    );
    if (tickets.state.data.nextPageToken) {
      ticketBody = (
        <>
          {ticketBody}
          <Text role="status" mt="xs">
            This list shows the first 50 tickets. Use the link "All tickets of this customer" to see
            all tickets.
          </Text>
        </>
      );
    }
  }

  return (
    <>
      <PageHeader
        title={data.name}
        actions={
          <Button component={Link} to={`/tickets/new?customerId=${data.id}`}>
            New ticket
          </Button>
        }
      />
      <Stack gap="xs" mb="lg">
        <Text>Email: {data.email}</Text>
        <Text>Phone: {data.phone ?? 'No phone number.'}</Text>
        <Text>Created: {formatTime(data.createdAt)}</Text>
        <Text>Changed: {formatTime(data.updatedAt)}</Text>
      </Stack>
      <CustomerForm key={data.updatedAt} api={api} customer={data} onSaved={customer.setData} />
      <Group justify="space-between" mt="xl" mb="sm">
        <Text fw={600} component="h2">
          Tickets of the customer
        </Text>
        <Anchor component={Link} to={`/tickets?customerId=${data.id}`}>
          All tickets of this customer
        </Anchor>
      </Group>
      {ticketBody}
    </>
  );
}

function CustomerForm({
  api,
  customer,
  onSaved,
}: {
  api: Api;
  customer: Customer;
  onSaved: (customer: Customer) => void;
}) {
  const [name, setName] = useState(customer.name);
  const [email, setEmail] = useState(customer.email);
  const [phone, setPhone] = useState(customer.phone ?? '');
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [saving, setSaving] = useState(false);

  const body: CustomerUpdate = {};
  if (name !== customer.name) body.name = name;
  if (email !== customer.email) body.email = email;
  if (phone !== (customer.phone ?? '') && phone !== '') body.phone = phone;
  const changed = Object.keys(body).length > 0 || phone !== (customer.phone ?? '');

  const clientErrors = compact({
    name: checkName(name),
    email: checkEmail(email),
    phone: checkPhone(phone, customer.phone !== undefined),
  });
  const fieldError = (field: string) =>
    (shown ? clientErrors[field] : undefined) ?? errors?.fields[field];

  async function submit(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (!changed || Object.keys(clientErrors).length > 0) return;
    setSaving(true);
    setErrors(null);
    const result = await settle(
      api.PATCH('/v1/customers/{customerId}', {
        params: { path: { customerId: customer.id } },
        body,
      }),
    );
    setSaving(false);
    if (result.ok) onSaved(result.data);
    else setErrors(problemToForm(result.problem, { fields: FIELDS }));
  }

  return (
    <form onSubmit={(e) => void submit(e)} noValidate aria-label="Change the customer">
      <Stack>
        <TextInput
          label="Name"
          value={name}
          onChange={(e) => setName(e.currentTarget.value)}
          error={fieldError('name')}
        />
        <TextInput
          label="Email"
          value={email}
          onChange={(e) => setEmail(e.currentTarget.value)}
          error={fieldError('email')}
        />
        <TextInput
          label="Phone"
          value={phone}
          onChange={(e) => setPhone(e.currentTarget.value)}
          error={fieldError('phone')}
        />
        <FormMessage errors={errors} />
        <Group>
          <Button type="submit" disabled={!changed || saving} loading={saving}>
            Save
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

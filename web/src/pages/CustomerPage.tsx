import { useState } from 'react';
import {
  Anchor,
  Badge,
  Button,
  EmptyState,
  Group,
  Stack,
  Table,
  Text,
  TextInput,
} from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { Link, useParams } from 'react-router';
import { IconTicket } from '@tabler/icons-react';
import {
  ICON_STROKE_LG,
  ICON_XL,
  LoadingState,
  PageHeader,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import {
  useCustomer,
  useUpdateCustomer,
  type Customer,
  type CustomerUpdate,
} from '../api/customers';
import { applyProblem, isNotFound, type FormErrors } from '../api/problemToForm';
import { useTickets } from '../api/tickets';
import { FormMessage, LoadError } from '../components/messages';
import { TableSkeleton } from '../components/TableSkeleton';
import { DateTime } from '../components/Time';
import { customerUpdateSchema, type CustomerUpdateValues } from '../forms/schemas';
import { isUuid } from '../lib/ids';
import { notifySuccess } from '../lib/notify';
import { NotFound } from './NotFound';

const FIELDS = ['name', 'email', 'phone'];
const TICKET_PAGE_SIZE = 50;

/** The customer page at /customers/:customerId. */
export function CustomerPage() {
  const { customerId } = useParams();
  if (!isUuid(customerId)) return <NotFound />;
  return <CustomerView key={customerId} customerId={customerId} />;
}

function CustomerView({ customerId }: { customerId: string }) {
  const customer = useCustomer(customerId);
  const tickets = useTickets({ customerId, pageSize: TICKET_PAGE_SIZE });

  if (customer.isPending) return <LoadingState text="Loading the customer" />;
  if (customer.isError) {
    return isNotFound(customer.error) ? (
      <NotFound />
    ) : (
      <LoadError problem={customer.error} onRetry={() => void customer.refetch()} />
    );
  }
  const data = customer.data;

  let ticketBody;
  if (tickets.isPending) {
    ticketBody = <TableSkeleton label="Loading the tickets" rows={3} />;
  } else if (tickets.isError) {
    ticketBody = <LoadError problem={tickets.error} onRetry={() => void tickets.refetch()} />;
  } else if (tickets.data.items.length === 0) {
    ticketBody = (
      <EmptyState icon={<IconTicket size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={3}>No tickets</EmptyState.Title>
        <EmptyState.Description>This customer has no ticket.</EmptyState.Description>
      </EmptyState>
    );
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
            {tickets.data.items.map((ticket) => (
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
    if (tickets.data.nextPageToken) {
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
        <Text>
          Created: <DateTime value={data.createdAt} />
        </Text>
        <Text>
          Changed: <DateTime value={data.updatedAt} />
        </Text>
      </Stack>
      {/* A new `updatedAt` makes a new form with the new values. The dirty state starts again. */}
      <CustomerForm key={data.updatedAt} customer={data} />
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

/** The request body has only the changed fields. An empty phone number is never sent. */
function changes(values: CustomerUpdateValues, customer: Customer): CustomerUpdate {
  const body: CustomerUpdate = {};
  if (values.name !== customer.name) body.name = values.name;
  if (values.email !== customer.email) body.email = values.email;
  if (values.phone !== (customer.phone ?? '') && values.phone !== '') body.phone = values.phone;
  return body;
}

function CustomerForm({ customer }: { customer: Customer }) {
  const update = useUpdateCustomer();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const [changed, setChanged] = useState(false);
  const form = useForm<CustomerUpdateValues>({
    mode: 'uncontrolled',
    initialValues: { name: customer.name, email: customer.email, phone: customer.phone ?? '' },
    validate: schemaResolver(customerUpdateSchema(customer.phone !== undefined), { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values) =>
      setChanged(
        Object.keys(changes(values, customer)).length > 0 ||
          values.phone !== (customer.phone ?? ''),
      ),
  });

  function submit(values: CustomerUpdateValues) {
    if (!changed) return;
    setGeneral(null);
    // A success changes `updatedAt`, so a new form replaces this one. `mutateAsync` still resolves
    // after the unmount. The callbacks of `mutate` do not run after it.
    void update.mutateAsync({ id: customer.id, body: changes(values, customer) }).then(
      () => notifySuccess('Customer saved', 'The customer is saved.'),
      (problem: Problem) => setGeneral(applyProblem(form, problem, { fields: FIELDS })),
    );
  }

  return (
    <form onSubmit={form.onSubmit(submit)} noValidate aria-label="Change the customer">
      <Stack>
        <TextInput label="Name" key={form.key('name')} {...form.getInputProps('name')} />
        <TextInput label="Email" key={form.key('email')} {...form.getInputProps('email')} />
        <TextInput label="Phone" key={form.key('phone')} {...form.getInputProps('phone')} />
        <FormMessage errors={general} />
        <Group>
          <Button type="submit" disabled={!changed || update.isPending} loading={update.isPending}>
            Save
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

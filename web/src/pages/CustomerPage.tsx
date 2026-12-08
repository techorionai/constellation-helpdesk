import { useMemo, useState } from 'react';
import {
  Anchor,
  Badge,
  Button,
  DataList,
  EmptyState,
  Group,
  Stack,
  Table,
  Text,
  TextInput,
} from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { Link, useParams } from 'react-router';
import { IconPlus, IconTicketOff } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE_LG,
  ICON_STROKE_SM,
  ICON_XL,
  LoadingState,
  PageHeader,
  ScopeGate,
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
import { useRecordValues } from '../forms/useRecordValues';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { isUuid } from '../lib/ids';
import { usePageTitle } from '../lib/pageTitle';
import { notifySuccess } from '@techorionai/constellation-ui-kit';
import { SCOPE } from '../lib/scopes';
import { statusColor } from '../lib/status';
import { NotFound } from './NotFound';

const FIELDS = ['name', 'email', 'phone'];
/** The customer page shows the first 25 tickets in a `Table` (D5). */
const TICKET_PAGE_SIZE = 25;

/** The customer page at /customers/:customerId. */
export function CustomerPage() {
  const { customerId } = useParams();
  if (!isUuid(customerId)) return <NotFound />;
  return <CustomerView key={customerId} customerId={customerId} />;
}

function CustomerView({ customerId }: { customerId: string }) {
  const customer = useCustomer(customerId);
  // The title has no customer name (D3). `NotFound` sets its own title (D15).
  usePageTitle(customer.isError && isNotFound(customer.error) ? null : 'Customer');

  if (customer.isPending) return <LoadingState text="Loading the customer" />;
  if (customer.isError) {
    return isNotFound(customer.error) ? (
      <NotFound />
    ) : (
      <LoadError problem={customer.error} onRetry={() => void customer.refetch()} />
    );
  }
  const data = customer.data;

  return (
    <>
      <PageHeader
        title={data.name}
        actions={
          <ScopeGate scope={SCOPE.ticketWrite}>
            <Button
              component={Link}
              to={`/tickets/new?customerId=${data.id}`}
              leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
            >
              New ticket
            </Button>
          </ScopeGate>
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
      {/* The form stays for one customer. New data of the customer does not remove a change. */}
      <ScopeGate scope={SCOPE.customerWrite} fallback={<CustomerValues customer={data} />}>
        <CustomerForm key={data.id} customer={data} />
      </ScopeGate>
      {/* The tickets and the link to the ticket list need the ticket read scope (guideline 13.2). */}
      <ScopeGate scope={SCOPE.ticketRead}>
        <CustomerTickets customerId={data.id} />
      </ScopeGate>
    </>
  );
}

/** The first tickets of a customer and the link to all tickets (D5). */
function CustomerTickets({ customerId }: { customerId: string }) {
  const tickets = useTickets({ customerId, pageSize: TICKET_PAGE_SIZE });

  let ticketBody;
  if (tickets.isPending) {
    ticketBody = <TableSkeleton label="Loading the tickets" rows={3} />;
  } else if (tickets.isError) {
    ticketBody = <LoadError problem={tickets.error} onRetry={() => void tickets.refetch()} />;
  } else if (tickets.data.items.length === 0) {
    ticketBody = (
      <EmptyState icon={<IconTicketOff size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={3}>No tickets</EmptyState.Title>
        <EmptyState.Description>This customer has no ticket.</EmptyState.Description>
      </EmptyState>
    );
  } else {
    ticketBody = (
      <Table.ScrollContainer minWidth={500}>
        <Table>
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
                  <Badge color={statusColor(ticket.status)}>{ticket.status}</Badge>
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
            This list shows the first 25 tickets. Use the link "View all tickets" to see all
            tickets.
          </Text>
        </>
      );
    }
  }

  return (
    <>
      <Group justify="space-between" mt="xl" mb="sm">
        <Text fw={600} component="h2">
          Tickets of the customer
        </Text>
        <Anchor component={Link} to={`/tickets?customerId=${customerId}`}>
          View all tickets
        </Anchor>
      </Group>
      {ticketBody}
    </>
  );
}

/** The values of a customer for a user without the write scope (D7). */
function CustomerValues({ customer }: { customer: Customer }) {
  return (
    <DataList aria-label="Customer values">
      <DataList.Item>
        <DataList.ItemLabel>Name</DataList.ItemLabel>
        <DataList.ItemValue>{customer.name}</DataList.ItemValue>
      </DataList.Item>
      <DataList.Item>
        <DataList.ItemLabel>Email</DataList.ItemLabel>
        <DataList.ItemValue>{customer.email}</DataList.ItemValue>
      </DataList.Item>
      <DataList.Item>
        <DataList.ItemLabel>Phone</DataList.ItemLabel>
        <DataList.ItemValue>{customer.phone ?? 'No phone number.'}</DataList.ItemValue>
      </DataList.Item>
    </DataList>
  );
}

/** The form values of a customer. A customer with no phone number has an empty text. */
function valuesOf(customer: Customer): CustomerUpdateValues {
  return { name: customer.name, email: customer.email, phone: customer.phone ?? '' };
}

/**
 * The request body has only the fields that are not equal to the initial values. The initial
 * values are the values of the customer. An empty phone number is never sent.
 */
function changes(values: CustomerUpdateValues, initial: CustomerUpdateValues): CustomerUpdate {
  const body: CustomerUpdate = {};
  if (values.name !== initial.name) body.name = values.name;
  if (values.email !== initial.email) body.email = values.email;
  if (values.phone !== initial.phone && values.phone !== '') body.phone = values.phone;
  return body;
}

function CustomerForm({ customer }: { customer: Customer }) {
  const update = useUpdateCustomer();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const [changed, setChanged] = useState(false);
  const record = useMemo(() => valuesOf(customer), [customer]);
  // The changed state compares the values with the initial values of the form. They are the values
  // of the customer, also after new data of the customer comes (`useRecordValues`).
  const isChanged = (values: CustomerUpdateValues) => {
    const initial = form.getInitialValues();
    return Object.keys(changes(values, initial)).length > 0 || values.phone !== initial.phone;
  };
  const form = useForm<CustomerUpdateValues>({
    mode: 'uncontrolled',
    initialValues: record,
    validate: schemaResolver(customerUpdateSchema(customer.phone !== undefined), { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values) => setChanged(isChanged(values)),
  });
  useRecordValues(form, record, () => setChanged(isChanged(form.getValues())));
  useUnsavedChangesGuard(() => form.isDirty());

  function submit(values: CustomerUpdateValues) {
    if (!changed) return;
    setGeneral(null);
    void update
      .mutateAsync({ id: customer.id, body: changes(values, form.getInitialValues()) })
      .then(
        () => {
          // The values are saved. The new data of the customer becomes the initial values.
          form.resetDirty();
          notifySuccess('Customer saved', 'The customer is saved.');
        },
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

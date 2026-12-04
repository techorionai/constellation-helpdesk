import { Anchor, Button, EmptyState, Group, Table, TextInput } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { IconUsers } from '@tabler/icons-react';
import { ICON_STROKE_LG, ICON_XL, PageHeader } from '@techorionai/constellation-ui-kit';
import { useCustomers, useLookupCustomer } from '../api/customers';
import { LoadError } from '../components/messages';
import { TableSkeleton } from '../components/TableSkeleton';
import { RelativeTime } from '../components/Time';
import { lookupSchema, type LookupValues } from '../forms/schemas';

const PAGE_SIZE = 50;

/** The customer list and the lookup by exact email. */
export function CustomerListPage() {
  const [params, setParams] = useSearchParams();
  const token = params.get('pageToken') ?? undefined;
  const navigate = useNavigate();
  const query = useCustomers({ pageSize: PAGE_SIZE, ...(token ? { pageToken: token } : {}) });
  const lookup = useLookupCustomer();
  const form = useForm<LookupValues>({
    mode: 'uncontrolled',
    initialValues: { email: '' },
    validate: schemaResolver(lookupSchema, { sync: true }),
  });

  function find({ email }: LookupValues) {
    lookup.mutate(email, {
      onSuccess: (result) => {
        if ('error' in result) form.setFieldError('email', result.error);
        else navigate(`/customers/${result.customer.id}`);
      },
    });
  }

  function setToken(value: string | null) {
    const next = new URLSearchParams(params);
    if (value) next.set('pageToken', value);
    else next.delete('pageToken');
    setParams(next);
  }

  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading customers" />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else if (query.data.items.length === 0 && token === undefined) {
    body = (
      <EmptyState icon={<IconUsers size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={2}>No customers</EmptyState.Title>
        <EmptyState.Description>No customer exists yet.</EmptyState.Description>
      </EmptyState>
    );
  } else {
    const { items, nextPageToken } = query.data;
    body = (
      <>
        <Table.ScrollContainer minWidth={600}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Name</Table.Th>
                <Table.Th>Email</Table.Th>
                <Table.Th>Phone</Table.Th>
                <Table.Th>Created</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {items.map((customer) => (
                <Table.Tr key={customer.id}>
                  <Table.Td>
                    <Anchor component={Link} to={`/customers/${customer.id}`}>
                      {customer.name}
                    </Anchor>
                  </Table.Td>
                  <Table.Td>{customer.email}</Table.Td>
                  <Table.Td>{customer.phone ?? ''}</Table.Td>
                  <Table.Td>
                    <RelativeTime value={customer.createdAt} />
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        <Group mt="md">
          {token !== undefined ? (
            <Button variant="default" onClick={() => setToken(null)}>
              First page
            </Button>
          ) : null}
          {nextPageToken ? (
            <Button onClick={() => setToken(nextPageToken)}>Next page</Button>
          ) : null}
        </Group>
      </>
    );
  }

  return (
    <>
      <PageHeader
        title="Customers"
        actions={
          <Button component={Link} to="/customers/new">
            New customer
          </Button>
        }
      />
      <form onSubmit={form.onSubmit(find)} noValidate aria-label="Customer email lookup">
        <Group align="flex-start" mb="md">
          <TextInput
            label="Find a customer by email"
            key={form.key('email')}
            {...form.getInputProps('email')}
          />
          <Button type="submit" variant="default" mt="lg" loading={lookup.isPending}>
            Find customer
          </Button>
        </Group>
      </form>
      {body}
    </>
  );
}

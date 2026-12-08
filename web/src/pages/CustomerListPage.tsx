import { Anchor, Button, EmptyState, Group, TextInput } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { Link, useNavigate } from 'react-router';
import { DataTable, type DataTableColumn } from 'mantine-datatable';
import { IconAddressBookOff, IconPlus } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE_LG,
  ICON_STROKE_SM,
  ICON_XL,
  PageHeader,
  ScopeGate,
  dataTableDefaults,
} from '@techorionai/constellation-ui-kit';
import type { MantineTheme } from '@mantine/core';
import { useCustomers, useLookupCustomer, type Customer } from '../api/customers';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { TableSkeleton } from '../components/TableSkeleton';
import { RelativeTime } from '../components/Time';
import { lookupSchema, type LookupValues } from '../forms/schemas';
import { NEWEST_FIRST, useListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';

/** Phone and created show from the `sm` breakpoint (D4). */
const fromSm = (theme: MantineTheme) => `(min-width: ${theme.breakpoints.sm})`;

const COLUMNS: DataTableColumn<Customer>[] = [
  {
    accessor: 'name',
    title: 'Name',
    render: (customer) => (
      <Anchor component={Link} to={`/customers/${customer.id}`}>
        {customer.name}
      </Anchor>
    ),
  },
  { accessor: 'email', title: 'Email' },
  {
    accessor: 'phone',
    title: 'Phone',
    visibleMediaQuery: fromSm,
    render: (customer) => customer.phone ?? '',
  },
  {
    accessor: 'createdAt',
    title: 'Created',
    visibleMediaQuery: fromSm,
    render: (customer) => <RelativeTime value={customer.createdAt} />,
  },
];

/** The customer list and the lookup by exact email. The page size and the page are in the URL. */
export function CustomerListPage() {
  usePageTitle('Customers');
  const list = useListParams();
  const { paging } = list;
  const navigate = useNavigate();
  const query = useCustomers({
    pageSize: paging.pageSize,
    ...(paging.pageToken ? { pageToken: paging.pageToken } : {}),
  });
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

  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading customers" />;
  } else if (query.isError && isInvalidPageToken(query.error)) {
    body = <InvalidPageAlert problem={query.error} list={list} />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else if (query.data.items.length === 0 && paging.pageToken === undefined) {
    body = (
      <EmptyState icon={<IconAddressBookOff size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={2}>No customers</EmptyState.Title>
        <EmptyState.Description>No customer exists yet.</EmptyState.Description>
      </EmptyState>
    );
  } else {
    body = (
      <>
        <DataTable
          {...dataTableDefaults}
          aria-label="Customers"
          columns={COLUMNS}
          records={query.data.items}
          fetching={query.isPlaceholderData}
        />
        <ListPager
          list={list}
          nextPageToken={query.data.nextPageToken}
          loading={query.isPlaceholderData}
          label="customers"
          count={query.data.items.length}
        />
      </>
    );
  }

  return (
    <>
      <PageHeader
        title="Customers"
        description={NEWEST_FIRST}
        actions={
          <ScopeGate scope={SCOPE.customerWrite}>
            <Button
              component={Link}
              to="/customers/new"
              leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
            >
              New customer
            </Button>
          </ScopeGate>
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

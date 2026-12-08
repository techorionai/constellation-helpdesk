import {
  Anchor,
  Box,
  Button,
  Card,
  EmptyState,
  Group,
  Skeleton,
  Stack,
  Text,
  TextInput,
} from '@mantine/core';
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
import { useCustomers, useLookupCustomer, type Customer } from '../api/customers';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { RelativeTime } from '../components/Time';
import { lookupSchema, type LookupValues } from '../forms/schemas';
import { NEWEST_FIRST, useListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';
import classes from './TicketListPage.module.css';

const NO_PHONE_TEXT = 'No phone number';

const COLUMNS: DataTableColumn<Customer>[] = [
  {
    accessor: 'name',
    title: 'Name',
    cellsClassName: classes.subjectCell,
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
    render: (customer) =>
      customer.phone ?? (
        <Text size="sm" c="dimmed">
          {NO_PHONE_TEXT}
        </Text>
      ),
  },
  {
    accessor: 'createdAt',
    title: 'Created',
    noWrap: true,
    render: (customer) => <RelativeTime value={customer.createdAt} />,
  },
];

/** A customer below `sm`: the name, the email, and the phone (D17). */
function CustomerCard({ customer }: { customer: Customer }) {
  return (
    <Card withBorder padding="sm" component="li" className={classes.card}>
      <Stack gap="xs">
        <Anchor component={Link} to={`/customers/${customer.id}`} className={classes.cardLink}>
          {customer.name}
        </Anchor>
        <Text size="sm" className={classes.cardText}>
          {customer.email}
        </Text>
        <Text size="sm" c={customer.phone ? undefined : 'dimmed'}>
          {customer.phone ?? NO_PHONE_TEXT}
        </Text>
      </Stack>
    </Card>
  );
}

/** The first load of the list: bars for the table, or cards below `sm` (guideline 8.3). */
function CustomersSkeleton() {
  return (
    <div role="status" aria-label="Loading customers">
      <Stack gap="xs" visibleFrom="sm">
        {Array.from({ length: 5 }, (_, index) => (
          <Skeleton key={index} h="xl" />
        ))}
      </Stack>
      <Stack gap="sm" hiddenFrom="sm">
        {Array.from({ length: 4 }, (_, index) => (
          <Skeleton key={index} h="6rem" />
        ))}
      </Stack>
    </div>
  );
}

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
    body = <CustomersSkeleton />;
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
        <Box visibleFrom="sm">
          <DataTable
            {...dataTableDefaults}
            aria-label="Customers"
            columns={COLUMNS}
            records={query.data.items}
            fetching={query.isPlaceholderData}
          />
        </Box>
        <Stack
          component="ul"
          gap="sm"
          m={0}
          p={0}
          hiddenFrom="sm"
          aria-label="Customers"
          className={classes.cards}
        >
          {query.data.items.map((customer) => (
            <CustomerCard key={customer.id} customer={customer} />
          ))}
        </Stack>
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

import { useState } from 'react';
import { Anchor, Box, Button, Group, Skeleton, Stack, Text, TextInput } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router';
import { DataTable, type DataTableColumn } from 'mantine-datatable';
import { IconAddressBook, IconPlus, IconSearch, IconUserSearch } from '@tabler/icons-react';
import {
  ICON_MD,
  ICON_SM,
  ICON_STROKE,
  PageHeader,
  PersonAvatar,
  ScopeGate,
  dataTableDefaults,
} from '@techorionai/constellation-ui-kit';
import { useHelpdeskApi } from '../api/ApiContext';
import { customerLookupQuery, useCustomers, type Customer } from '../api/customers';
import { NOT_FOUND_EMAIL_TEXT } from '../api/lookup';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { RelativeTime } from '../components/Time';
import { Bar, ClearFilters, ListEmpty, skeletonRows, vary } from '../components/ui';
import { LOOKUP_EMAIL_TEXT } from '../api/problemToForm';
import { isPlainEmail } from '../lib/ids';
import { NEWEST_FIRST, useListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';
import classes from '../components/hd.module.css';

const NO_PHONE_TEXT = 'No phone number';

/** The text of a match of the search (D9). */
export const MATCH_TEXT =
  'One customer has this email. Select the name, or push Enter in the search field, to open the customer.';
export const NO_MATCH_TITLE = 'No customer has this email';

/** The delay of the lookup after the last key (D9). */
const LOOKUP_DELAY_MS = 300;

/** One width for each column in all states of the list, so the columns do not move (DP7). */
const WIDTH = { email: 360, phone: 180, created: 150 };

const COMPACT_LABEL = {
  label: {
    fontSize: 'var(--mantine-font-size-xs)',
    fontWeight: 500,
    color: 'var(--mantine-color-dimmed)',
    marginBottom: 2,
  },
};

const COLUMNS: DataTableColumn<Customer>[] = [
  {
    accessor: 'name',
    title: 'Name',
    render: (customer) => (
      <Group gap={10} wrap="nowrap" miw={200}>
        <PersonAvatar name={customer.name} size="sm" />
        <Anchor
          component={Link}
          to={`/customers/${customer.id}`}
          className={classes.rowTitle}
          size="sm"
        >
          {customer.name}
        </Anchor>
      </Group>
    ),
  },
  {
    accessor: 'email',
    title: 'Email',
    width: WIDTH.email,
    render: (customer) => (
      <Text size="sm" className={classes.wrapAnywhere}>
        {customer.email}
      </Text>
    ),
  },
  {
    accessor: 'phone',
    title: 'Phone',
    width: WIDTH.phone,
    noWrap: true,
    render: (customer) =>
      customer.phone ? (
        <Text size="sm" className={classes.num}>
          {customer.phone}
        </Text>
      ) : (
        <Text size="sm" c="dimmed">
          {NO_PHONE_TEXT}
        </Text>
      ),
  },
  {
    accessor: 'createdAt',
    title: 'Created',
    width: WIDTH.created,
    noWrap: true,
    render: (customer) => (
      <Text size="sm" c="dimmed" component="span">
        <RelativeTime value={customer.createdAt} />
      </Text>
    ),
  },
];

/** A customer below `sm`: the avatar, the name, the email, and the meta line (D17). */
function CustomerCard({ customer }: { customer: Customer }) {
  return (
    <li>
      <Group gap={10} wrap="nowrap" align="flex-start">
        <PersonAvatar name={customer.name} size="sm" />
        <Box miw={0}>
          <Anchor
            component={Link}
            to={`/customers/${customer.id}`}
            className={classes.rowTitle}
            size="sm"
          >
            {customer.name}
          </Anchor>
          <Text size="sm" mt={2} className={classes.wrapAnywhere}>
            {customer.email}
          </Text>
          <div className={classes.meta}>
            {customer.phone ?? NO_PHONE_TEXT} · Created <RelativeTime value={customer.createdAt} />
          </div>
        </Box>
      </Group>
    </li>
  );
}

/** The first load of the list: the real column header row and skeleton rows (UD21). */
function CustomersSkeleton() {
  return (
    <div role="status" aria-label="Loading customers">
      <Box visibleFrom="sm">
        <DataTable
          {...dataTableDefaults}
          withTableBorder={false}
          borderRadius={0}
          highlightOnHover={false}
          minHeight={0}
          aria-hidden="true"
          records={skeletonRows(8)}
          columns={[
            {
              accessor: 'name',
              title: 'Name',
              render: (r) => (
                <Group gap={10} wrap="nowrap" miw={200}>
                  <Skeleton h={26} w={26} circle />
                  <Bar w={[132, 116, 100][r.i % 3]!} h={12} lh={26} />
                </Group>
              ),
            },
            {
              accessor: 'email',
              title: 'Email',
              width: WIDTH.email,
              render: (r) => <Bar w={r.i % 2 ? 240 : 200} />,
            },
            {
              accessor: 'phone',
              title: 'Phone',
              width: WIDTH.phone,
              noWrap: true,
              render: () => <Bar w={120} />,
            },
            {
              accessor: 'created',
              title: 'Created',
              width: WIDTH.created,
              noWrap: true,
              render: () => <Bar w={96} />,
            },
          ]}
        />
      </Box>
      <Box component="ul" hiddenFrom="sm" className={classes.cards}>
        {Array.from({ length: 6 }, (_, i) => (
          <li key={i}>
            <Group gap={10} wrap="nowrap" align="flex-start">
              <Skeleton h={26} w={26} circle />
              <Box className={classes.grow}>
                <Bar w={vary(i, 55)} h={12} />
                <Bar w={vary(i, 80)} lh={21} />
                <Bar w="50%" h={8} lh={19} />
              </Box>
            </Group>
          </li>
        ))}
      </Box>
    </div>
  );
}

/**
 * The customer list and the search by exact email (D9). The search runs 300 ms after the last key,
 * when the value is a valid email. A match is one row. The customer page opens only when the user
 * selects the name, or pushes Enter in the search field. The page size and the page are in the URL.
 */
export function CustomerListPage() {
  usePageTitle('Customers');
  const list = useListParams();
  const { paging } = list;
  const navigate = useNavigate();
  const api = useHelpdeskApi();
  const client = useQueryClient();
  const query = useCustomers({
    pageSize: paging.pageSize,
    ...(paging.pageToken ? { pageToken: paging.pageToken } : {}),
  });
  const [value, setValue] = useState('');
  const [error, setError] = useState<string | undefined>(undefined);
  const [debounced] = useDebouncedValue(value.trim(), LOOKUP_DELAY_MS);
  const searchEmail = isPlainEmail(debounced) ? debounced : '';
  const lookup = useQuery({
    ...customerLookupQuery(api, searchEmail, () => false),
    enabled: searchEmail !== '',
  });
  const result = searchEmail !== '' ? lookup.data : undefined;
  const match = result && 'customer' in result ? result.customer : undefined;
  const noMatch = result && 'error' in result && result.error === NOT_FOUND_EMAIL_TEXT;
  const lookupError = result && 'error' in result && !noMatch ? result.error : undefined;

  /** Enter runs the lookup at once and opens the page of the match. */
  async function submit() {
    const email = value.trim();
    if (!isPlainEmail(email)) {
      setError(LOOKUP_EMAIL_TEXT);
      return;
    }
    setError(undefined);
    const found = await client.fetchQuery(customerLookupQuery(api, email, () => false));
    if ('customer' in found) navigate(`/customers/${found.customer.id}`);
  }

  const searching = value.trim() !== '';
  const empty = query.isSuccess && query.data.items.length === 0 && paging.pageToken === undefined;
  // With no customer and no search value, the page has no search field and no header button (UD30).
  const bare = empty && !searching;

  let body;
  if (match) {
    body = (
      <Box visibleFrom="sm">
        <DataTable
          {...dataTableDefaults}
          withTableBorder={false}
          borderRadius={0}
          minHeight={0}
          aria-label="Customers"
          columns={COLUMNS}
          records={[match]}
        />
      </Box>
    );
  } else if (noMatch) {
    body = (
      <ListEmpty
        icon={<IconUserSearch size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
        title={NO_MATCH_TITLE}
        text="Check the full email address, or make a new customer."
        action={
          <Group gap="xs" justify="center">
            <ClearFilters
              text="Clear search"
              onClick={() => {
                setValue('');
                setError(undefined);
              }}
            />
            <ScopeGate scope={SCOPE.customerWrite}>
              <Button
                component={Link}
                to="/customers/new"
                leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
              >
                New customer
              </Button>
            </ScopeGate>
          </Group>
        }
      />
    );
  } else if (query.isPending) {
    body = <CustomersSkeleton />;
  } else if (query.isError && isInvalidPageToken(query.error)) {
    body = (
      <Box p="md">
        <InvalidPageAlert problem={query.error} list={list} />
      </Box>
    );
  } else if (query.isError) {
    body = (
      <Box p="md">
        <LoadError problem={query.error} onRetry={() => void query.refetch()} />
      </Box>
    );
  } else if (empty) {
    body = (
      <ListEmpty
        icon={<IconAddressBook size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
        title="No customers"
        text="No customer exists yet. The help desk adds a customer for each new email address."
        action={
          <ScopeGate scope={SCOPE.customerWrite}>
            <Button
              component={Link}
              to="/customers/new"
              leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
            >
              New customer
            </Button>
          </ScopeGate>
        }
      />
    );
  } else {
    body = (
      <>
        <Box visibleFrom="sm">
          <DataTable
            {...dataTableDefaults}
            withTableBorder={false}
            borderRadius={0}
            minHeight={0}
            aria-label="Customers"
            columns={COLUMNS}
            records={query.data.items}
            fetching={query.isPlaceholderData}
          />
        </Box>
        <Box component="ul" hiddenFrom="sm" aria-label="Customers" className={classes.cards}>
          {query.data.items.map((customer) => (
            <CustomerCard key={customer.id} customer={customer} />
          ))}
        </Box>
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
  // A match shows one row, and the cards below `sm` show the same row.
  const matchCards = match ? (
    <Box component="ul" hiddenFrom="sm" aria-label="Customers" className={classes.cards}>
      <CustomerCard customer={match} />
    </Box>
  ) : null;

  return (
    <>
      <PageHeader
        title="Customers"
        description={NEWEST_FIRST}
        actions={
          bare ? undefined : (
            <ScopeGate scope={SCOPE.customerWrite}>
              <Button
                component={Link}
                to="/customers/new"
                leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
              >
                New customer
              </Button>
            </ScopeGate>
          )
        }
      />
      <div className={classes.listCard}>
        {bare ? null : (
          <form
            className={classes.toolbar}
            role="search"
            aria-label="Customer email lookup"
            noValidate
            onSubmit={(event) => {
              event.preventDefault();
              void submit();
            }}
          >
            <Stack gap={6} w="100%">
              <TextInput
                label="Find a customer by email"
                styles={COMPACT_LABEL}
                placeholder="name@example.com"
                value={value}
                error={error ?? lookupError}
                leftSection={<IconSearch size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
                w={{ base: '100%', sm: 360 }}
                onChange={(event) => {
                  setValue(event.currentTarget.value);
                  setError(undefined);
                }}
              />
              {match ? (
                <Text size="sm" c="dimmed" role="status">
                  {MATCH_TEXT}
                </Text>
              ) : null}
            </Stack>
          </form>
        )}
        {body}
        {matchCards}
      </div>
    </>
  );
}

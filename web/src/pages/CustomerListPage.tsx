import { useState } from 'react';
import { Anchor, Button, Group, Table, TextInput } from '@mantine/core';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { EmptyState, LoadingState, PageHeader } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import { lookupCustomer } from '../api/lookup';
import { useApi } from '../api/useApi';
import { LoadError, formatTime } from '../components/messages';

const PAGE_SIZE = 50;

/** The customer list and the lookup by exact email. */
export function CustomerListPage({ api }: { api: Api }) {
  const [params, setParams] = useSearchParams();
  const token = params.get('pageToken') ?? undefined;
  const navigate = useNavigate();
  const [email, setEmail] = useState('');
  const [lookupError, setLookupError] = useState<string | undefined>(undefined);

  const { state } = useApi(JSON.stringify(['customers', token]), (signal) =>
    settle(
      api.GET('/v1/customers', {
        params: { query: { pageSize: PAGE_SIZE, ...(token ? { pageToken: token } : {}) } },
        signal,
      }),
    ),
  );

  async function find() {
    const result = await lookupCustomer(api, email);
    if ('error' in result) setLookupError(result.error);
    else navigate(`/customers/${result.customer.id}`);
  }

  function setToken(value: string | null) {
    const next = new URLSearchParams(params);
    if (value) next.set('pageToken', value);
    else next.delete('pageToken');
    setParams(next);
  }

  let body;
  if (state.kind === 'loading' || state.kind === 'idle') {
    body = <LoadingState text="Loading customers" />;
  } else if (state.kind === 'error') {
    body = <LoadError problem={state.problem} />;
  } else if (state.data.items.length === 0 && token === undefined) {
    body = <EmptyState title="No customers" text="No customer exists yet." />;
  } else {
    const { items, nextPageToken } = state.data;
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
                  <Table.Td>{formatTime(customer.createdAt)}</Table.Td>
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
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void find();
        }}
        noValidate
        aria-label="Find a customer by email"
      >
        <Group align="flex-start" mb="md">
          <TextInput
            label="Find a customer by email"
            value={email}
            onChange={(e) => {
              setEmail(e.currentTarget.value);
              setLookupError(undefined);
            }}
            error={lookupError}
          />
          <Button type="submit" variant="default" mt={25}>
            Find customer
          </Button>
        </Group>
      </form>
      {body}
    </>
  );
}

import { useEffect, useState } from 'react';
import { Badge, Button, Group, Table, Text } from '@mantine/core';
import {
  EmptyState,
  LoadingState,
  PageHeader,
  ProblemAlert,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { toProblem, type Api } from '../api/client';
import type { components } from '../api/schema';

type Ticket = components['schemas']['Ticket'];

const PAGE_SIZE = 50;
const FORBIDDEN_TEXT = 'Your role does not permit this action.';

type State =
  | { kind: 'loading' }
  | { kind: 'error'; problem: Problem }
  | { kind: 'ready'; items: Ticket[]; next?: string };

function formatTime(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

const FAILED: Problem = {
  type: 'about:blank',
  title: 'Request failed',
  status: 0,
  code: 'request_failed',
};

/** The ticket list. It is read only. */
export function TicketListPage({ api }: { api: Api }) {
  // The token of the page on screen. `undefined` is the first page.
  const [token, setToken] = useState<string | undefined>(undefined);
  // The state also keeps the token that it belongs to. A new token shows "loading" at once.
  const [loaded, setLoaded] = useState<{ token: string | undefined; state: State } | null>(null);

  useEffect(() => {
    let cancelled = false;
    api
      .GET('/v1/tickets', {
        params: { query: { pageSize: PAGE_SIZE, ...(token ? { pageToken: token } : {}) } },
      })
      .then(
        ({ data, error, response }) => {
          if (cancelled) return;
          const state: State = data
            ? { kind: 'ready', items: data.items, next: data.nextPageToken }
            : { kind: 'error', problem: toProblem(error, response) };
          setLoaded({ token, state });
        },
        () => {
          if (!cancelled) setLoaded({ token, state: { kind: 'error', problem: FAILED } });
        },
      );
    return () => {
      cancelled = true;
    };
  }, [api, token]);

  const state: State = loaded && loaded.token === token ? loaded.state : { kind: 'loading' };

  let body;
  if (state.kind === 'loading') {
    body = <LoadingState text="Loading tickets" />;
  } else if (state.kind === 'error') {
    body =
      state.problem.status === 403 && state.problem.code === 'insufficient_scope' ? (
        <Text role="alert">{FORBIDDEN_TEXT}</Text>
      ) : (
        <ProblemAlert problem={state.problem} />
      );
  } else if (state.items.length === 0 && token === undefined) {
    body = <EmptyState title="No tickets" text="No ticket exists yet." />;
  } else {
    body = (
      <>
        <Table.ScrollContainer minWidth={600}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Number</Table.Th>
                <Table.Th>Subject</Table.Th>
                <Table.Th>Status</Table.Th>
                <Table.Th>Priority</Table.Th>
                <Table.Th>Created</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {state.items.map((ticket) => (
                <Table.Tr key={ticket.id}>
                  <Table.Td>{ticket.number}</Table.Td>
                  <Table.Td>{ticket.subject}</Table.Td>
                  <Table.Td>
                    <Badge variant="light">{ticket.status}</Badge>
                  </Table.Td>
                  <Table.Td>{ticket.priority}</Table.Td>
                  <Table.Td>{formatTime(ticket.createdAt)}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        <Group mt="md">
          {token !== undefined ? (
            <Button variant="default" onClick={() => setToken(undefined)}>
              First page
            </Button>
          ) : null}
          {state.next ? <Button onClick={() => setToken(state.next)}>Next page</Button> : null}
        </Group>
      </>
    );
  }

  return (
    <>
      <PageHeader title="Tickets" />
      {body}
    </>
  );
}

import { Anchor, Badge, Button, EmptyState, Group, Select, Table } from '@mantine/core';
import { Link, useSearchParams } from 'react-router';
import { IconTicket } from '@tabler/icons-react';
import { ICON_STROKE_LG, ICON_XL, PageHeader } from '@techorionai/constellation-ui-kit';
import type { components } from '../api/schema';
import { useTickets } from '../api/tickets';
import { ChannelBadge } from '../components/ChannelBadge';
import { LoadError } from '../components/messages';
import { SlaBadge } from '../components/SlaBadge';
import { TableSkeleton } from '../components/TableSkeleton';
import { RelativeTime } from '../components/Time';
import { useNow } from '../components/useNow';
import { isUuid } from '../lib/ids';

type Status = components['schemas']['TicketStatus'];
type Priority = components['schemas']['TicketPriority'];

export const STATUSES: Status[] = ['open', 'pending', 'resolved', 'closed'];
export const PRIORITIES: Priority[] = ['low', 'normal', 'high', 'urgent'];

const PAGE_SIZE = 50;

/** The values of the filter "SLA breached" (D2). */
const SLA_FILTERS = [
  { value: 'breached', label: 'Breached' },
  { value: 'not_breached', label: 'Not breached' },
];

/** The ticket list. The filters and the page token are in the query string of the URL. */
export function TicketListPage() {
  const [params, setParams] = useSearchParams();
  const rawStatus = params.get('status');
  const rawPriority = params.get('priority');
  const rawCustomer = params.get('customerId');
  const status = STATUSES.find((s) => s === rawStatus);
  const priority = PRIORITIES.find((p) => p === rawPriority);
  const customerId = isUuid(rawCustomer) ? rawCustomer : undefined;
  const token = params.get('pageToken') ?? undefined;
  const rawSla = params.get('slaBreached');
  const slaBreached = rawSla === 'true' ? true : rawSla === 'false' ? false : undefined;
  const now = useNow();

  const query = useTickets({
    pageSize: PAGE_SIZE,
    ...(status ? { status } : {}),
    ...(priority ? { priority } : {}),
    ...(customerId ? { customerId } : {}),
    ...(slaBreached !== undefined ? { slaBreached } : {}),
    ...(token ? { pageToken: token } : {}),
  });
  const filtered =
    status !== undefined ||
    priority !== undefined ||
    customerId !== undefined ||
    slaBreached !== undefined;

  /** Change a filter or the page token. A change of a filter clears the page token. */
  function update(name: string, value: string | null) {
    const next = new URLSearchParams(params);
    if (value) next.set(name, value);
    else next.delete(name);
    if (name !== 'pageToken') next.delete('pageToken');
    setParams(next);
  }

  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading tickets" />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else if (query.data.items.length === 0 && token === undefined) {
    body = (
      <EmptyState icon={<IconTicket size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={2}>
          {filtered ? 'No tickets match this filter.' : 'No tickets'}
        </EmptyState.Title>
        <EmptyState.Description>
          {filtered ? 'Change or clear the filters.' : 'No ticket exists yet.'}
        </EmptyState.Description>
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
                <Table.Th>Number</Table.Th>
                <Table.Th>Subject</Table.Th>
                <Table.Th>Status</Table.Th>
                <Table.Th>Priority</Table.Th>
                <Table.Th>SLA</Table.Th>
                <Table.Th>Channel</Table.Th>
                <Table.Th>Created</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {items.map((ticket) => (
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
                  <Table.Td>
                    <SlaBadge sla={ticket.sla} now={now} />
                  </Table.Td>
                  <Table.Td>
                    <ChannelBadge channel={ticket.channel} />
                  </Table.Td>
                  <Table.Td>
                    <RelativeTime value={ticket.createdAt} />
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        <Group mt="md">
          {token !== undefined ? (
            <Button variant="default" onClick={() => update('pageToken', null)}>
              First page
            </Button>
          ) : null}
          {nextPageToken ? (
            <Button onClick={() => update('pageToken', nextPageToken)}>Next page</Button>
          ) : null}
        </Group>
      </>
    );
  }

  return (
    <>
      <PageHeader
        title="Tickets"
        actions={
          <Button
            component={Link}
            to={customerId ? `/tickets/new?customerId=${customerId}` : '/tickets/new'}
          >
            New ticket
          </Button>
        }
      />
      <Group mb="md" align="flex-end">
        <Select
          label="Status"
          placeholder="All"
          data={STATUSES}
          value={status ?? null}
          onChange={(value) => update('status', value)}
          clearable
        />
        <Select
          label="Priority"
          placeholder="All"
          data={PRIORITIES}
          value={priority ?? null}
          onChange={(value) => update('priority', value)}
          clearable
        />
        <Select
          label="SLA breached"
          placeholder="All"
          data={SLA_FILTERS}
          value={slaBreached === undefined ? null : slaBreached ? 'breached' : 'not_breached'}
          onChange={(value) =>
            update('slaBreached', value === null ? null : value === 'breached' ? 'true' : 'false')
          }
          clearable
        />
        {customerId ? (
          <Button variant="default" onClick={() => update('customerId', null)}>
            Clear customer filter
          </Button>
        ) : null}
      </Group>
      {body}
    </>
  );
}

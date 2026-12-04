import { useState } from 'react';
import { Anchor, Badge, Button, Drawer, EmptyState, Group, Select, Stack } from '@mantine/core';
import { Link } from 'react-router';
import { DataTable, type DataTableColumn } from 'mantine-datatable';
import { IconFilter, IconPlus, IconTicketOff, IconX } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE_LG,
  ICON_STROKE_SM,
  ICON_XL,
  PageHeader,
  ScopeGate,
  dataTableDefaults,
} from '@techorionai/constellation-ui-kit';
import type { components } from '../api/schema';
import { useTickets, type Ticket } from '../api/tickets';
import { ChannelBadge } from '../components/ChannelBadge';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { SlaBadge } from '../components/SlaBadge';
import { TableSkeleton } from '../components/TableSkeleton';
import { RelativeTime } from '../components/Time';
import { useNow } from '../components/useNow';
import { isUuid } from '../lib/ids';
import { useListParams, type ListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { statusColor } from '../lib/status';
import classes from './TicketListPage.module.css';

type Status = components['schemas']['TicketStatus'];
type Priority = components['schemas']['TicketPriority'];

export const STATUSES: Status[] = ['open', 'pending', 'resolved', 'closed'];
export const PRIORITIES: Priority[] = ['low', 'normal', 'high', 'urgent'];

/** The filter names in the URL. "Clear filters" removes all of them. */
const FILTER_KEYS = ['status', 'priority', 'customerId', 'slaBreached'] as const;

/** The values of the filter "SLA breached". */
const SLA_FILTERS = [
  { value: 'breached', label: 'Breached' },
  { value: 'not_breached', label: 'Not breached' },
];

/** The API gives the newest tickets first and has no sort parameter (D2). */
export const NEWEST_FIRST = 'Newest first.';

interface Filters {
  status: Status | undefined;
  priority: Priority | undefined;
  customerId: string | undefined;
  slaBreached: boolean | undefined;
}

/** Read the filters of the URL. A value that is not valid is ignored. */
function readFilters(params: URLSearchParams): Filters {
  const rawStatus = params.get('status');
  const rawPriority = params.get('priority');
  const rawCustomer = params.get('customerId');
  const rawSla = params.get('slaBreached');
  return {
    status: STATUSES.find((s) => s === rawStatus),
    priority: PRIORITIES.find((p) => p === rawPriority),
    customerId: isUuid(rawCustomer) ? rawCustomer : undefined,
    slaBreached: rawSla === 'true' ? true : rawSla === 'false' ? false : undefined,
  };
}

const hasFilter = (filters: Filters) => Object.values(filters).some((v) => v !== undefined);

/** The ticket list. The filters, the page size, and the page are in the URL (D1 to D4). */
export function TicketListPage() {
  const list = useListParams();
  const { paging } = list;
  const filters = readFilters(list.params);
  const { status, priority, customerId, slaBreached } = filters;
  const now = useNow();
  const [drawer, setDrawer] = useState(false);

  const query = useTickets({
    pageSize: paging.pageSize,
    ...(status ? { status } : {}),
    ...(priority ? { priority } : {}),
    ...(customerId ? { customerId } : {}),
    ...(slaBreached !== undefined ? { slaBreached } : {}),
    ...(paging.pageToken ? { pageToken: paging.pageToken } : {}),
  });
  const filtered = hasFilter(filters);
  const clear = () => list.clearFilters(FILTER_KEYS);

  const columns: DataTableColumn<Ticket>[] = [
    {
      accessor: 'subject',
      title: 'Ticket',
      render: (ticket) => (
        <Anchor component={Link} to={`/tickets/${ticket.id}`}>
          {`#${ticket.number} ${ticket.subject}`}
        </Anchor>
      ),
    },
    {
      accessor: 'status',
      title: 'Status',
      noWrap: true,
      cellsClassName: classes.badgeCell,
      render: (ticket) => <Badge color={statusColor(ticket.status)}>{ticket.status}</Badge>,
    },
    { accessor: 'priority', title: 'Priority', noWrap: true },
    {
      accessor: 'sla',
      title: 'SLA',
      noWrap: true,
      cellsClassName: classes.badgeCell,
      render: (ticket) => <SlaBadge sla={ticket.sla} now={now} />,
    },
    {
      accessor: 'channel',
      title: 'Channel',
      noWrap: true,
      cellsClassName: classes.badgeCell,
      render: (ticket) => <ChannelBadge channel={ticket.channel} />,
    },
    {
      accessor: 'createdAt',
      title: 'Created',
      noWrap: true,
      cellsClassName: classes.badgeCell,
      render: (ticket) => <RelativeTime value={ticket.createdAt} />,
    },
  ];

  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading tickets" />;
  } else if (query.isError && isInvalidPageToken(query.error)) {
    body = <InvalidPageAlert problem={query.error} list={list} />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else if (query.data.items.length === 0 && paging.pageToken === undefined) {
    body = (
      <EmptyState icon={<IconTicketOff size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={2}>
          {filtered ? 'No tickets match this filter.' : 'No tickets'}
        </EmptyState.Title>
        <EmptyState.Description>
          {filtered ? 'Change or clear the filters.' : 'No ticket exists yet.'}
        </EmptyState.Description>
        {filtered ? (
          <EmptyState.Actions>
            <ClearButton onClick={clear} />
          </EmptyState.Actions>
        ) : null}
      </EmptyState>
    );
  } else {
    body = (
      <>
        <DataTable
          {...dataTableDefaults}
          aria-label="Tickets"
          columns={columns}
          records={query.data.items}
          fetching={query.isPlaceholderData}
        />
        <ListPager list={list} nextPageToken={query.data.nextPageToken} label="tickets" />
      </>
    );
  }

  const inputs = <TicketFilterInputs filters={filters} list={list} onClear={clear} />;
  return (
    <>
      <PageHeader
        title="Tickets"
        description={NEWEST_FIRST}
        actions={
          <ScopeGate scope={SCOPE.ticketWrite}>
            <Button
              component={Link}
              to={customerId ? `/tickets/new?customerId=${customerId}` : '/tickets/new'}
              leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
            >
              New ticket
            </Button>
          </ScopeGate>
        }
      />
      {/* One set of filter inputs is in the DOM: in the Group, or in the open Drawer. */}
      <Group mb="md" align="flex-end" visibleFrom="sm">
        {drawer ? null : inputs}
      </Group>
      <Group mb="md" hiddenFrom="sm">
        <Button
          variant="default"
          leftSection={<IconFilter size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
          onClick={() => setDrawer(true)}
        >
          Filters
        </Button>
      </Group>
      <Drawer opened={drawer} onClose={() => setDrawer(false)} title="Filters">
        <Stack>{inputs}</Stack>
      </Drawer>
      {body}
    </>
  );
}

function ClearButton({ onClick }: { onClick: () => void }) {
  return (
    <Button
      variant="default"
      leftSection={<IconX size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
      onClick={onClick}
    >
      Clear filters
    </Button>
  );
}

/** The filters of the ticket list. They are above the table, or in a `Drawer` below `sm` (D4). */
function TicketFilterInputs({
  filters,
  list,
  onClear,
}: {
  filters: Filters;
  list: ListParams;
  onClear: () => void;
}) {
  const { status, priority, customerId, slaBreached } = filters;
  return (
    <>
      <Select
        label="Status"
        placeholder="All"
        data={STATUSES}
        value={status ?? null}
        onChange={(value) => list.setFilter('status', value)}
        clearable
      />
      <Select
        label="Priority"
        placeholder="All"
        data={PRIORITIES}
        value={priority ?? null}
        onChange={(value) => list.setFilter('priority', value)}
        clearable
      />
      <Select
        label="SLA breached"
        placeholder="All"
        data={SLA_FILTERS}
        value={slaBreached === undefined ? null : slaBreached ? 'breached' : 'not_breached'}
        onChange={(value) =>
          list.setFilter(
            'slaBreached',
            value === null ? null : value === 'breached' ? 'true' : 'false',
          )
        }
        clearable
      />
      {customerId ? (
        <Button variant="default" onClick={() => list.setFilter('customerId', null)}>
          Clear customer filter
        </Button>
      ) : null}
      {hasFilter(filters) ? <ClearButton onClick={onClear} /> : null}
    </>
  );
}

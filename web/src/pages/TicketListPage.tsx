import { useState } from 'react';
import {
  Anchor,
  Badge,
  Box,
  Button,
  Card,
  Drawer,
  EmptyState,
  Group,
  Select,
  Skeleton,
  Stack,
  Text,
  type MantineTheme,
} from '@mantine/core';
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
import { useTeams } from '../api/teams';
import { useSlaPolicyList } from '../api/slaPolicies';
import { useTickets, type Ticket } from '../api/tickets';
import { ChannelBadge } from '../components/ChannelBadge';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { Person } from '../components/Person';
import { SlaBadge } from '../components/SlaBadge';
import { RelativeTime } from '../components/Time';
import { useNow } from '../components/useNow';
import { isUuid } from '../lib/ids';
import { NEWEST_FIRST, useListParams, type ListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { priorityLabel, statusColor, statusLabel } from '../lib/status';
import classes from './TicketListPage.module.css';
import { usePageTitle } from '../lib/pageTitle';

type Status = components['schemas']['TicketStatus'];
type Priority = components['schemas']['TicketPriority'];

export const STATUSES: Status[] = ['open', 'pending', 'resolved', 'closed'];
export const PRIORITIES: Priority[] = ['low', 'normal', 'high', 'urgent'];

/** The filter names in the URL. "Clear filters" removes all of them. */
const FILTER_KEYS = [
  'status',
  'priority',
  'customerId',
  'slaBreached',
  'assigneeId',
  'teamId',
] as const;

/** The channel column shows from the `md` breakpoint (D1). */
const fromMd = (theme: MantineTheme) => `(min-width: ${theme.breakpoints.md})`;

/** The values of the filter "Assignee". The URL never has a user ID (guideline 13.9). */
const ASSIGNEE_FILTERS = [
  { value: 'me', label: 'Assigned to me' },
  { value: 'none', label: 'Unassigned' },
];

/** The values of the filter "SLA breached". */
const SLA_FILTERS = [
  { value: 'breached', label: 'Breached' },
  { value: 'not_breached', label: 'Not breached' },
];

interface Filters {
  status: Status | undefined;
  priority: Priority | undefined;
  customerId: string | undefined;
  slaBreached: boolean | undefined;
  assigneeId: 'me' | 'none' | undefined;
  teamId: string | undefined;
}

/** Read the filters of the URL. A value that is not valid is ignored. */
function readFilters(params: URLSearchParams): Filters {
  const rawStatus = params.get('status');
  const rawPriority = params.get('priority');
  const rawCustomer = params.get('customerId');
  const rawSla = params.get('slaBreached');
  const rawAssignee = params.get('assigneeId');
  const rawTeam = params.get('teamId');
  return {
    status: STATUSES.find((s) => s === rawStatus),
    priority: PRIORITIES.find((p) => p === rawPriority),
    customerId: isUuid(rawCustomer) ? rawCustomer : undefined,
    slaBreached: rawSla === 'true' ? true : rawSla === 'false' ? false : undefined,
    assigneeId: rawAssignee === 'me' || rawAssignee === 'none' ? rawAssignee : undefined,
    teamId: isUuid(rawTeam) ? rawTeam : undefined,
  };
}

const hasFilter = (filters: Filters) => Object.values(filters).some((v) => v !== undefined);

/** The ticket list. The filters, the page size, and the page are in the URL (D1 to D4). */
export function TicketListPage() {
  usePageTitle('Tickets');
  const list = useListParams();
  const { paging } = list;
  const filters = readFilters(list.params);
  const { status, priority, customerId, slaBreached, assigneeId, teamId } = filters;
  const now = useNow();
  const policies = useSlaPolicyList();
  const [drawer, setDrawer] = useState(false);

  const query = useTickets({
    pageSize: paging.pageSize,
    ...(status ? { status } : {}),
    ...(priority ? { priority } : {}),
    ...(customerId ? { customerId } : {}),
    ...(slaBreached !== undefined ? { slaBreached } : {}),
    ...(assigneeId ? { assigneeId } : {}),
    ...(teamId ? { teamId } : {}),
    ...(paging.pageToken ? { pageToken: paging.pageToken } : {}),
  });
  const filtered = hasFilter(filters);
  const clear = () => list.clearFilters(FILTER_KEYS);

  const columns: DataTableColumn<Ticket>[] = [
    {
      accessor: 'subject',
      title: 'Ticket',
      // The subject has a minimum width, so a narrow table does not wrap it one word on a line (D11).
      cellsClassName: classes.subjectCell,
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
      render: (ticket) => <TicketStatus ticket={ticket} />,
    },
    {
      accessor: 'priority',
      title: 'Priority',
      noWrap: true,
      render: (ticket) => priorityLabel(ticket.priority),
    },
    {
      accessor: 'assignee',
      title: 'Assignee',
      noWrap: true,
      render: ({ assignment }) => <Assignee assignment={assignment} />,
    },
    {
      accessor: 'sla',
      title: 'SLA',
      noWrap: true,
      cellsClassName: classes.badgeCell,
      render: (ticket) => (
        <SlaBadge sla={ticket.sla} priority={ticket.priority} policies={policies} now={now} />
      ),
    },
    {
      accessor: 'channel',
      title: 'Channel',
      noWrap: true,
      visibleMediaQuery: fromMd,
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
    body = <TicketsSkeleton />;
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
        {/* A CSS switch gives no layout shift at the first paint (D11). */}
        <Box visibleFrom="sm">
          <DataTable
            {...dataTableDefaults}
            aria-label="Tickets"
            columns={columns}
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
          aria-label="Tickets"
          className={classes.cards}
        >
          {query.data.items.map((ticket) => (
            <TicketCard key={ticket.id} ticket={ticket} policies={policies} now={now} />
          ))}
        </Stack>
        <ListPager
          list={list}
          nextPageToken={query.data.nextPageToken}
          loading={query.isPlaceholderData}
          label="tickets"
          count={query.data.items.length}
        />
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
      <Group mb="md" align="flex-end" visibleFrom="sm" className={classes.filters}>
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
      <Drawer
        opened={drawer}
        closeButtonProps={{ 'aria-label': 'Close' }}
        attributes={{ header: { role: 'presentation' } }}
        onClose={() => setDrawer(false)}
        title="Filters"
      >
        <Stack>{inputs}</Stack>
      </Drawer>
      {body}
    </>
  );
}

/** The status badge of a ticket. The list and the page use the same texts and colors (D18). */
function TicketStatus({ ticket }: { ticket: Ticket }) {
  return <Badge color={statusColor(ticket.status)}>{statusLabel(ticket.status)}</Badge>;
}

function Assignee({ assignment }: { assignment: Ticket['assignment'] }) {
  return assignment?.assigneeId ? (
    <Person id={assignment.assigneeId} type={assignment.assigneeType} size="sm" />
  ) : (
    <Text size="sm" c="dimmed">
      Unassigned
    </Text>
  );
}

/** A ticket below `sm`: the subject, the status, the SLA, and the assignee (D11). */
function TicketCard({
  ticket,
  policies,
  now,
}: {
  ticket: Ticket;
  policies: ReturnType<typeof useSlaPolicyList>;
  now: number;
}) {
  return (
    <Card withBorder padding="sm" component="li" className={classes.card}>
      <Stack gap="xs">
        <Anchor component={Link} to={`/tickets/${ticket.id}`} className={classes.cardLink}>
          {`#${ticket.number} ${ticket.subject}`}
        </Anchor>
        <Group gap="xs">
          <TicketStatus ticket={ticket} />
          <SlaBadge sla={ticket.sla} priority={ticket.priority} policies={policies} now={now} />
        </Group>
        <Assignee assignment={ticket.assignment} />
      </Stack>
    </Card>
  );
}

/** The first load of the list: bars for the table, or cards below `sm` (guideline 8.3). */
function TicketsSkeleton() {
  return (
    <div role="status" aria-label="Loading tickets">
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
  const { status, priority, customerId, slaBreached, assigneeId, teamId } = filters;
  const teams = useTeams({ pageSize: 200 });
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
      <Select
        label="Assignee"
        placeholder="All"
        data={ASSIGNEE_FILTERS}
        value={assigneeId ?? null}
        onChange={(value) => list.setFilter('assigneeId', value)}
        clearable
      />
      <Select
        label="Team"
        placeholder="All"
        data={(teams.data?.items ?? []).map((team) => ({ value: team.id, label: team.name }))}
        value={teamId ?? null}
        onChange={(value) => list.setFilter('teamId', value)}
        error={teams.isError ? 'The teams did not load.' : undefined}
        searchable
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

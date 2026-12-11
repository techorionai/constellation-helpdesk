import { useState } from 'react';
import {
  Anchor,
  Box,
  Button,
  Drawer,
  Group,
  Pill,
  Select,
  Skeleton,
  Stack,
  Text,
} from '@mantine/core';
import { Link } from 'react-router';
import { DataTable, type DataTableColumn } from 'mantine-datatable';
import { IconFilter, IconFilterOff, IconPlus, IconTicketOff, IconUser } from '@tabler/icons-react';
import {
  ICON_MD,
  ICON_SM,
  ICON_STROKE,
  PageHeader,
  ScopeGate,
  dataTableDefaults,
  useAuth,
} from '@techorionai/constellation-ui-kit';
import type { components } from '../api/schema';
import { useCustomer } from '../api/customers';
import { useTeams } from '../api/teams';
import { useSlaPolicyList } from '../api/slaPolicies';
import { useTickets, type Ticket } from '../api/tickets';
import { InvalidPageAlert, ListPager, isInvalidPageToken } from '../components/ListPager';
import { LoadError } from '../components/messages';
import { Person, personText } from '../components/Person';
import { SlaText } from '../components/SlaText';
import { RelativeTime } from '../components/Time';
import {
  Bar,
  ClearFilters,
  ListEmpty,
  TicketPriorityLabel,
  TicketStatusDot,
  skeletonRows,
  vary,
} from '../components/ui';
import { useNow } from '../components/useNow';
import { isUuid } from '../lib/ids';
import { NEWEST_FIRST, useListParams, type ListParams } from '../lib/paging';
import { SCOPE } from '../lib/scopes';
import { statusLabel, priorityLabel } from '../lib/status';
import classes from '../components/hd.module.css';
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

/** One width for each column, in the table and in its skeleton, so the layout does not move (UD21). */
const WIDTH = { status: 110, priority: 100, assignee: 200, sla: 170 };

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

const filterCount = (filters: Filters) =>
  Object.values(filters).filter((v) => v !== undefined).length;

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
  const { hasScope } = useAuth();
  // The names of the team and the customer filter are in the sentence of the empty list (R21).
  const teams = useTeams({ pageSize: 200 });
  const customerFilter = useCustomer(customerId ?? '', {
    enabled: customerId !== undefined && hasScope(SCOPE.customerRead),
  });
  const teamName = teams.data?.items.find((team) => team.id === teamId)?.name;
  const customerName = customerFilter.data?.name;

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
  const count = filterCount(filters);
  const filtered = count > 0;
  const clear = () => list.clearFilters(FILTER_KEYS);
  const empty = query.isSuccess && query.data.items.length === 0 && paging.pageToken === undefined;
  // With no ticket and no filter value, the page has no toolbar and no header button (UD30, DP4).
  const bare = empty && !filtered;

  const columns: DataTableColumn<Ticket>[] = [
    {
      accessor: 'subject',
      title: 'Ticket',
      render: (ticket) => (
        <Box miw={240}>
          <Anchor
            component={Link}
            to={`/tickets/${ticket.id}`}
            className={classes.rowTitle}
            size="sm"
            lineClamp={1}
          >
            {ticket.subject}
          </Anchor>
          <div className={classes.meta}>
            #{ticket.number} · Created <RelativeTime value={ticket.createdAt} />
          </div>
        </Box>
      ),
    },
    {
      accessor: 'status',
      title: 'Status',
      width: WIDTH.status,
      noWrap: true,
      render: (ticket) => <TicketStatusDot status={ticket.status} />,
    },
    {
      accessor: 'priority',
      title: 'Priority',
      width: WIDTH.priority,
      noWrap: true,
      render: (ticket) => <TicketPriorityLabel priority={ticket.priority} />,
    },
    {
      accessor: 'assignee',
      title: 'Assignee',
      width: WIDTH.assignee,
      noWrap: true,
      render: ({ assignment }) => <Assignee assignment={assignment} />,
    },
    {
      accessor: 'sla',
      title: 'SLA',
      width: WIDTH.sla,
      noWrap: true,
      render: (ticket) => (
        <SlaText sla={ticket.sla} priority={ticket.priority} policies={policies} now={now} />
      ),
    },
  ];

  let body;
  if (query.isPending) {
    body = <TicketsSkeleton />;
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
    body = filtered ? (
      <ListEmpty
        icon={<IconFilterOff size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
        title="No tickets match these filters"
        text={noMatchText(filters, { team: teamName, customer: customerName })}
        action={<ClearFilters onClick={clear} />}
      />
    ) : (
      <ListEmpty
        icon={<IconTicketOff size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
        title="No tickets"
        text="No ticket exists yet. A ticket starts from an email, the web form, or New ticket."
        action={
          <ScopeGate scope={SCOPE.ticketWrite}>
            <Button
              component={Link}
              to="/tickets/new"
              leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
            >
              New ticket
            </Button>
          </ScopeGate>
        }
      />
    );
  } else {
    body = (
      <>
        {/* A CSS switch gives no layout shift at the first paint (D11). */}
        <Box visibleFrom="sm">
          <DataTable
            {...dataTableDefaults}
            withTableBorder={false}
            borderRadius={0}
            minHeight={0}
            aria-label="Tickets"
            columns={columns}
            records={query.data.items}
            fetching={query.isPlaceholderData}
          />
        </Box>
        <Box component="ul" hiddenFrom="sm" aria-label="Tickets" className={classes.cards}>
          {query.data.items.map((ticket) => (
            <TicketCard key={ticket.id} ticket={ticket} policies={policies} now={now} />
          ))}
        </Box>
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

  const inputs = <TicketFilterInputs filters={filters} list={list} />;
  return (
    <>
      <PageHeader
        title="Tickets"
        description={NEWEST_FIRST}
        actions={
          bare ? undefined : (
            <ScopeGate scope={SCOPE.ticketWrite}>
              <Button
                component={Link}
                to={customerId ? `/tickets/new?customerId=${customerId}` : '/tickets/new'}
                leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
              >
                New ticket
              </Button>
            </ScopeGate>
          )
        }
      />
      <div className={classes.listCard}>
        {bare ? null : (
          <div className={classes.toolbar}>
            {/* One set of filter inputs is in the DOM: in the toolbar, or in the open Drawer. */}
            <Group gap="xs" align="flex-end" visibleFrom="sm">
              {drawer ? null : (
                <>
                  {inputs}
                  {filtered ? <ClearFilters onClick={clear} /> : null}
                </>
              )}
            </Group>
            <Stack gap="xs" hiddenFrom="sm" w="100%">
              <Group gap="xs" justify="space-between">
                <Button
                  variant="default"
                  leftSection={
                    <IconFilter size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                  }
                  onClick={() => setDrawer(true)}
                >
                  {count > 0 ? `Filters (${count})` : 'Filters'}
                </Button>
                {count > 0 ? <ClearFilters text="Clear" onClick={clear} /> : null}
              </Group>
              {customerId ? <CustomerPill customerId={customerId} list={list} /> : null}
            </Stack>
          </div>
        )}
        {body}
      </div>
      <Drawer
        opened={drawer}
        closeButtonProps={{ 'aria-label': 'Close' }}
        attributes={{ header: { role: 'presentation' } }}
        onClose={() => setDrawer(false)}
        title="Filters"
        classNames={{ content: classes.drawerPanel, header: classes.drawerHeader }}
      >
        <Stack gap="md" p="lg">
          {inputs}
          {filtered ? <ClearFilters onClick={clear} /> : null}
        </Stack>
      </Drawer>
    </>
  );
}

/** The sentence of the empty list with filters. It names the filter values. */
function noMatchText(
  filters: Filters,
  names: { team: string | undefined; customer: string | undefined } = {
    team: undefined,
    customer: undefined,
  },
): string {
  const parts: string[] = [];
  if (filters.status) parts.push(`has the status ${statusLabel(filters.status)}`);
  if (filters.priority) parts.push(`has the priority ${priorityLabel(filters.priority)}`);
  if (filters.assigneeId) {
    parts.push(filters.assigneeId === 'me' ? 'is assigned to you' : 'has no assignee');
  }
  if (filters.teamId) {
    parts.push(names.team ? `is in the ${names.team} team` : 'is in the chosen team');
  }
  if (filters.slaBreached !== undefined) {
    parts.push(filters.slaBreached ? 'has a breached SLA' : 'has no breached SLA');
  }
  if (filters.customerId) {
    parts.push(names.customer ? `is for ${names.customer}` : 'is for the chosen customer');
  }
  // The last part follows "and" (R21).
  const last = parts.pop();
  const list =
    parts.length === 0
      ? (last ?? '')
      : parts.length === 1
        ? `${parts[0]} and ${last}`
        : `${parts.join(', ')}, and ${last}`;
  return `No ticket ${list}. Change or clear the filters.`;
}

function Assignee({ assignment }: { assignment: Ticket['assignment'] }) {
  return assignment?.assigneeId ? (
    <Person id={assignment.assigneeId} type={assignment.assigneeType} size="sm" />
  ) : (
    <Group gap={8} wrap="nowrap">
      <span className={classes.emptyAvatar} aria-hidden="true">
        <IconUser size={14} stroke={ICON_STROKE} />
      </span>
      <Text size="sm" c="dimmed">
        Unassigned
      </Text>
    </Group>
  );
}

/** A ticket below `sm`: the subject, the status, the priority, the SLA, and the meta line (D11). */
function TicketCard({
  ticket,
  policies,
  now,
}: {
  ticket: Ticket;
  policies: ReturnType<typeof useSlaPolicyList>;
  now: number;
}) {
  const { user } = useAuth();
  const assignee = ticket.assignment?.assigneeId
    ? personText(ticket.assignment.assigneeId, ticket.assignment.assigneeType, user)
    : 'Unassigned';
  return (
    <li>
      <Anchor
        component={Link}
        to={`/tickets/${ticket.id}`}
        className={classes.rowTitle}
        size="sm"
        lineClamp={2}
      >
        {ticket.subject}
      </Anchor>
      <Group gap={10} mt={6} className={classes.tightRows}>
        <TicketStatusDot status={ticket.status} />
        <TicketPriorityLabel priority={ticket.priority} />
        <SlaText sla={ticket.sla} priority={ticket.priority} policies={policies} now={now} />
      </Group>
      <div className={classes.meta}>
        #{ticket.number} · {assignee} · <RelativeTime value={ticket.createdAt} />
      </div>
    </li>
  );
}

/**
 * The first load of the list. The table keeps its real column header row and its column widths,
 * and each row has the real height. Below `sm` the skeleton is cards (UD21).
 */
function TicketsSkeleton() {
  return (
    <div role="status" aria-label="Loading tickets">
      <Box visibleFrom="sm">
        <DataTable
          {...dataTableDefaults}
          withTableBorder={false}
          borderRadius={0}
          minHeight={0}
          highlightOnHover={false}
          aria-hidden="true"
          records={skeletonRows(8)}
          columns={[
            {
              accessor: 'subject',
              title: 'Ticket',
              render: (r) => (
                <Box miw={240}>
                  <Bar w={vary(r.i, 62)} h={12} lh={20} />
                  <Bar w={180} h={8} lh={21} />
                </Box>
              ),
            },
            {
              accessor: 'status',
              title: 'Status',
              width: WIDTH.status,
              noWrap: true,
              render: (r) => <Bar w={r.i % 3 === 2 ? 72 : 58} h={20} lh={20} />,
            },
            {
              accessor: 'priority',
              title: 'Priority',
              width: WIDTH.priority,
              noWrap: true,
              render: (r) => (
                <Group gap={6} wrap="nowrap">
                  <Skeleton h={14} w={14} />
                  <Bar w={r.i % 2 ? 52 : 44} h={10} />
                </Group>
              ),
            },
            {
              accessor: 'assignee',
              title: 'Assignee',
              width: WIDTH.assignee,
              noWrap: true,
              render: (r) => (
                <Group gap={8} wrap="nowrap">
                  <Skeleton h={26} w={26} circle />
                  <Bar w={r.i % 3 ? 96 : 110} h={10} />
                </Group>
              ),
            },
            {
              accessor: 'sla',
              title: 'SLA',
              width: WIDTH.sla,
              noWrap: true,
              render: (r) => <Bar w={r.i % 2 ? 120 : 96} h={10} />,
            },
          ]}
        />
      </Box>
      <Box component="ul" hiddenFrom="sm" className={classes.cards}>
        {Array.from({ length: 6 }, (_, i) => (
          <li key={i}>
            <Bar w={vary(i, 85, 15)} h={12} />
            <Group gap={10} mt={6} wrap="nowrap">
              <Skeleton h={20} w={58} />
              <Group gap={6} wrap="nowrap">
                <Skeleton h={14} w={14} />
                <Bar w={44} h={10} />
              </Group>
              <Bar w={110} h={10} />
            </Group>
            <Bar w="60%" h={8} lh={20} />
          </li>
        ))}
      </Box>
    </div>
  );
}

/** The customer filter from "View all tickets" of the customer page (D16). */
function CustomerPill({ customerId, list }: { customerId: string; list: ListParams }) {
  const { hasScope } = useAuth();
  const canRead = hasScope(SCOPE.customerRead);
  const customer = useCustomer(customerId, { enabled: canRead });
  const name = canRead && customer.data ? customer.data.name : 'One customer';
  return (
    <Stack gap={2}>
      <Text component="span" size="xs" fw={500} c="dimmed">
        Customer
      </Text>
      <Group h={36} align="center">
        <Pill
          size="md"
          className={classes.filterPill}
          withRemoveButton
          removeButtonProps={{
            'aria-label': 'Remove the customer filter',
            'aria-hidden': false,
            tabIndex: 0,
          }}
          onRemove={() => list.setFilter('customerId', null)}
        >
          {name}
        </Pill>
      </Group>
    </Stack>
  );
}

const COMPACT_LABEL = {
  label: {
    fontSize: 'var(--mantine-font-size-xs)',
    fontWeight: 500,
    color: 'var(--mantine-color-dimmed)',
    marginBottom: 2,
  },
};

/** The filters of the ticket list. They are in the toolbar, or in a `Drawer` below `sm` (D4, D8). */
function TicketFilterInputs({ filters, list }: { filters: Filters; list: ListParams }) {
  const { status, priority, customerId, slaBreached, assigneeId, teamId } = filters;
  const teams = useTeams({ pageSize: 200 });
  const field = (
    label: string,
    width: number,
    props: {
      data: { value: string; label: string }[];
      value: string | null;
      onChange: (value: string | null) => void;
      error?: string | undefined;
      searchable?: boolean;
    },
  ) => (
    <Select
      label={label}
      styles={COMPACT_LABEL}
      // A long value ends with an ellipsis. The full value is in the title (R22).
      classNames={{ input: classes.ellipsisInput ?? '' }}
      title={props.data.find((option) => option.value === props.value)?.label ?? ''}
      placeholder="Any"
      clearable
      clearSectionMode="clear"
      clearButtonProps={{ 'aria-label': `Clear ${label}`, className: classes.clear ?? '' }}
      w={{ base: '100%', sm: width }}
      comboboxProps={{ width: 180 }}
      {...props}
    />
  );
  return (
    <>
      {field('Status', 120, {
        data: STATUSES.map((value) => ({ value, label: statusLabel(value) })),
        value: status ?? null,
        onChange: (value) => list.setFilter('status', value),
      })}
      {field('Priority', 120, {
        data: PRIORITIES.map((value) => ({ value, label: priorityLabel(value) })),
        value: priority ?? null,
        onChange: (value) => list.setFilter('priority', value),
      })}
      {field('Assignee', 136, {
        data: ASSIGNEE_FILTERS,
        value: assigneeId ?? null,
        onChange: (value) => list.setFilter('assigneeId', value),
      })}
      {field('Team', 120, {
        data: (teams.data?.items ?? []).map((team) => ({ value: team.id, label: team.name })),
        value: teamId ?? null,
        onChange: (value) => list.setFilter('teamId', value),
        error: teams.isError ? 'The teams did not load.' : undefined,
        searchable: true,
      })}
      {field('SLA breached', 136, {
        data: SLA_FILTERS,
        value: slaBreached === undefined ? null : slaBreached ? 'breached' : 'not_breached',
        onChange: (value) =>
          list.setFilter(
            'slaBreached',
            value === null ? null : value === 'breached' ? 'true' : 'false',
          ),
      })}
      {customerId ? (
        <Box visibleFrom="sm">
          <CustomerPill customerId={customerId} list={list} />
        </Box>
      ) : null}
    </>
  );
}

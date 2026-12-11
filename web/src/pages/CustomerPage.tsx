import { useEffect, useRef, useState } from 'react';
import {
  ActionIcon,
  Anchor,
  Box,
  Breadcrumbs,
  Button,
  Group,
  Menu,
  Paper,
  Skeleton,
  Stack,
  Text,
  Title,
} from '@mantine/core';
import {
  IconChevronRight,
  IconDots,
  IconPencil,
  IconPlus,
  IconTicketOff,
} from '@tabler/icons-react';
import { Link, useParams } from 'react-router';
import { DataTable } from 'mantine-datatable';
import {
  ICON_MD,
  ICON_SM,
  ICON_STROKE,
  ICON_XS,
  PageHeader,
  PersonAvatar,
  PropertyList,
  RecordDetailLayout,
  ScopeGate,
  dataTableDefaults,
  notifySuccess,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useCustomer, useUpdateCustomer } from '../api/customers';
import { isNotFound } from '../api/problemToForm';
import { useSlaPolicyList } from '../api/slaPolicies';
import { useTickets, type Ticket } from '../api/tickets';
import { LoadError } from '../components/messages';
import { SlaText } from '../components/SlaText';
import { TextFieldEdit, problemText } from '../components/TextFieldEdit';
import { DateTime, RelativeTime } from '../components/Time';
import {
  Bar,
  EmailText,
  ListEmpty,
  TicketPriorityLabel,
  TicketStatusDot,
  skeletonRows,
} from '../components/ui';
import { useNow } from '../components/useNow';
import { email as emailRule, name as nameRule, phone as phoneRule } from '../forms/schemas';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { isUuid } from '../lib/ids';
import { usePageTitle } from '../lib/pageTitle';
import { SCOPE } from '../lib/scopes';
import classes from '../components/hd.module.css';
import { NotFound } from './NotFound';

/** The customer page shows the first 25 tickets in a `DataTable` (D15). */
const TICKET_PAGE_SIZE = 25;

export const NO_TICKET_PERMISSION_TEXT = 'You do not have permission to see the tickets.';
export const TICKETS_LIMIT_TEXT = 'Newest first. The list shows the first 25 tickets.';

/** The customer page at /customers/:customerId. */
export function CustomerPage() {
  const { customerId } = useParams();
  if (!isUuid(customerId)) return <NotFound />;
  return <CustomerView key={customerId} customerId={customerId} />;
}

/** The breadcrumb of the page: "Customers" only (D12). */
function CustomerBreadcrumbs() {
  return (
    <Breadcrumbs
      separator={<IconChevronRight size={ICON_XS} stroke={ICON_STROKE} aria-hidden="true" />}
      separatorMargin={6}
    >
      <Anchor component={Link} to="/customers" size="sm">
        Customers
      </Anchor>
    </Breadcrumbs>
  );
}

function CustomerView({ customerId }: { customerId: string }) {
  const customer = useCustomer(customerId);
  const update = useUpdateCustomer();
  const canWrite = useAuth().hasScope(SCOPE.customerWrite);
  const [editing, setEditing] = useState<'name' | 'email' | null>(null);
  const [editingPhone, setEditingPhone] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  const restoreMenuFocus = useRef(false);
  // An open edit view is a change that is not saved. A router has one blocker, so one guard.
  const dirty = editing !== null || editingPhone;
  useUnsavedChangesGuard(() => dirty);
  useEffect(() => {
    if (editing === null && restoreMenuFocus.current) {
      restoreMenuFocus.current = false;
      menuButton.current?.focus();
    }
  });
  // The title has no customer name (D3 of the first plan). `NotFound` sets its own title.
  usePageTitle(customer.isError && isNotFound(customer.error) ? null : 'Customer');

  if (customer.isPending) return <CustomerSkeleton />;
  if (customer.isError) {
    return isNotFound(customer.error) ? (
      <NotFound />
    ) : (
      <>
        <PageHeader title="Customer" breadcrumbs={<CustomerBreadcrumbs />} />
        <LoadError problem={customer.error} onRetry={() => void customer.refetch()} />
      </>
    );
  }
  const data = customer.data;

  /** Save one field with one `PATCH`. A rejection shows the error text in the edit view. */
  function save(field: 'name' | 'email' | 'phone', title: string) {
    return (value: string): Promise<void> =>
      update.mutateAsync({ id: data.id, body: { [field]: value } }).then(
        () => void notifySuccess(title, `The ${field} is changed.`),
        (problem: Problem) => Promise.reject(new Error(problemText(problem, field))),
      );
  }

  // The identity block (UD11): the avatar, the h1, and the email below the h1.
  const header = (
    <>
      <Stack gap={4} mb="lg">
        <nav aria-label="Breadcrumb">
          <CustomerBreadcrumbs />
        </nav>
        <div className={classes.identityRow}>
          <Group gap="md" wrap="nowrap" align="center" className={classes.identity}>
            <PersonAvatar name={data.name} size="md" />
            <Box miw={0}>
              <Title order={1} className={classes.wrapAnywhere}>
                {data.name}
              </Title>
              <Text size="sm" c="dimmed">
                <EmailText email={data.email} />
              </Text>
            </Box>
          </Group>
          <Group gap="sm" wrap="nowrap" className={classes.noShrink}>
            <ScopeGate scope={SCOPE.ticketWrite}>
              <Button
                component={Link}
                to={`/tickets/new?customerId=${data.id}`}
                leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
              >
                New ticket
              </Button>
            </ScopeGate>
            {canWrite ? (
              <Menu position="bottom-end" withinPortal>
                <Menu.Target>
                  <ActionIcon
                    ref={menuButton}
                    variant="default"
                    size={36}
                    aria-label="More actions"
                  >
                    <IconDots size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  <Menu.Item
                    leftSection={
                      <IconPencil size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                    }
                    onClick={() => setEditing('name')}
                  >
                    Edit name
                  </Menu.Item>
                  <Menu.Item
                    leftSection={
                      <IconPencil size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                    }
                    onClick={() => setEditing('email')}
                  >
                    Edit email
                  </Menu.Item>
                </Menu.Dropdown>
              </Menu>
            ) : null}
          </Group>
        </div>
      </Stack>
      {editing === 'name' ? (
        <TextFieldEdit
          label="Name"
          value={data.name}
          onSave={save('name', 'Name changed')}
          validate={(value) => nameRule(value) ?? null}
          onClose={() => {
            restoreMenuFocus.current = true;
            setEditing(null);
          }}
        />
      ) : null}
      {editing === 'email' ? (
        <TextFieldEdit
          label="Email"
          value={data.email}
          onSave={save('email', 'Email changed')}
          validate={(value) => emailRule(value) ?? null}
          onClose={() => {
            restoreMenuFocus.current = true;
            setEditing(null);
          }}
        />
      ) : null}
    </>
  );

  const main = (
    // The tickets and the link to the ticket list need the ticket read scope (guideline 13.2).
    <ScopeGate
      scope={SCOPE.ticketRead}
      fallback={<Text c="dimmed">{NO_TICKET_PERMISSION_TEXT}</Text>}
    >
      <CustomerTickets customerId={data.id} />
    </ScopeGate>
  );

  const side = (
    <Stack gap="lg">
      <Stack gap="sm">
        <div className="constellation-overline">Contact</div>
        <PhoneField
          value={data.phone ?? ''}
          canEdit={canWrite}
          editing={editingPhone}
          onEditingChange={setEditingPhone}
          onSave={save('phone', 'Phone changed')}
          validate={(value) => phoneRule(data.phone !== undefined)(value) ?? null}
        />
      </Stack>
      <Stack gap="sm">
        <div className="constellation-overline">Details</div>
        <PropertyList
          items={[
            { label: 'Created', value: <DateTime value={data.createdAt} /> },
            { label: 'Changed', value: <DateTime value={data.updatedAt} /> },
          ]}
        />
      </Stack>
    </Stack>
  );

  return (
    <RecordDetailLayout header={header} main={main} side={side} sideLabel="Customer details" />
  );
}

/**
 * The phone of the side panel with a read view and an edit button. The edit view is the
 * `TextFieldEdit` of the app (D8 of plan 024). The page owns the open state, so the page guard
 * can ask before the user leaves the page with an open edit view (U27).
 */
function PhoneField({
  value,
  canEdit,
  editing,
  onEditingChange,
  onSave,
  validate,
}: {
  value: string;
  canEdit: boolean;
  editing: boolean;
  onEditingChange: (editing: boolean) => void;
  onSave: (value: string) => Promise<void>;
  validate: (value: string) => string | null;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const restoreFocus = useRef(false);
  useEffect(() => {
    if (!editing && restoreFocus.current) {
      restoreFocus.current = false;
      button.current?.focus();
    }
  });
  if (editing) {
    return (
      <TextFieldEdit
        label="Phone"
        value={value}
        onSave={onSave}
        validate={validate}
        onClose={() => {
          restoreFocus.current = true;
          onEditingChange(false);
        }}
      />
    );
  }
  const text =
    value === '' ? (
      <Text size="sm" c="dimmed">
        No phone number
      </Text>
    ) : (
      <Text size="sm" className={`${classes.num} ${classes.wrapAnywhere}`}>
        {value}
      </Text>
    );
  return (
    <PropertyList
      items={[
        {
          label: 'Phone',
          value: (
            <Group gap={6} wrap="nowrap" align="flex-start" justify="space-between" w="100%">
              <Box miw={0}>{text}</Box>
              {canEdit ? (
                <ActionIcon
                  ref={button}
                  variant="subtle"
                  color="gray"
                  size="sm"
                  aria-label="Edit phone"
                  onClick={() => onEditingChange(true)}
                >
                  <IconPencil size={ICON_XS} stroke={ICON_STROKE} aria-hidden="true" />
                </ActionIcon>
              ) : null}
            </Group>
          ),
        },
      ]}
    />
  );
}

/** The first tickets of a customer and the link to all tickets (D15). */
function CustomerTickets({ customerId }: { customerId: string }) {
  const tickets = useTickets({ customerId, pageSize: TICKET_PAGE_SIZE });
  const policies = useSlaPolicyList();
  const now = useNow();

  let body;
  let link = true;
  if (tickets.isPending) {
    body = (
      <div role="status" aria-label="Loading the tickets" className={classes.panelEdge}>
        <DataTable
          {...dataTableDefaults}
          withTableBorder={false}
          borderRadius={0}
          minHeight={0}
          highlightOnHover={false}
          aria-hidden="true"
          records={skeletonRows(3)}
          columns={[
            {
              accessor: 'subject',
              title: 'Ticket',
              render: (r) => (
                <Box miw={200}>
                  <Bar w={r.i % 2 ? 220 : 180} h={12} />
                  <Bar w={140} h={8} lh={21} />
                </Box>
              ),
            },
            {
              accessor: 'status',
              title: 'Status',
              width: 100,
              render: () => <Bar w={58} h={20} />,
            },
            { accessor: 'priority', title: 'Priority', width: 92, render: () => <Bar w={52} /> },
            { accessor: 'sla', title: 'SLA', width: 176, render: () => <Bar w={110} /> },
          ]}
        />
      </div>
    );
  } else if (tickets.isError) {
    body = <LoadError problem={tickets.error} onRetry={() => void tickets.refetch()} />;
  } else if (tickets.data.items.length === 0) {
    link = false;
    body = (
      <ListEmpty
        icon={<IconTicketOff size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
        title="No tickets"
        text="This customer has no ticket."
        order={3}
      />
    );
  } else {
    body = (
      <>
        <Box visibleFrom="sm" className={classes.panelEdge}>
          <DataTable<Ticket>
            {...dataTableDefaults}
            withTableBorder={false}
            borderRadius={0}
            minHeight={0}
            aria-label="Tickets of the customer"
            records={tickets.data.items}
            columns={[
              {
                accessor: 'subject',
                title: 'Ticket',
                render: (ticket) => (
                  <Box miw={200}>
                    <Anchor
                      component={Link}
                      to={`/tickets/${ticket.id}`}
                      className={classes.rowTitle}
                      size="sm"
                      lineClamp={1}
                      title={ticket.subject}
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
                width: 100,
                noWrap: true,
                render: (ticket) => <TicketStatusDot status={ticket.status} />,
              },
              {
                accessor: 'priority',
                title: 'Priority',
                width: 92,
                noWrap: true,
                render: (ticket) => <TicketPriorityLabel priority={ticket.priority} />,
              },
              {
                accessor: 'sla',
                title: 'SLA',
                width: 176,
                noWrap: true,
                render: (ticket) => (
                  <SlaText
                    sla={ticket.sla}
                    priority={ticket.priority}
                    policies={policies}
                    now={now}
                  />
                ),
              },
            ]}
          />
        </Box>
        <Box
          component="ul"
          hiddenFrom="sm"
          aria-label="Tickets of the customer"
          className={`${classes.cards} ${classes.panelEdge}`}
        >
          {tickets.data.items.map((ticket) => (
            <li key={ticket.id}>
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
                <SlaText
                  sla={ticket.sla}
                  priority={ticket.priority}
                  policies={policies}
                  now={now}
                />
              </Group>
              <div className={classes.meta}>
                #{ticket.number} · Created <RelativeTime value={ticket.createdAt} />
              </div>
            </li>
          ))}
        </Box>
        {tickets.data.nextPageToken ? (
          <Text size="xs" c="dimmed" mt="sm">
            {TICKETS_LIMIT_TEXT}
          </Text>
        ) : null}
      </>
    );
  }

  return (
    <Paper p={{ base: 'md', sm: 'lg' }} component="section" aria-labelledby="customer-tickets">
      <Group justify="space-between" mb="sm">
        <Title order={2} id="customer-tickets">
          Tickets
        </Title>
        {link ? (
          <Anchor component={Link} to={`/tickets?customerId=${customerId}`} size="sm">
            View all tickets
          </Anchor>
        ) : null}
      </Group>
      {body}
    </Paper>
  );
}

/** The first load of the page: skeletons in the shape of the page (D16). */
function CustomerSkeleton() {
  return (
    <div role="status" aria-label="Loading the customer">
      <RecordDetailLayout
        header={
          <Stack gap="xs" mb="lg">
            <Skeleton h="sm" w="20%" />
            <Group gap="md" wrap="nowrap">
              <Skeleton h={38} w={38} circle />
              <Stack gap={6} className={classes.grow}>
                <Skeleton h="xl" w="40%" />
                <Skeleton h="sm" w="30%" />
              </Stack>
            </Group>
          </Stack>
        }
        main={
          <Stack gap="md">
            <Skeleton h="3rem" />
            <Skeleton h="6rem" />
          </Stack>
        }
        side={
          <Stack gap="md">
            <Skeleton h="3rem" />
            <Skeleton h="3rem" />
            <Skeleton h="2rem" />
          </Stack>
        }
        sideLabel="Customer details"
      />
    </div>
  );
}

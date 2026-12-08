import { useEffect, useRef, useState } from 'react';
import {
  ActionIcon,
  Anchor,
  Badge,
  Breadcrumbs,
  Button,
  EmptyState,
  Group,
  Skeleton,
  Stack,
  Table,
  Text,
  Title,
} from '@mantine/core';
import { IconPencil, IconPlus, IconTicketOff } from '@tabler/icons-react';
import { Link, useParams } from 'react-router';
import {
  ICON_SM,
  ICON_STROKE_LG,
  ICON_STROKE_SM,
  ICON_XL,
  PageHeader,
  RecordDetailLayout,
  ScopeGate,
  notifySuccess,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useCustomer, useUpdateCustomer, type Customer } from '../api/customers';
import { isNotFound } from '../api/problemToForm';
import { useTickets } from '../api/tickets';
import { LoadError } from '../components/messages';
import { TableSkeleton } from '../components/TableSkeleton';
import { TextFieldEdit, problemText } from '../components/TextFieldEdit';
import { DateTime } from '../components/Time';
import { email as emailRule, name as nameRule, phone as phoneRule } from '../forms/schemas';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { isUuid } from '../lib/ids';
import { usePageTitle } from '../lib/pageTitle';
import { SCOPE } from '../lib/scopes';
import { priorityLabel, statusColor, statusLabel } from '../lib/status';
import sideClasses from '../components/SidePanel.module.css';
import classes from './TicketListPage.module.css';
import headerClasses from './CustomerPage.module.css';
import { NotFound } from './NotFound';

/** The customer page shows the first 25 tickets in a `Table` (D15). */
const TICKET_PAGE_SIZE = 25;

export const NO_TICKET_PERMISSION_TEXT = 'You do not have permission to see the tickets.';
export const TICKETS_LIMIT_TEXT = 'The list shows the first 25 tickets.';

/** The customer page at /customers/:customerId. */
export function CustomerPage() {
  const { customerId } = useParams();
  if (!isUuid(customerId)) return <NotFound />;
  return <CustomerView key={customerId} customerId={customerId} />;
}

/** The breadcrumb of the page: "Customers" only (D12). */
function CustomerBreadcrumbs() {
  return (
    <Breadcrumbs>
      <Anchor component={Link} to="/customers">
        Customers
      </Anchor>
    </Breadcrumbs>
  );
}

function CustomerView({ customerId }: { customerId: string }) {
  const customer = useCustomer(customerId);
  const update = useUpdateCustomer();
  const canWrite = useAuth().hasScope(SCOPE.customerWrite);
  const [editingName, setEditingName] = useState(false);
  const [editingEmail, setEditingEmail] = useState(false);
  const [editingPhone, setEditingPhone] = useState(false);
  const nameButton = useRef<HTMLButtonElement>(null);
  const restoreNameFocus = useRef(false);
  // An open edit view is a change that is not saved. A router has one blocker, so one guard.
  const dirty = editingName || editingEmail || editingPhone;
  useUnsavedChangesGuard(() => dirty);
  useEffect(() => {
    if (!editingName && restoreNameFocus.current) {
      restoreNameFocus.current = false;
      nameButton.current?.focus();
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

  const header = (
    <>
      <Stack gap={4} mb="lg">
        <nav aria-label="Breadcrumb">
          <CustomerBreadcrumbs />
        </nav>
        <div className={headerClasses.headerRow}>
          <div className={headerClasses.titleBlock}>
            <Title order={1} className={headerClasses.title}>
              {data.name}
            </Title>{' '}
            {canWrite ? (
              <ActionIcon
                ref={nameButton}
                variant="subtle"
                color="gray"
                aria-label="Edit name"
                onClick={() => setEditingName(true)}
              >
                <IconPencil size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
              </ActionIcon>
            ) : null}
          </div>
          <div className={headerClasses.actions}>
            <ScopeGate scope={SCOPE.ticketWrite}>
              <Button
                component={Link}
                to={`/tickets/new?customerId=${data.id}`}
                leftSection={<IconPlus size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
              >
                New ticket
              </Button>
            </ScopeGate>
          </div>
        </div>
      </Stack>
      {editingName ? (
        <TextFieldEdit
          label="Name"
          value={data.name}
          onSave={save('name', 'Name changed')}
          validate={(value) => nameRule(value) ?? null}
          onClose={() => {
            restoreNameFocus.current = true;
            setEditingName(false);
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
    <Stack gap="lg" className={sideClasses.fields}>
      <CustomerTextField
        label="Email"
        value={data.email}
        canEdit={canWrite}
        emptyText="No email address"
        editing={editingEmail}
        onEditingChange={setEditingEmail}
        onSave={save('email', 'Email changed')}
        validate={(value) => emailRule(value) ?? null}
      />
      <CustomerTextField
        label="Phone"
        value={data.phone ?? ''}
        canEdit={canWrite}
        emptyText="No phone number"
        editing={editingPhone}
        onEditingChange={setEditingPhone}
        onSave={save('phone', 'Phone changed')}
        validate={(value) => phoneRule(data.phone !== undefined)(value) ?? null}
      />
      <CustomerTimes customer={data} />
    </Stack>
  );

  return (
    <RecordDetailLayout header={header} main={main} side={side} sideLabel="Customer details" />
  );
}

/**
 * A field of the side panel with a read view and a pencil button. The edit view is the
 * `TextFieldEdit` of the app (D8 of plan 024). The page owns the open state, so the page guard
 * can ask before the user leaves the page with an open edit view (U27).
 */
function CustomerTextField({
  label,
  value,
  emptyText,
  canEdit,
  editing,
  onEditingChange,
  onSave,
  validate,
}: {
  label: string;
  value: string;
  emptyText: string;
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
        label={label}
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
  return (
    <div>
      <Text size="sm" c="dimmed">
        {label}
      </Text>
      <Group gap="xs" wrap="nowrap">
        <Text c={value ? undefined : 'dimmed'} className={classes.cardText}>
          {value || emptyText}
        </Text>
        {canEdit ? (
          <ActionIcon
            ref={button}
            variant="subtle"
            color="gray"
            aria-label={`Edit ${label.toLowerCase()}`}
            onClick={() => onEditingChange(true)}
          >
            <IconPencil size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
          </ActionIcon>
        ) : null}
      </Group>
    </div>
  );
}

/** The created and changed times in one small dimmed text (D16). */
function CustomerTimes({ customer }: { customer: Customer }) {
  return (
    <Text size="xs" c="dimmed">
      Created <DateTime value={customer.createdAt} />. Changed{' '}
      <DateTime value={customer.updatedAt} />.
    </Text>
  );
}

/** The first tickets of a customer and the link to all tickets (D15). */
function CustomerTickets({ customerId }: { customerId: string }) {
  const tickets = useTickets({ customerId, pageSize: TICKET_PAGE_SIZE });

  let body;
  if (tickets.isPending) {
    body = <TableSkeleton label="Loading the tickets" rows={3} />;
  } else if (tickets.isError) {
    body = <LoadError problem={tickets.error} onRetry={() => void tickets.refetch()} />;
  } else if (tickets.data.items.length === 0) {
    body = (
      <EmptyState icon={<IconTicketOff size={ICON_XL} stroke={ICON_STROKE_LG} />}>
        <EmptyState.Title order={3}>No tickets</EmptyState.Title>
        <EmptyState.Description>This customer has no ticket.</EmptyState.Description>
      </EmptyState>
    );
  } else {
    body = (
      <>
        <Table.ScrollContainer minWidth={0}>
          <Table aria-label="Tickets of the customer">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Ticket</Table.Th>
                <Table.Th>Status</Table.Th>
                <Table.Th>Priority</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {tickets.data.items.map((ticket) => (
                <Table.Tr key={ticket.id}>
                  <Table.Td className={classes.subjectCell}>
                    <Anchor component={Link} to={`/tickets/${ticket.id}`}>
                      {`#${ticket.number} ${ticket.subject}`}
                    </Anchor>
                  </Table.Td>
                  <Table.Td className={classes.badgeCell}>
                    <Badge color={statusColor(ticket.status)}>{statusLabel(ticket.status)}</Badge>
                  </Table.Td>
                  <Table.Td>{priorityLabel(ticket.priority)}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {tickets.data.nextPageToken ? (
          <Text size="sm" c="dimmed" mt="xs">
            {TICKETS_LIMIT_TEXT}
          </Text>
        ) : null}
      </>
    );
  }

  return (
    <section aria-labelledby="customer-tickets">
      <Group justify="space-between" mb="sm">
        <Text fw={600} component="h2" id="customer-tickets">
          Tickets
        </Text>
        <Anchor component={Link} to={`/tickets?customerId=${customerId}`}>
          View all tickets
        </Anchor>
      </Group>
      {body}
    </section>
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
            <Skeleton h="xl" w="60%" />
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

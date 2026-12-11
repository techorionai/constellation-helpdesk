import { useEffect, useRef, useState } from 'react';
import {
  ActionIcon,
  Anchor,
  Box,
  Breadcrumbs,
  Button,
  Divider,
  Group,
  Menu,
  Paper,
  Skeleton,
  Stack,
  Text,
} from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import {
  IconChevronRight,
  IconDots,
  IconLock,
  IconMail,
  IconPencil,
  IconUserCheck,
} from '@tabler/icons-react';
import { Link, useParams } from 'react-router';
import {
  ICON_MD,
  ICON_SM,
  ICON_STROKE,
  ICON_XS,
  InlineSelect,
  PageHeader,
  PersonAvatar,
  PropertyList,
  RecordDetailLayout,
  TimerProgress,
  notifyError,
  notifySuccess,
  notifyUndo,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useCustomer } from '../api/customers';
import { isNotFound, problemNotice } from '../api/problemToForm';
import { useSlaPolicyList } from '../api/slaPolicies';
import { useTicket, useUpdateTicket, type Ticket } from '../api/tickets';
import {
  AssignToMeButton,
  useAssignToMe,
  useAssignmentItems,
} from '../components/AssignmentSection';
import { Conversation } from '../components/Conversation';
import { DescriptionField } from '../components/DescriptionField';
import { LoadError } from '../components/messages';
import { SlaPanel } from '../components/SlaPanel';
import { shortTimerState, ticketSla } from '../components/sla';
import { useNow } from '../components/useNow';
import { Bar, EmailLine } from '../components/ui';
import { SAVE_FAILED_TEXT, TextFieldEdit, problemText } from '../components/TextFieldEdit';
import { DateTime } from '../components/Time';
import {
  CLOSED_COMPOSER_TEXT,
  CLOSED_COMPOSER_VIEWER_TEXT,
  ReplyForm,
  statusChangeMessage,
} from '../forms/ReplyForm';
import { description as descriptionRule, subject as subjectRule } from '../forms/schemas';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { isUuid } from '../lib/ids';
import { usePageTitle } from '../lib/pageTitle';
import { SCOPE } from '../lib/scopes';
import { PRIORITY_OPTIONS, STATUS_OPTIONS, channelLabel, priorityLabel } from '../lib/status';
import classes from '../components/hd.module.css';
import { NotFound } from './NotFound';

export const NO_CUSTOMER_PERMISSION_TEXT = 'You do not have permission to see the customer.';
export const CUSTOMER_LOAD_FAILED_TEXT = 'The customer data did not load.';

/** The ticket page at /tickets/:ticketId. */
export function TicketPage() {
  const { ticketId } = useParams();
  if (!isUuid(ticketId)) return <NotFound />;
  return <TicketView key={ticketId} ticketId={ticketId} />;
}

/** The breadcrumb of the page: "Tickets / #N". */
function TicketBreadcrumbs({ number }: { number?: number }) {
  return (
    <Breadcrumbs
      separator={<IconChevronRight size={ICON_XS} stroke={ICON_STROKE} aria-hidden="true" />}
      separatorMargin={6}
    >
      <Anchor component={Link} to="/tickets" size="sm">
        Tickets
      </Anchor>
      {number !== undefined ? <Text size="sm" c="dimmed">{`#${number}`}</Text> : null}
    </Breadcrumbs>
  );
}

/** The width below which the layout shows the tabs and the triage card (D7). */
const BELOW_MD = '(max-width: 61.99em)';

function TicketView({ ticketId }: { ticketId: string }) {
  const ticket = useTicket(ticketId);

  // The title has the number and not the subject (D10). `NotFound` sets its own title.
  const notFound = ticket.isError && isNotFound(ticket.error);
  usePageTitle(notFound ? null : ticket.data ? `Ticket ${ticket.data.number}` : 'Ticket');

  if (ticket.isPending) return <TicketSkeleton />;
  if (ticket.isError) {
    return isNotFound(ticket.error) ? (
      <NotFound />
    ) : (
      <>
        <PageHeader title="Ticket" breadcrumbs={<TicketBreadcrumbs />} />
        <LoadError problem={ticket.error} onRetry={() => void ticket.refetch()} />
      </>
    );
  }
  return <TicketContent data={ticket.data} />;
}

function TicketContent({ data }: { data: Ticket }) {
  const { hasScope } = useAuth();
  const canWrite = hasScope(SCOPE.ticketWrite);
  const canReply = hasScope(SCOPE.ticketReply);
  // The customer data and the link to the customer page need the customer read scope (13.2).
  const canCustomers = hasScope(SCOPE.customerRead);
  const customer = useCustomer(data.customerId, { enabled: canCustomers });
  const policies = useSlaPolicyList();
  const update = useUpdateTicket();
  const belowMd = useMediaQuery(BELOW_MD, false, { getInitialValueInEffect: false });
  const assignment = useAssignmentItems(data);
  const assignToMe = useAssignToMe(data);

  // The page keeps the text of the composer, so a change to `closed` and an Undo keep it (D16).
  const [text, setText] = useState('');
  const [editingSubject, setEditingSubject] = useState(false);
  const [editingDescription, setEditingDescription] = useState(false);
  const subjectButton = useRef<HTMLButtonElement>(null);
  const restoreSubjectFocus = useRef(false);
  // One guard for the composer text and the open edit views. A router has one blocker.
  const dirty = text.trim() !== '' || editingSubject || editingDescription;
  useUnsavedChangesGuard(() => dirty);
  useEffect(() => {
    if (!editingSubject && restoreSubjectFocus.current) {
      restoreSubjectFocus.current = false;
      subjectButton.current?.focus();
    }
  });
  const closed = data.status === 'closed';
  const now = useNow();

  function saveSubject(value: string): Promise<void> {
    return update.mutateAsync({ id: data.id, body: { subject: value } }).then(
      () => void notifySuccess('Subject changed', 'The subject is changed.'),
      (problem: Problem) => Promise.reject(new Error(problemText(problem, 'subject'))),
    );
  }
  function saveDescription(value: string): Promise<void> {
    return update.mutateAsync({ id: data.id, body: { description: value } }).then(
      () => void notifySuccess('Description changed', 'The description is changed.'),
      (problem: Problem) => Promise.reject(new Error(problemText(problem, 'description'))),
    );
  }

  const header = (
    <>
      <PageHeader
        title={`#${data.number} ${data.subject}`}
        breadcrumbs={<TicketBreadcrumbs number={data.number} />}
        badges={<TicketBadges ticket={data} canWrite={canWrite} />}
        actions={
          <>
            <AssignToMeButton ticket={data} />
            {canWrite ? (
              <Menu position="bottom-end" withinPortal>
                <Menu.Target>
                  <ActionIcon
                    ref={subjectButton}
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
                    onClick={() => setEditingSubject(true)}
                  >
                    Edit subject
                  </Menu.Item>
                  {assignToMe.run ? (
                    <Menu.Item
                      hiddenFrom="sm"
                      leftSection={
                        <IconUserCheck size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                      }
                      onClick={assignToMe.run}
                    >
                      Assign to me
                    </Menu.Item>
                  ) : null}
                </Menu.Dropdown>
              </Menu>
            ) : null}
          </>
        }
      />
      {editingSubject ? (
        <TextFieldEdit
          label="Subject"
          value={data.subject}
          onSave={saveSubject}
          validate={(value) => subjectRule(value) ?? null}
          onClose={() => {
            restoreSubjectFocus.current = true;
            setEditingSubject(false);
          }}
        />
      ) : null}
    </>
  );

  const customerData = customer.data
    ? { id: customer.data.id, name: customer.data.name }
    : undefined;
  const main = (
    <Stack gap="md">
      <DescriptionField
        value={data.description ?? ''}
        canEdit={canWrite}
        editing={editingDescription}
        onEditingChange={setEditingDescription}
        onSave={saveDescription}
        validate={(value) => descriptionRule(data.description !== undefined)(value) ?? null}
      />
      <Box>
        <Conversation
          ticketId={data.id}
          customer={customerData}
          notice={
            canReply ? undefined : (
              <Group gap={6} wrap="nowrap" align="flex-start" mb="xs">
                <IconLock
                  size={ICON_SM}
                  stroke={ICON_STROKE}
                  color="var(--mantine-color-dimmed)"
                  aria-hidden="true"
                  className={classes.lockIcon}
                />
                <Text size="sm" c="dimmed">
                  {READ_ONLY_REPLY_TEXT}
                </Text>
              </Group>
            )
          }
        />
        {canReply ? (
          <div className={classes.composerDock}>
            {closed ? (
              <Paper p="sm" className={classes.composer}>
                <Text size="sm" c="dimmed">
                  {canWrite ? CLOSED_COMPOSER_TEXT : CLOSED_COMPOSER_VIEWER_TEXT}
                </Text>
              </Paper>
            ) : (
              <ReplyForm
                ticket={data}
                value={text}
                onChange={setText}
                canSetStatus={canWrite}
                customerName={customer.data?.name}
              />
            )}
          </div>
        ) : null}
      </Box>
    </Stack>
  );

  const customerValue = !canCustomers ? (
    <Text size="sm" c="dimmed">
      {NO_CUSTOMER_PERMISSION_TEXT}
    </Text>
  ) : customer.data ? (
    <Group gap={8} wrap="nowrap" align="flex-start">
      <PersonAvatar name={customer.data.name} size="sm" />
      <Box miw={0}>
        <Anchor component={Link} to={`/customers/${data.customerId}`} size="sm" underline="always">
          {customer.data.name}
        </Anchor>
        <EmailLine email={customer.data.email} />
      </Box>
    </Group>
  ) : customer.isError ? (
    <Stack gap="xs" align="flex-start">
      <Text size="sm">{CUSTOMER_LOAD_FAILED_TEXT}</Text>
      <Button size="compact-sm" variant="default" onClick={() => void customer.refetch()}>
        Try again
      </Button>
    </Stack>
  ) : (
    <Skeleton h="md" w="70%" mt={4} />
  );

  const channel = (
    <Group gap={6} wrap="nowrap">
      <IconMail
        size={ICON_SM}
        stroke={ICON_STROKE}
        color="var(--mantine-color-dimmed)"
        aria-hidden="true"
      />
      <Text size="sm">{channelLabel(data.channel)}</Text>
    </Group>
  );

  const nearest = shortTimerState(
    ticketSla(data.sla, data.priority, policies, now)?.resolution ?? null,
  );
  const summary = (
    <Paper p="md" mb="md">
      <Stack gap="md">
        <PropertyList items={assignment.items} />
        {assignment.notes}
        {nearest ? (
          <>
            <Divider color="var(--constellation-border-subtle)" />
            <TimerProgress label="Resolution" state={nearest} />
          </>
        ) : null}
      </Stack>
    </Paper>
  );

  const side = (
    <Stack gap="lg">
      <Stack gap="sm">
        <div className="constellation-overline">Properties</div>
        <PropertyList
          items={[
            { label: 'Customer', value: customerValue },
            ...(belowMd ? [] : assignment.items),
            { label: 'Channel', value: channel },
          ]}
        />
        {belowMd ? null : assignment.notes}
      </Stack>
      <Divider color="var(--constellation-border-subtle)" />
      <Stack gap="md">
        <div className="constellation-overline">SLA</div>
        <SlaPanel
          sla={data.sla}
          priority={data.priority}
          policies={policies}
          hideResolution={belowMd}
        />
      </Stack>
      <Divider color="var(--constellation-border-subtle)" />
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
    <RecordDetailLayout
      header={header}
      main={main}
      side={side}
      sideLabel="Details"
      sideBelow="tabs"
      mainLabel="Conversation"
      mobileSummary={summary}
    />
  );
}

/** The text of a user with no reply scope, below the title of the conversation (DP26). */
export const READ_ONLY_REPLY_TEXT =
  'Your role can read this ticket. To reply, ask an admin for the reply permission.';

/** The status and the priority as controls in the header (D6). */
function TicketBadges({ ticket, canWrite }: { ticket: Ticket; canWrite: boolean }) {
  const update = useUpdateTicket();
  const [pending, setPending] = useState<'status' | 'priority' | null>(null);
  const [errors, setErrors] = useState<{ status?: string; priority?: string }>({});

  /** Save one field. A success shows `notifyUndo`, and Undo sends the old value again. */
  function change(
    field: 'status' | 'priority',
    body: { status: Ticket['status'] } | { priority: Ticket['priority'] },
    undoBody: { status: Ticket['status'] } | { priority: Ticket['priority'] },
    title: string,
    message: string,
  ) {
    setErrors({});
    setPending(field);
    update
      .mutateAsync({ id: ticket.id, body })
      .then(
        () => {
          notifyUndo(title, message, () => {
            update.mutateAsync({ id: ticket.id, body: undoBody }).catch((problem: Problem) => {
              const notice = problemNotice(problem, { fields: [field] });
              notifyError(notice.title, notice.message);
            });
          });
        },
        () => setErrors({ [field]: SAVE_FAILED_TEXT }),
      )
      .finally(() => setPending(null));
  }

  return (
    <>
      <InlineSelect
        variant="badge"
        display="dot"
        label="Status"
        canEdit={canWrite}
        value={ticket.status}
        data={STATUS_OPTIONS}
        pending={pending === 'status'}
        {...(errors.status ? { error: errors.status } : {})}
        onChange={(next) => {
          if (next === null) return;
          const value = next as Ticket['status'];
          change(
            'status',
            { status: value },
            { status: ticket.status },
            'Status changed',
            statusChangeMessage(value, ticket.status, ticket.sla !== undefined),
          );
        }}
      />
      <InlineSelect
        variant="badge"
        display="priority"
        label="Priority"
        canEdit={canWrite}
        value={ticket.priority}
        data={PRIORITY_OPTIONS}
        pending={pending === 'priority'}
        {...(errors.priority ? { error: errors.priority } : {})}
        onChange={(next) => {
          if (next === null) return;
          const value = next as Ticket['priority'];
          change(
            'priority',
            { priority: value },
            { priority: ticket.priority },
            'Priority changed',
            `The priority is ${priorityLabel(value)}.`,
          );
        }}
      />
    </>
  );
}

/** The skeleton of a panel with a title and some text lines (UD21). */
function PanelSkeleton({ lines, messages = 0 }: { lines: number; messages?: number }) {
  return (
    <Paper p={{ base: 'md', sm: 'lg' }}>
      <Group justify="space-between" mb="sm">
        <Bar w={140} h={16} lh={28} />
        {messages ? <Bar w={84} /> : null}
      </Group>
      <Stack gap={4}>
        {Array.from({ length: lines }, (_, i) => (
          <Bar key={i} w={i === lines - 1 ? '60%' : '100%'} />
        ))}
      </Stack>
      {Array.from({ length: messages }, (_, i) => (
        <Group key={i} gap="sm" align="flex-start" wrap="nowrap" mt="lg">
          <Skeleton h={38} w={38} circle />
          <Stack gap={6} className={classes.grow}>
            <Bar w="35%" h={12} />
            <Bar w="100%" />
            <Bar w="80%" />
          </Stack>
        </Group>
      ))}
    </Paper>
  );
}

/**
 * The first load of the page: skeletons in the shape of the page (UD21). From `md`: the header,
 * the "Description" and "Conversation" panels, and the side panel. Below `md` (D7): the header,
 * the triage card, the tab row, and the panels.
 */
function TicketSkeleton() {
  const belowMd = useMediaQuery(BELOW_MD, false, { getInitialValueInEffect: false });
  const tags = (
    <Group gap="sm" wrap="nowrap">
      <Skeleton h={28} w={80} />
      <Skeleton h={28} w={80} />
    </Group>
  );
  const main = (
    <Stack gap="md">
      <PanelSkeleton lines={3} />
      <PanelSkeleton lines={0} messages={belowMd ? 2 : 3} />
    </Stack>
  );
  return (
    <div role="status" aria-label="Loading the ticket">
      {belowMd ? (
        <Stack gap={0}>
          <Bar w={96} h={10} lh={21} />
          <Group gap="md" mt={4} wrap="nowrap" align="flex-start">
            <Stack gap={8} className={classes.grow}>
              <Bar w="90%" h={22} lh={32} />
              <Bar w="55%" h={22} lh={32} />
            </Stack>
            <Skeleton h={36} w={36} />
          </Group>
          <Box mt={8}>{tags}</Box>
          <Paper p="md" mt="lg" mb="md">
            <Stack gap="md">
              <Group gap="md" wrap="nowrap">
                <Bar w={70} />
                <Skeleton h={26} w={26} circle />
                <Bar w={96} />
              </Group>
              <Group gap="md" wrap="nowrap">
                <Bar w={70} />
                <Bar w={64} />
              </Group>
              <Skeleton h={1} />
              <Stack gap={8}>
                <Group justify="space-between">
                  <Bar w={80} />
                  <Bar w={120} />
                </Group>
                <Skeleton h={6} />
              </Stack>
            </Stack>
          </Paper>
          <Group gap="lg" mb="md" pb={10} className={classes.tabsLine}>
            <Bar w={96} h={12} />
            <Bar w={56} h={12} />
          </Group>
          {main}
        </Stack>
      ) : (
        <RecordDetailLayout
          header={
            <Stack gap={4} mb="lg">
              <Bar w={96} h={10} lh={21} />
              <Group justify="space-between" wrap="nowrap">
                <Bar w="50%" h={22} lh={36} />
                <Group gap="sm" wrap="nowrap">
                  <Skeleton h={36} w={130} />
                  <Skeleton h={36} w={36} />
                </Group>
              </Group>
              <Box mt={4}>{tags}</Box>
            </Stack>
          }
          main={main}
          side={
            <Stack gap="md">
              <Bar w={80} h={8} />
              {[0, 1, 2, 3].map((i) => (
                <Group key={i} gap="md" wrap="nowrap">
                  <Bar w={70} />
                  <Bar w={i === 0 ? 120 : 96} />
                </Group>
              ))}
              <Bar w={40} h={8} lh={28} />
              {[0, 1].map((i) => (
                <Stack key={i} gap={8}>
                  <Group justify="space-between">
                    <Bar w={96} />
                    <Bar w={i ? 120 : 40} />
                  </Group>
                  <Skeleton h={6} />
                </Stack>
              ))}
            </Stack>
          }
          sideLabel="Details"
        />
      )}
    </div>
  );
}

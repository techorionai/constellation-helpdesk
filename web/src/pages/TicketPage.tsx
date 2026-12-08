import { useEffect, useRef, useState } from 'react';
import { ActionIcon, Anchor, Breadcrumbs, Button, Skeleton, Stack, Text } from '@mantine/core';
import { IconPencil } from '@tabler/icons-react';
import { Link, useParams } from 'react-router';
import {
  ICON_SM,
  ICON_STROKE_SM,
  InlineSelect,
  PageHeader,
  RecordDetailLayout,
  notifyError,
  notifySuccess,
  notifyUndo,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useCustomer } from '../api/customers';
import { isNotFound, problemNotice, problemToForm } from '../api/problemToForm';
import { useSlaPolicyList } from '../api/slaPolicies';
import { useTicket, useUpdateTicket, type Ticket } from '../api/tickets';
import { AssignmentFields, AssignToMeButton } from '../components/AssignmentSection';
import { Conversation } from '../components/Conversation';
import { DescriptionField } from '../components/DescriptionField';
import { LoadError } from '../components/messages';
import { SlaPanel } from '../components/SlaPanel';
import { SAVE_FAILED_TEXT, TextFieldEdit } from '../components/TextFieldEdit';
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
import {
  PRIORITY_VALUES,
  STATUS_VALUES,
  priorityBadgeLabel,
  priorityColor,
  priorityLabel,
  statusColor,
  statusLabel,
} from '../lib/status';
import sideClasses from '../components/SidePanel.module.css';
import { NotFound } from './NotFound';
import classes from './TicketPage.module.css';

const STATUS_OPTIONS = STATUS_VALUES.map((value) => ({
  value,
  label: statusLabel(value),
  color: statusColor(value),
}));
const PRIORITY_OPTIONS = PRIORITY_VALUES.map((value) => ({
  value,
  label: priorityBadgeLabel(value),
  color: priorityColor(value),
}));

export const NO_CUSTOMER_PERMISSION_TEXT = 'You do not have permission to see the customer.';
export const CUSTOMER_LOAD_FAILED_TEXT = 'The customer data did not load.';

/** The words for the channel in the details text (D20). */
const CHANNEL_WORDS: Record<string, string> = {
  email: 'by email',
  web: 'from the web form',
  api: 'with the API',
};

/** The ticket page at /tickets/:ticketId. */
export function TicketPage() {
  const { ticketId } = useParams();
  if (!isUuid(ticketId)) return <NotFound />;
  return <TicketView key={ticketId} ticketId={ticketId} />;
}

/** The breadcrumb of the page: "Tickets / #N". */
function TicketBreadcrumbs({ number }: { number?: number }) {
  return (
    <Breadcrumbs>
      <Anchor component={Link} to="/tickets">
        Tickets
      </Anchor>
      {number !== undefined ? <Text span>{`#${number}`}</Text> : null}
    </Breadcrumbs>
  );
}

/** The text of a Problem for the error of a field. */
function problemText(problem: Problem, field: string): string {
  const errors = problemToForm(problem, { fields: [field] });
  return errors.fields[field] ?? errors.text ?? errors.problem?.title ?? SAVE_FAILED_TEXT;
}

function TicketView({ ticketId }: { ticketId: string }) {
  const ticket = useTicket(ticketId);
  const { hasScope } = useAuth();
  const canWrite = hasScope(SCOPE.ticketWrite);
  const canReply = hasScope(SCOPE.ticketReply);
  // The customer data and the link to the customer page need the customer read scope (13.2).
  const canCustomers = hasScope(SCOPE.customerRead);
  const customerId = ticket.data?.customerId ?? '';
  const customer = useCustomer(customerId, { enabled: customerId !== '' && canCustomers });
  const policies = useSlaPolicyList();
  const update = useUpdateTicket();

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
  const data = ticket.data;
  const closed = data.status === 'closed';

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
        badges={
          <>
            {canWrite ? (
              <ActionIcon
                ref={subjectButton}
                variant="subtle"
                color="gray"
                aria-label="Edit subject"
                onClick={() => setEditingSubject(true)}
              >
                <IconPencil size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
              </ActionIcon>
            ) : null}
            <TicketBadges ticket={data} canWrite={canWrite} />
          </>
        }
        actions={<AssignToMeButton ticket={data} />}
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
    <Stack gap="lg">
      <DescriptionField
        value={data.description ?? ''}
        canEdit={canWrite}
        editing={editingDescription}
        onEditingChange={setEditingDescription}
        onSave={saveDescription}
        validate={(value) => descriptionRule(data.description !== undefined)(value) ?? null}
      />
      <Conversation ticketId={data.id} customer={customerData} />
      {canReply ? (
        <div className={classes.composer}>
          {closed ? (
            <Text c="dimmed">{canWrite ? CLOSED_COMPOSER_TEXT : CLOSED_COMPOSER_VIEWER_TEXT}</Text>
          ) : (
            <ReplyForm ticket={data} value={text} onChange={setText} canSetStatus={canWrite} />
          )}
        </div>
      ) : null}
    </Stack>
  );

  const side = (
    <Stack gap="lg">
      <div>
        <Text size="sm" c="dimmed">
          Customer
        </Text>
        {!canCustomers ? (
          <Text size="sm" c="dimmed">
            {NO_CUSTOMER_PERMISSION_TEXT}
          </Text>
        ) : customer.data ? (
          <>
            <Anchor
              component={Link}
              to={`/customers/${data.customerId}`}
              underline="always"
              className={sideClasses.link}
            >
              {customer.data.name}
            </Anchor>
            <Text size="sm" c="dimmed">
              {customer.data.email}
            </Text>
          </>
        ) : customer.isError ? (
          <Stack gap="xs" align="flex-start">
            <Text size="sm">{CUSTOMER_LOAD_FAILED_TEXT}</Text>
            <Button size="compact-sm" variant="default" onClick={() => void customer.refetch()}>
              Try again
            </Button>
          </Stack>
        ) : (
          <Skeleton h="md" w="70%" mt={4} />
        )}
      </div>
      <AssignmentFields ticket={data} />
      <SlaPanel sla={data.sla} priority={data.priority} policies={policies} />
      <Text size="xs" c="dimmed">
        Created <DateTime value={data.createdAt} />
        {CHANNEL_WORDS[data.channel] ? ` ${CHANNEL_WORDS[data.channel]}` : ''}. Changed{' '}
        <DateTime value={data.updatedAt} />.
      </Text>
    </Stack>
  );

  return <RecordDetailLayout header={header} main={main} side={side} sideLabel="Ticket details" />;
}

/** The status and the priority as badges in the header (D6, D17, D18, D31). */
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

/** The first load of the page: skeletons in the shape of the page (D30). */
function TicketSkeleton() {
  return (
    <div role="status" aria-label="Loading the ticket">
      <RecordDetailLayout
        header={
          <Stack gap="xs" mb="lg">
            <Skeleton h="sm" w="20%" />
            <Skeleton h="xl" w="60%" />
          </Stack>
        }
        main={
          <Stack gap="md">
            <Skeleton h="4rem" />
            <Skeleton h="6rem" />
            <Skeleton h="6rem" />
          </Stack>
        }
        side={
          <Stack gap="md">
            <Skeleton h="3rem" />
            <Skeleton h="3rem" />
            <Skeleton h="3rem" />
            <Skeleton h="4rem" />
          </Stack>
        }
        sideLabel="Ticket details"
      />
    </div>
  );
}

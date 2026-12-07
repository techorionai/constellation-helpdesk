import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Anchor,
  Badge,
  Button,
  DataList,
  Group,
  Select,
  Stack,
  Text,
  TextInput,
  Textarea,
} from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { Link, useParams } from 'react-router';
import {
  ConfirmAction,
  LoadingState,
  PageHeader,
  ScopeGate,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useCustomer } from '../api/customers';
import { applyProblem, isNotFound, type FormErrors } from '../api/problemToForm';
import { useTicket, useUpdateTicket, type Ticket, type TicketUpdate } from '../api/tickets';
import { AssignmentSection, type RegisterGuard } from '../components/AssignmentSection';
import { ChannelBadge } from '../components/ChannelBadge';
import { Conversation } from '../components/Conversation';
import { FormMessage, LoadError } from '../components/messages';
import { SlaPanel } from '../components/SlaPanel';
import { DateTime } from '../components/Time';
import { ReplyForm } from '../forms/ReplyForm';
import { ticketUpdateSchema, type TicketUpdateValues } from '../forms/schemas';
import { useRecordValues } from '../forms/useRecordValues';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { isUuid } from '../lib/ids';
import { usePageTitle } from '../lib/pageTitle';
import { notifySuccess } from '../lib/notify';
import { SCOPE } from '../lib/scopes';
import { statusColor } from '../lib/status';
import { NotFound } from './NotFound';
import { PRIORITIES, STATUSES } from './TicketListPage';

const FIELDS = ['subject', 'description', 'status', 'priority'];

/** The ticket page at /tickets/:ticketId. */
export function TicketPage() {
  const { ticketId } = useParams();
  if (!isUuid(ticketId)) return <NotFound />;
  return <TicketView key={ticketId} ticketId={ticketId} />;
}

function TicketView({ ticketId }: { ticketId: string }) {
  const ticket = useTicket(ticketId);
  // A router has one blocker, so the page has one guard for the ticket form and the assignment form.
  const guards = useRef(new Map<string, () => boolean>());
  const register = useCallback<RegisterGuard>((name, isDirty) => {
    guards.current.set(name, isDirty);
    return () => guards.current.delete(name);
  }, []);
  useUnsavedChangesGuard(() => [...guards.current.values()].some((isDirty) => isDirty()));
  const customerId = ticket.data?.customerId ?? '';
  // The customer data and the link to the customer page need the customer read scope (13.2).
  const canCustomers = useAuth().hasScope(SCOPE.customerRead);
  const customer = useCustomer(customerId, { enabled: customerId !== '' && canCustomers });
  // The title has the number and not the subject (D3). `NotFound` sets its own title (D15).
  const notFound = ticket.isError && isNotFound(ticket.error);
  usePageTitle(notFound ? null : ticket.data ? `Ticket ${ticket.data.number}` : 'Ticket');

  if (ticket.isPending) return <LoadingState text="Loading the ticket" />;
  if (ticket.isError) {
    return isNotFound(ticket.error) ? (
      <NotFound />
    ) : (
      <LoadError problem={ticket.error} onRetry={() => void ticket.refetch()} />
    );
  }
  const data = ticket.data;
  const customerLabel = customer.data
    ? `${customer.data.name} (${customer.data.email})`
    : customer.isError
      ? 'Customer (the customer data did not load)'
      : 'Customer';
  return (
    <>
      <PageHeader title={`Ticket ${data.number}`} description={data.subject} />
      <Stack gap="xs" mb="lg">
        <Text>
          Status: <Badge color={statusColor(data.status)}>{data.status}</Badge>
        </Text>
        <Text>Priority: {data.priority}</Text>
        <Text>
          Channel: <ChannelBadge channel={data.channel} />
        </Text>
        <Text>
          Customer:{' '}
          {canCustomers ? (
            <Anchor component={Link} to={`/customers/${data.customerId}`}>
              {customerLabel}
            </Anchor>
          ) : (
            customerLabel
          )}
        </Text>
        <Text>Description: {data.description ?? 'No description.'}</Text>
        <Text>
          Created: <DateTime value={data.createdAt} />
        </Text>
        <Text>
          Changed: <DateTime value={data.updatedAt} />
        </Text>
      </Stack>
      <SlaPanel sla={data.sla} />
      {/* The form stays for one ticket. New data of the ticket does not remove a change. */}
      <ScopeGate scope={SCOPE.ticketWrite} fallback={<TicketValues ticket={data} />}>
        <TicketForm key={data.id} ticket={data} register={register} />
      </ScopeGate>
      <AssignmentSection key={`assignment-${data.id}`} ticket={data} register={register} />
      <Stack mt="xl" gap="lg">
        <Conversation ticketId={data.id} />
        {/* A closed ticket keeps the form, with "Send reply" disabled and the reason (D8). */}
        <ScopeGate scope={SCOPE.ticketReply}>
          <ReplyForm ticketId={data.id} closed={data.status === 'closed'} />
        </ScopeGate>
      </Stack>
    </>
  );
}

/** The values of a ticket for a user without the write scope (D7). */
function TicketValues({ ticket }: { ticket: Ticket }) {
  return (
    <DataList aria-label="Ticket values">
      <DataList.Item>
        <DataList.ItemLabel>Subject</DataList.ItemLabel>
        <DataList.ItemValue>{ticket.subject}</DataList.ItemValue>
      </DataList.Item>
      <DataList.Item>
        <DataList.ItemLabel>Description</DataList.ItemLabel>
        <DataList.ItemValue>{ticket.description ?? 'No description.'}</DataList.ItemValue>
      </DataList.Item>
      <DataList.Item>
        <DataList.ItemLabel>Status</DataList.ItemLabel>
        <DataList.ItemValue>
          <Badge color={statusColor(ticket.status)}>{ticket.status}</Badge>
        </DataList.ItemValue>
      </DataList.Item>
      <DataList.Item>
        <DataList.ItemLabel>Priority</DataList.ItemLabel>
        <DataList.ItemValue>{ticket.priority}</DataList.ItemValue>
      </DataList.Item>
    </DataList>
  );
}

/** The form values of a ticket. A ticket with no description has an empty text. */
function valuesOf(ticket: Ticket): TicketUpdateValues {
  return {
    subject: ticket.subject,
    description: ticket.description ?? '',
    status: ticket.status,
    priority: ticket.priority,
  };
}

/**
 * The request body has only the fields that are not equal to the initial values. The initial
 * values are the values of the ticket. An empty description is never sent.
 */
function changes(values: TicketUpdateValues, initial: TicketUpdateValues): TicketUpdate {
  const body: TicketUpdate = {};
  if (values.subject !== initial.subject) body.subject = values.subject;
  if (values.description !== initial.description && values.description !== '') {
    body.description = values.description;
  }
  if (values.status !== initial.status) body.status = values.status;
  if (values.priority !== initial.priority) body.priority = values.priority;
  return body;
}

interface Derived {
  /** A field has a value that is not the value of the ticket. */
  changed: boolean;
  /** The status changes to closed. */
  closing: boolean;
  valid: boolean;
}

function TicketForm({ ticket, register }: { ticket: Ticket; register: RegisterGuard }) {
  const update = useUpdateTicket();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const [derived, setDerived] = useState<Derived>({ changed: false, closing: false, valid: true });
  const schema = ticketUpdateSchema(ticket.description !== undefined);
  const record = useMemo(() => valuesOf(ticket), [ticket]);
  // The derived state compares the values with the initial values of the form. They are the values
  // of the ticket, also after new data of the ticket comes (`useRecordValues`).
  const derive = (values: TicketUpdateValues): Derived => {
    const initial = form.getInitialValues();
    return {
      changed:
        Object.keys(changes(values, initial)).length > 0 ||
        values.description !== initial.description,
      closing: values.status === 'closed' && initial.status !== 'closed',
      valid: schema.safeParse(values).success,
    };
  };
  const form = useForm<TicketUpdateValues>({
    mode: 'uncontrolled',
    initialValues: record,
    validate: schemaResolver(schema, { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values) => setDerived(derive(values)),
  });
  useRecordValues(form, record, () => setDerived(derive(form.getValues())));
  const isDirty = form.isDirty;
  useEffect(() => register('ticket', isDirty), [register, isDirty]);

  function save(): Promise<void> {
    setGeneral(null);
    const body = changes(form.getValues(), form.getInitialValues());
    return update.mutateAsync({ id: ticket.id, body }).then(
      () => {
        // The values are saved. The new data of the ticket becomes the initial values.
        form.resetDirty();
        notifySuccess('Ticket saved', 'The ticket is saved.');
      },
      (problem: Problem) => setGeneral(applyProblem(form, problem, { fields: FIELDS })),
    );
  }

  function submit() {
    if (!derived.changed) return;
    void save();
  }

  return (
    <form onSubmit={form.onSubmit(submit)} noValidate aria-label="Change the ticket">
      <Stack>
        <TextInput label="Subject" key={form.key('subject')} {...form.getInputProps('subject')} />
        <Textarea
          label="Description"
          rows={4}
          key={form.key('description')}
          {...form.getInputProps('description')}
        />
        <Group align="flex-start">
          <Select
            label="Status"
            data={STATUSES}
            allowDeselect={false}
            key={form.key('status')}
            {...form.getInputProps('status')}
          />
          <Select
            label="Priority"
            data={PRIORITIES}
            allowDeselect={false}
            key={form.key('priority')}
            {...form.getInputProps('priority')}
          />
        </Group>
        <FormMessage errors={general} />
        <Group>
          {derived.closing && derived.changed && derived.valid ? (
            <ConfirmAction
              label="Save"
              title="Close the ticket"
              message="The status of the ticket changes to closed. Do you want to continue?"
              confirmLabel="Close the ticket"
              onConfirm={save}
            />
          ) : (
            <Button
              type="submit"
              disabled={!derived.changed || update.isPending}
              loading={update.isPending}
            >
              Save
            </Button>
          )}
        </Group>
      </Stack>
    </form>
  );
}

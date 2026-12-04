import { useState } from 'react';
import {
  Anchor,
  Badge,
  Button,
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
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useCustomer } from '../api/customers';
import {
  TICKET_CLOSED_TEXT,
  applyProblem,
  isNotFound,
  type FormErrors,
} from '../api/problemToForm';
import { useTicket, useUpdateTicket, type Ticket, type TicketUpdate } from '../api/tickets';
import { ChannelBadge } from '../components/ChannelBadge';
import { Conversation } from '../components/Conversation';
import { FormMessage, LoadError } from '../components/messages';
import { SlaPanel } from '../components/SlaPanel';
import { DateTime } from '../components/Time';
import { ReplyForm } from '../forms/ReplyForm';
import { ticketUpdateSchema, type TicketUpdateValues } from '../forms/schemas';
import { isUuid } from '../lib/ids';
import { notifySuccess } from '../lib/notify';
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
  const customerId = ticket.data?.customerId ?? '';
  const customer = useCustomer(customerId, { enabled: customerId !== '' });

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
          Status: <Badge variant="light">{data.status}</Badge>
        </Text>
        <Text>Priority: {data.priority}</Text>
        <Text>
          Channel: <ChannelBadge channel={data.channel} />
        </Text>
        <Text>
          Customer:{' '}
          <Anchor component={Link} to={`/customers/${data.customerId}`}>
            {customerLabel}
          </Anchor>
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
      {/* A new `updatedAt` makes a new form with the new values. The dirty state starts again. */}
      <TicketForm key={data.updatedAt} ticket={data} />
      <Stack mt="xl" gap="lg">
        <Conversation ticketId={data.id} />
        {data.status === 'closed' ? (
          <Text>{TICKET_CLOSED_TEXT}</Text>
        ) : (
          <ReplyForm ticketId={data.id} />
        )}
      </Stack>
    </>
  );
}

/** The request body has only the changed fields. An empty description is never sent. */
function changes(values: TicketUpdateValues, ticket: Ticket): TicketUpdate {
  const body: TicketUpdate = {};
  if (values.subject !== ticket.subject) body.subject = values.subject;
  if (values.description !== (ticket.description ?? '') && values.description !== '') {
    body.description = values.description;
  }
  if (values.status !== ticket.status) body.status = values.status;
  if (values.priority !== ticket.priority) body.priority = values.priority;
  return body;
}

interface Derived {
  /** A field has a value that is not the value of the ticket. */
  changed: boolean;
  /** The status changes to closed. */
  closing: boolean;
  valid: boolean;
}

function TicketForm({ ticket }: { ticket: Ticket }) {
  const update = useUpdateTicket();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const [derived, setDerived] = useState<Derived>({ changed: false, closing: false, valid: true });
  const schema = ticketUpdateSchema(ticket.description !== undefined);
  const form = useForm<TicketUpdateValues>({
    mode: 'uncontrolled',
    initialValues: {
      subject: ticket.subject,
      description: ticket.description ?? '',
      status: ticket.status,
      priority: ticket.priority,
    },
    validate: schemaResolver(schema, { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values) =>
      setDerived({
        changed:
          Object.keys(changes(values, ticket)).length > 0 ||
          values.description !== (ticket.description ?? ''),
        closing: values.status === 'closed' && ticket.status !== 'closed',
        valid: schema.safeParse(values).success,
      }),
  });

  function save(): Promise<void> {
    setGeneral(null);
    const body = changes(form.getValues(), ticket);
    // A success changes `updatedAt`, so a new form replaces this one. `mutateAsync` still resolves
    // after the unmount. The callbacks of `mutate` do not run after it.
    return update.mutateAsync({ id: ticket.id, body }).then(
      () => notifySuccess('Ticket saved', 'The ticket is saved.'),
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

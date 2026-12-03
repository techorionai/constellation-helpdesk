import { useState, type FormEvent } from 'react';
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
import { Link, useParams } from 'react-router';
import { ConfirmAction, LoadingState, PageHeader } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import {
  TICKET_CLOSED_TEXT,
  isNotFound,
  problemToForm,
  type FormErrors,
} from '../api/problemToForm';
import { useApi } from '../api/useApi';
import type { components } from '../api/schema';
import { ChannelBadge } from '../components/ChannelBadge';
import { Conversation } from '../components/Conversation';
import { FormMessage, LoadError, formatTime } from '../components/messages';
import { SlaPanel } from '../components/SlaPanel';
import { ReplyForm } from '../forms/ReplyForm';
import { checkDescription, checkSubject, compact, isUuid } from '../forms/validate';
import { NotFound } from './NotFound';
import { PRIORITIES, STATUSES } from './TicketListPage';

type Ticket = components['schemas']['Ticket'];
type TicketUpdate = components['schemas']['TicketUpdate'];

const FIELDS = ['subject', 'description', 'status', 'priority'];

/** The ticket page at /tickets/:ticketId. */
export function TicketPage({ api }: { api: Api }) {
  const { ticketId } = useParams();
  if (!isUuid(ticketId)) return <NotFound />;
  return <TicketView key={ticketId} api={api} ticketId={ticketId} />;
}

function TicketView({ api, ticketId }: { api: Api; ticketId: string }) {
  const [version, setVersion] = useState(0);
  const ticket = useApi(`ticket:${ticketId}`, (signal) =>
    settle(api.GET('/v1/tickets/{ticketId}', { params: { path: { ticketId } }, signal })),
  );
  const customerId = ticket.state.kind === 'ready' ? ticket.state.data.customerId : null;
  const customer = useApi(customerId === null ? null : `customer:${customerId}`, (signal) =>
    settle(
      api.GET('/v1/customers/{customerId}', {
        params: { path: { customerId: customerId ?? '' } },
        signal,
      }),
    ),
  );

  if (ticket.state.kind === 'loading' || ticket.state.kind === 'idle') {
    return <LoadingState text="Loading the ticket" />;
  }
  if (ticket.state.kind === 'error') {
    return isNotFound(ticket.state.problem) ? (
      <NotFound />
    ) : (
      <LoadError problem={ticket.state.problem} />
    );
  }
  const data = ticket.state.data;
  const customerLabel =
    customer.state.kind === 'ready'
      ? `${customer.state.data.name} (${customer.state.data.email})`
      : customer.state.kind === 'error'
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
        <Text>Created: {formatTime(data.createdAt)}</Text>
        <Text>Changed: {formatTime(data.updatedAt)}</Text>
      </Stack>
      <SlaPanel sla={data.sla} />
      <TicketForm key={data.updatedAt} api={api} ticket={data} onSaved={ticket.setData} />
      <Stack mt="xl" gap="lg">
        <Conversation api={api} ticketId={data.id} version={version} />
        {data.status === 'closed' ? (
          <Text>{TICKET_CLOSED_TEXT}</Text>
        ) : (
          <ReplyForm api={api} ticketId={data.id} onSent={() => setVersion((n) => n + 1)} />
        )}
      </Stack>
    </>
  );
}

function TicketForm({
  api,
  ticket,
  onSaved,
}: {
  api: Api;
  ticket: Ticket;
  onSaved: (ticket: Ticket) => void;
}) {
  const [subject, setSubject] = useState(ticket.subject);
  const [description, setDescription] = useState(ticket.description ?? '');
  const [status, setStatus] = useState<string>(ticket.status);
  const [priority, setPriority] = useState<string>(ticket.priority);
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [saving, setSaving] = useState(false);

  const body: TicketUpdate = {};
  if (subject !== ticket.subject) body.subject = subject;
  if (description !== (ticket.description ?? '') && description !== '') {
    body.description = description;
  }
  if (status !== ticket.status) body.status = status as Ticket['status'];
  if (priority !== ticket.priority) body.priority = priority as Ticket['priority'];

  const clientErrors = compact({
    subject: checkSubject(subject),
    description: checkDescription(description, ticket.description !== undefined),
  });
  const changed = Object.keys(body).length > 0 || description !== (ticket.description ?? '');
  const valid = Object.keys(clientErrors).length === 0;

  async function save() {
    setSaving(true);
    setErrors(null);
    const result = await settle(
      api.PATCH('/v1/tickets/{ticketId}', {
        params: { path: { ticketId: ticket.id } },
        body,
      }),
    );
    setSaving(false);
    if (result.ok) onSaved(result.data);
    else setErrors(problemToForm(result.problem, { fields: FIELDS }));
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (!changed || !valid) return;
    void save();
  }

  const fieldError = (name: string) =>
    (shown ? clientErrors[name] : undefined) ?? errors?.fields[name];
  const closing = status === 'closed' && ticket.status !== 'closed';

  return (
    <form onSubmit={submit} noValidate aria-label="Change the ticket">
      <Stack>
        <TextInput
          label="Subject"
          value={subject}
          onChange={(e) => setSubject(e.currentTarget.value)}
          error={fieldError('subject')}
        />
        <Textarea
          label="Description"
          value={description}
          onChange={(e) => setDescription(e.currentTarget.value)}
          error={fieldError('description')}
          rows={4}
        />
        <Group align="flex-start">
          <Select
            label="Status"
            data={STATUSES}
            value={status}
            onChange={(value) => value && setStatus(value)}
            allowDeselect={false}
            error={errors?.fields['status']}
          />
          <Select
            label="Priority"
            data={PRIORITIES}
            value={priority}
            onChange={(value) => value && setPriority(value)}
            allowDeselect={false}
            error={errors?.fields['priority']}
          />
        </Group>
        <FormMessage errors={errors} />
        <Group>
          {closing && changed && valid ? (
            <ConfirmAction
              label="Save"
              title="Close the ticket"
              message="The status of the ticket changes to closed. Do you want to continue?"
              confirmLabel="Close the ticket"
              onConfirm={save}
            />
          ) : (
            <Button type="submit" disabled={!changed || saving} loading={saving}>
              Save
            </Button>
          )}
        </Group>
      </Stack>
    </form>
  );
}

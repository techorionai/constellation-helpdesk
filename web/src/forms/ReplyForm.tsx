import { useRef, useState } from 'react';
import { ActionIcon, Button, Group, Menu, Paper, Stack, Text, Textarea } from '@mantine/core';
import { IconChevronDown, IconSend } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE,
  notifyError,
  notifySuccess,
  notifyUndo,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { useReply } from '../api/messages';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import { useUpdateTicket, type Ticket } from '../api/tickets';
import { FormMessage } from '../components/messages';
import { statusLabel, STATUS_VALUES } from '../lib/status';
import { replySchema } from './schemas';
import classes from '../components/hd.module.css';

type Status = Ticket['status'];

/** The text of a closed ticket for a user who can change the status (D16). */
export const CLOSED_COMPOSER_TEXT = 'This ticket is closed. Change the status to reply.';
/** The text of a closed ticket for a user who cannot change the status (D16). */
export const CLOSED_COMPOSER_VIEWER_TEXT = 'This ticket is closed.';

const FIELDS = ['text'];

/** The message of the Undo notification of a status change. D31 gives the SLA sentence. */
export function statusChangeMessage(next: Status, previous: Status, hasSla: boolean): string {
  const text = `The status is ${statusLabel(next)}.`;
  const stops =
    hasSla &&
    (previous === 'open' || previous === 'pending') &&
    (next === 'resolved' || next === 'closed');
  return stops ? `${text} Undo changes only the status. The SLA timers stay stopped.` : text;
}

/**
 * The reply form of a ticket (D9, D15, D26, D33). The page owns the text, so a change to
 * `closed` and an Undo do not lose it (D16). A random `Idempotency-Key` goes with each send of a
 * text. The form keeps the key until a 202 or a change of the text, so a retry never sends a
 * second email. After `idempotency_key_reused` the next send gets a new key.
 *
 * "Send and set status" sends the reply first, then the status. If the reply fails, no status
 * change is sent. If the status change fails, the reply stays sent and an error says so.
 */
export function ReplyForm({
  ticket,
  value,
  onChange,
  canSetStatus,
  customerName,
}: {
  ticket: Ticket;
  value: string;
  onChange: (value: string) => void;
  /** The user has the write scope, so the user can set the status with the reply (D15). */
  canSetStatus: boolean;
  /** The name of the customer, for the placeholder. */
  customerName?: string | undefined;
}) {
  const reply = useReply(ticket.id);
  const update = useUpdateTicket();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const [pending, setPending] = useState(false);
  const key = useRef<string | null>(null);
  const busy = useRef(false);

  async function send(after?: Status) {
    // A second select during the request sends nothing (D33).
    if (busy.current) return;
    const parsed = replySchema.safeParse({ text: value });
    if (!parsed.success) {
      setGeneral({ fields: { text: parsed.error.issues[0]?.message ?? 'Enter a reply.' } });
      return;
    }
    busy.current = true;
    setPending(true);
    setGeneral(null);
    key.current ??= crypto.randomUUID();
    try {
      await reply.mutateAsync({ text: value, key: key.current });
    } catch (caught) {
      const problem = caught as Problem;
      if (problem.code === 'idempotency_key_reused') key.current = null;
      setGeneral(problemToForm(problem, { fields: FIELDS }));
      busy.current = false;
      setPending(false);
      return;
    }
    key.current = null;
    onChange('');
    if (after === undefined) {
      notifySuccess('Reply sent', 'The email to the customer is in the send queue.');
    } else {
      const previous = ticket.status;
      try {
        await update.mutateAsync({ id: ticket.id, body: { status: after } });
        notifyUndo(
          'Reply sent and status changed',
          statusChangeMessage(after, previous, ticket.sla !== undefined),
          () => {
            update
              .mutateAsync({ id: ticket.id, body: { status: previous } })
              .catch(() =>
                notifyError('Status not changed', 'The change was not saved. Try again.'),
              );
          },
        );
      } catch {
        notifyError('Status not changed', 'The reply is sent. The status did not change.');
      }
    }
    busy.current = false;
    setPending(false);
  }

  const textError = general?.fields['text'];
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void send();
      }}
      noValidate
      aria-label="Reply to the customer"
    >
      <Paper p="sm" className={classes.composer}>
        <Textarea
          variant="unstyled"
          aria-label="Reply"
          placeholder={customerName ? `Write a reply to ${customerName}` : 'Write a reply'}
          rows={3}
          px={4}
          readOnly={pending}
          value={value}
          error={textError}
          onChange={(event) => {
            key.current = null;
            setGeneral(null);
            onChange(event.currentTarget.value);
          }}
        />
        <Stack gap="xs">
          <FormMessage errors={general} />
        </Stack>
        <Group justify="space-between" gap="xs" mt={4} wrap="nowrap">
          <Text size="xs" c="dimmed" truncate visibleFrom="sm" px={4}>
            The reply goes to the customer by email.
          </Text>
          <Group gap={0} wrap="nowrap" ml="auto">
            <Button
              type="submit"
              loading={pending}
              leftSection={<IconSend size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
              {...(canSetStatus ? { className: classes.splitLeft } : {})}
            >
              Send
            </Button>
            {canSetStatus ? (
              <Menu position="top-end" withinPortal>
                <Menu.Target>
                  <ActionIcon
                    variant="filled"
                    size={36}
                    aria-label="Send and set status"
                    className={classes.splitRight}
                  >
                    <IconChevronDown size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  {STATUS_VALUES.filter((status) => status !== ticket.status).map((status) => (
                    <Menu.Item key={status} onClick={() => void send(status)}>
                      {`Send and set ${statusLabel(status)}`}
                    </Menu.Item>
                  ))}
                </Menu.Dropdown>
              </Menu>
            ) : null}
          </Group>
        </Group>
      </Paper>
    </form>
  );
}

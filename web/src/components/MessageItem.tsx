import { useState } from 'react';
import { Badge, Button, Group, Paper, Stack, Text } from '@mantine/core';
import { IconAlertTriangle } from '@tabler/icons-react';
import {
  ActorBadge,
  ICON_SM,
  ICON_STROKE_SM,
  PersonLabel,
  useAuth,
  type Actor,
  type AuthUser,
} from '@techorionai/constellation-ui-kit';
import type { TicketMessage } from '../api/messages';
import classes from './MessageItem.module.css';
import { Person } from './Person';
import { RelativeTime } from './Time';

export type { TicketMessage };

/** A message text with more characters than this shows cut, with a "Show all" button (D9). */
export const TEXT_LIMIT = 2000;

export const TRUNCATED_TEXT = 'The message is longer. The full message is not stored.';
export const UNVERIFIED_TEXT = 'The email checks found no proof of the sender address.';
export const WEB_UNVERIFIED_TEXT = 'The sender address is not verified.';

/** The texts of the failure codes of a reply (D4). Another code gets the last text. */
const FAILURE_TEXTS: Record<string, string> = {
  sender_not_allowed: 'The email service does not permit the sender address.',
  recipient_suppressed: 'The customer address is on the suppression list.',
  rejected: 'The email service refused the email.',
  expired: 'The email was not sent in time.',
};
const FAILURE_FALLBACK = 'The email was not sent.';

export function failureText(code: string | undefined): string {
  return (code !== undefined ? FAILURE_TEXTS[code] : undefined) ?? FAILURE_FALLBACK;
}

const DELIVERY_LABELS: Record<string, string> = {
  pending: 'Pending',
  accepted: 'Accepted',
  sent: 'Sent',
  failed: 'Failed',
};

/** The Badge color of each delivery state (D24). One map for the page. */
const DELIVERY_COLORS: Record<string, string> = {
  pending: 'gray',
  accepted: 'gray',
  sent: 'green',
  failed: 'red',
};

/** The label of a delivery state. An unknown state gets "Unknown" (D12). */
export function deliveryLabel(status: string): string {
  return Object.hasOwn(DELIVERY_LABELS, status) ? DELIVERY_LABELS[status]! : 'Unknown';
}

/** The text label of a message. An unknown kind gets "Message" (D12, D25). */
export function kindLabel(kind: string): string {
  if (kind === 'customer_email' || kind === 'customer_web') return 'Customer';
  if (kind === 'agent_reply') return 'Reply';
  return 'Message';
}

/** An actor with the name of the current user when the ID is the `sub` of that user (D10). */
function actorOf(type: string, id: string, user: AuthUser | null): Actor {
  const name = user && user.sub === id ? user.name : undefined;
  return name ? { type, id, name } : { type, id };
}

/** The name of an author with no ID. The API contract has `authorId` as an optional field. */
export const NO_AUTHOR_ID_NAME = 'Unknown';

/**
 * The author of an agent reply (D10, D13). With `actId`, an agent acted for the user `authorId`.
 * The `ActorBadge` stays for this attribution (guideline 13.3). In the other cases the author is
 * a `PersonLabel`. A reply from before the field `authorType` came from a user. A reply with no
 * `authorId` shows the text "Unknown" and no ID.
 */
export function ReplyAuthor({ message }: { message: TicketMessage }) {
  const { user } = useAuth();
  const authorId = message.authorId;
  if (message.actId !== undefined) {
    const agent = actorOf('agent', message.actId, user);
    if (!authorId) return <ActorBadge actor={agent} />;
    return <ActorBadge actor={agent} forActor={actorOf('user', authorId, user)} />;
  }
  if (!authorId) return <Text fw={600}>{NO_AUTHOR_ID_NAME}</Text>;
  return <Person id={authorId} type={message.authorType ?? 'user'} />;
}

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
}

/**
 * One message of the conversation. The text is plain text in a `pre-wrap` block. The component
 * never makes HTML or a link from the text (D1).
 */
export function MessageItem({
  message,
  customer,
}: {
  message: TicketMessage;
  /** The customer of the ticket. Without it, a customer message has no `PersonLabel` (D21). */
  customer?: { id: string; name: string } | undefined;
}) {
  const [showAll, setShowAll] = useState(false);
  const characters = [...message.text];
  const cut = !showAll && characters.length > TEXT_LIMIT;
  const text = cut ? characters.slice(0, TEXT_LIMIT).join('') : message.text;
  const unverified =
    (message.kind === 'customer_email' || message.kind === 'customer_web') &&
    message.senderVerified !== true;
  const failed = message.deliveryStatus === 'failed' || message.failureCode !== undefined;

  const outbound = message.kind === 'agent_reply';
  const inbound = message.kind === 'customer_email' || message.kind === 'customer_web';

  return (
    <Paper
      withBorder
      p="sm"
      component="li"
      className={`${classes.item} ${outbound ? classes.outbound : ''}`}
      data-direction={outbound ? 'outbound' : inbound ? 'inbound' : 'other'}
    >
      <Stack gap="xs">
        <Group gap="xs">
          {outbound ? (
            <ReplyAuthor message={message} />
          ) : inbound && customer ? (
            <PersonLabel id={customer.id} name={customer.name} />
          ) : null}
          <Text fw={600}>{kindLabel(message.kind)}</Text>
          <Text size="sm" c="dimmed">
            <RelativeTime value={message.createdAt} />
          </Text>
          {message.deliveryStatus !== undefined ? (
            <Badge variant="light" color={DELIVERY_COLORS[message.deliveryStatus] ?? 'gray'}>
              {deliveryLabel(message.deliveryStatus)}
            </Badge>
          ) : null}
        </Group>
        {unverified ? (
          <Group gap={6} wrap="nowrap" align="flex-start">
            <IconAlertTriangle
              size={ICON_SM}
              stroke={ICON_STROKE_SM}
              color="var(--mantine-color-orange-text)"
              aria-hidden="true"
            />
            <Text size="sm" c="orange">
              {message.kind === 'customer_web' ? WEB_UNVERIFIED_TEXT : UNVERIFIED_TEXT}
            </Text>
          </Group>
        ) : null}
        <Text className={classes.body}>{text}</Text>
        {cut ? (
          <Group>
            <Button variant="default" size="xs" onClick={() => setShowAll(true)}>
              Show all
            </Button>
          </Group>
        ) : null}
        {message.textTruncated ? (
          <Text size="sm" c="dimmed">
            {TRUNCATED_TEXT}
          </Text>
        ) : null}
        {message.attachments.length > 0 ? (
          <Stack gap={0} component="ul" m={0} pl="md" aria-label="Attachments">
            {message.attachments.map((attachment, index) => (
              <li key={index}>
                <Text size="sm">
                  {attachment.filename ?? '(no file name)'} ({formatSize(attachment.sizeBytes)})
                </Text>
              </li>
            ))}
          </Stack>
        ) : null}
        {failed ? (
          <Text size="sm" c="red" role="alert">
            {failureText(message.failureCode)}
          </Text>
        ) : null}
      </Stack>
    </Paper>
  );
}

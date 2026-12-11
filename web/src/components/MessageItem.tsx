import { useState, type ReactNode } from 'react';
import { Badge, Button, Group, Stack, Text } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { IconAlertTriangle, IconCheck, IconRobot } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE,
  ICON_XS,
  PersonAvatar,
  useAuth,
} from '@techorionai/constellation-ui-kit';
import type { TicketMessage } from '../api/messages';
import hd from './hd.module.css';
import classes from './MessageItem.module.css';
import { personText } from './Person';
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

/** The label of a delivery state. An unknown state gets "Unknown" (D12). */
export function deliveryLabel(status: string): string {
  return Object.hasOwn(DELIVERY_LABELS, status) ? DELIVERY_LABELS[status]! : 'Unknown';
}

/**
 * The delivery state of a reply (UD10). "Accepted" and "Sent" are dimmed text with a check icon.
 * Only a state that needs action is a badge: "Pending" is orange and "Failed" is red. An unknown
 * state is dimmed text with no icon.
 */
function Delivery({ status }: { status: string }) {
  const label = deliveryLabel(status);
  if (status === 'accepted' || status === 'sent') {
    return (
      <Group gap={4} wrap="nowrap">
        <IconCheck
          size={ICON_XS}
          stroke={ICON_STROKE}
          color="var(--mantine-color-dimmed)"
          aria-hidden="true"
        />
        <Text size="xs" c="dimmed">
          {label}
        </Text>
      </Group>
    );
  }
  if (status === 'pending' || status === 'failed') {
    return (
      <Badge color={status === 'pending' ? 'orange' : 'red'} size="sm">
        {label}
      </Badge>
    );
  }
  return (
    <Text size="xs" c="dimmed">
      {label}
    </Text>
  );
}

/** The role tag text of a message that is not from a customer. An unknown kind gets "Message" (D12, D25). */
export function kindLabel(kind: string): string {
  if (kind === 'customer_email' || kind === 'customer_web') return 'Customer';
  if (kind === 'agent_reply') return 'Reply';
  return 'Message';
}

/** The role of the author of a reply, from the API field `authorType` (UD27). */
export type ReplyRole = 'staff' | 'agent' | 'service' | 'workflow';

/** The role of a reply. A reply with an `actId` is from an agent. An unknown type is staff. */
export function replyRole(message: TicketMessage): ReplyRole {
  if (message.actId !== undefined) return 'agent';
  const type = message.authorType;
  return type === 'agent' || type === 'service' || type === 'workflow' ? type : 'staff';
}

/** The tag of a role (UD27). Violet and the robot icon are only for the agent (13.3). */
function RoleTag({ role }: { role: ReplyRole }) {
  if (role === 'agent') {
    return (
      <Badge
        color="violet"
        size="sm"
        leftSection={<IconRobot size={12} stroke={ICON_STROKE} aria-hidden="true" />}
      >
        Agent
      </Badge>
    );
  }
  const text = role === 'staff' ? 'Staff' : role === 'service' ? 'Service' : 'Workflow';
  return (
    <Badge color="gray" size="sm">
      {text}
    </Badge>
  );
}

/** The name of an author with no ID. The API contract has `authorId` as an optional field. */
export const NO_AUTHOR_ID_NAME = 'Unknown';

/**
 * The header of a reply: the avatar, the name, the role tag, and the text "for <user>" when an
 * agent acts for a user (D13, UD27). The name has weight 500. The tag follows the name.
 */
function ReplyAuthor({ message, meta }: { message: TicketMessage; meta: ReactNode }) {
  const { user } = useAuth();
  const small = useMediaQuery('(max-width: 47.99em)');
  const role = replyRole(message);
  const authorId = message.authorId;
  const actorId = message.actId ?? (role === 'agent' ? authorId : undefined);
  const nameOf = (id: string | undefined, type: string) =>
    id ? personText(id, type, user) : NO_AUTHOR_ID_NAME;
  const name =
    role === 'agent' ? nameOf(actorId, 'agent') : nameOf(authorId, message.authorType ?? 'user');
  const forName = message.actId !== undefined && authorId ? nameOf(authorId, 'user') : undefined;
  return (
    <>
      {role === 'agent' ? (
        <span
          className={`${classes.agentAvatar} ${small ? hd.avatarSm : hd.avatarMd}`}
          data-size={small ? 'sm' : 'md'}
          aria-hidden="true"
        >
          <IconRobot size={small ? 14 : 18} stroke={ICON_STROKE} />
        </span>
      ) : (
        <PersonAvatar
          size={small ? 'sm' : 'md'}
          type="user"
          {...(user && authorId && user.sub === authorId && user.name ? { name: user.name } : {})}
        />
      )}
      <Group gap={8} wrap="wrap" className={hd.tight}>
        <Group gap={8} wrap="nowrap">
          <Text size="sm" fw={500}>
            {name}
          </Text>
          <RoleTag role={role} />
          {forName ? (
            <Text size="xs" c="dimmed">
              {`for ${forName}`}
            </Text>
          ) : null}
        </Group>
        {meta}
      </Group>
    </>
  );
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
  const other = !outbound && !inbound;
  const small = useMediaQuery('(max-width: 47.99em)');

  // The time and the delivery state stay together. Below `sm` they go to the next line as one
  // unit, so the separator dot is not at the start of a line and the time does not wrap (R17).
  const meta = (
    <Group gap={8} wrap="nowrap" className={classes.meta}>
      {small ? null : (
        <Text size="xs" c="dimmed" aria-hidden="true">
          ·
        </Text>
      )}
      <Text size="xs" c="dimmed">
        <RelativeTime value={message.createdAt} />
      </Text>
      {message.deliveryStatus !== undefined ? <Delivery status={message.deliveryStatus} /> : null}
    </Group>
  );

  return (
    <li
      className={`${classes.item} ${outbound || other ? classes.outbound : ''}`}
      data-direction={outbound ? 'outbound' : inbound ? 'inbound' : 'other'}
    >
      <Group gap="sm" wrap="nowrap" align={small ? 'flex-start' : 'center'}>
        {outbound ? (
          <ReplyAuthor message={message} meta={meta} />
        ) : (
          <>
            {inbound && customer ? (
              <PersonAvatar name={customer.name} size={small ? 'sm' : 'md'} />
            ) : null}
            <Group gap={8} wrap="wrap" className={hd.tight}>
              <Group gap={8} wrap="nowrap">
                {inbound ? (
                  <Text size="sm" fw={500}>
                    {customer ? customer.name : 'Customer'}
                  </Text>
                ) : null}
                {other ? (
                  <Badge color="gray" size="sm">
                    {kindLabel(message.kind)}
                  </Badge>
                ) : null}
              </Group>
              {meta}
            </Group>
          </>
        )}
      </Group>
      <Stack gap="xs" mt={6} pl={{ base: 0, sm: 50 }}>
        {unverified ? (
          <Group gap={6} wrap="nowrap" align="flex-start">
            <IconAlertTriangle
              size={ICON_SM}
              stroke={ICON_STROKE}
              color="var(--mantine-color-orange-text)"
              aria-hidden="true"
            />
            <Text size="sm" c="orange">
              {message.kind === 'customer_web' ? WEB_UNVERIFIED_TEXT : UNVERIFIED_TEXT}
            </Text>
          </Group>
        ) : null}
        <Text size="sm" className={classes.body}>
          {text}
        </Text>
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
    </li>
  );
}

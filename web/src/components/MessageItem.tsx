import { useState } from 'react';
import { Badge, Button, Group, Paper, Stack, Text } from '@mantine/core';
import type { components } from '../api/schema';
import { AuthorTypeBadge } from './AuthorTypeBadge';
import { formatTime } from './messages';

export type TicketMessage = components['schemas']['TicketMessage'];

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

const DELIVERY_STATES = ['pending', 'accepted', 'sent', 'failed'];

/** The label of a delivery state. An unknown state gets "Unknown" (D12). */
export function deliveryLabel(status: string): string {
  return DELIVERY_STATES.includes(status) ? status : 'Unknown';
}

/** The author label of a message. An unknown kind gets "Message" (D12). */
export function kindLabel(kind: string): string {
  if (kind === 'customer_email' || kind === 'customer_web') return 'Customer';
  if (kind === 'agent_reply') return 'Agent reply';
  return 'Message';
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
export function MessageItem({ message }: { message: TicketMessage }) {
  const [showAll, setShowAll] = useState(false);
  const characters = [...message.text];
  const cut = !showAll && characters.length > TEXT_LIMIT;
  const text = cut ? characters.slice(0, TEXT_LIMIT).join('') : message.text;
  const unverified =
    (message.kind === 'customer_email' || message.kind === 'customer_web') &&
    message.senderVerified !== true;
  const failed = message.deliveryStatus === 'failed' || message.failureCode !== undefined;

  return (
    <Paper withBorder p="sm" component="li" style={{ listStyle: 'none' }}>
      <Stack gap="xs">
        <Group gap="xs">
          <Text fw={600}>{kindLabel(message.kind)}</Text>
          <Text size="sm" c="dimmed">
            {formatTime(message.createdAt)}
          </Text>
          {message.kind === 'agent_reply' ? (
            <AuthorTypeBadge authorType={message.authorType} actId={message.actId} />
          ) : null}
          {message.deliveryStatus !== undefined ? (
            <Badge
              variant="light"
              color={
                message.deliveryStatus === 'failed'
                  ? 'red'
                  : message.deliveryStatus === 'sent'
                    ? 'green'
                    : 'gray'
              }
            >
              {deliveryLabel(message.deliveryStatus)}
            </Badge>
          ) : null}
          {unverified ? (
            <Badge variant="light" color="orange">
              Sender not verified
            </Badge>
          ) : null}
        </Group>
        {unverified ? (
          <Text size="sm" c="orange">
            {message.kind === 'customer_web' ? WEB_UNVERIFIED_TEXT : UNVERIFIED_TEXT}
          </Text>
        ) : null}
        <Text style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{text}</Text>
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

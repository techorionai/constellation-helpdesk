import type { ReactNode } from 'react';
import { Box, Button, EmptyState, Group, Skeleton, Text, Tooltip } from '@mantine/core';
import { IconX } from '@tabler/icons-react';
import {
  ConstellationMark,
  ICON_SM,
  ICON_STROKE,
  PriorityLabel,
  StatusDot,
  type PriorityLevel,
} from '@techorionai/constellation-ui-kit';
import { priorityLabel, statusColor, statusLabel } from '../lib/status';
import classes from './hd.module.css';

/** The kit `StatusDot` of a ticket status, in a flex box so a table row has one center line (UD25). */
export function TicketStatusDot({ status, size = 'sm' }: { status: string; size?: 'sm' | 'lg' }) {
  return (
    <span className={classes.inlineFlex}>
      <StatusDot color={statusColor(status)} size={size}>
        {statusLabel(status)}
      </StatusDot>
    </span>
  );
}

/** The level of a priority for the kit `PriorityLabel`. An unknown value has no level. */
export function priorityLevel(priority: string): PriorityLevel | undefined {
  return priority === 'urgent' || priority === 'high' || priority === 'normal' || priority === 'low'
    ? priority
    : undefined;
}

/** The kit `PriorityLabel` of a priority. An unknown priority shows its raw text. */
export function TicketPriorityLabel({ priority }: { priority: string }) {
  const level = priorityLevel(priority);
  return (
    <span className={classes.inlineFlex}>
      {level ? (
        <PriorityLabel level={level} label={priorityLabel(priority)} />
      ) : (
        <Text size="sm">{priority}</Text>
      )}
    </span>
  );
}

/** The product mark of a page outside the app shell: the tile and the name (UD18). */
export function BrandMark({ name = 'Help desk' }: { name?: string }) {
  return (
    <Group gap={10} mb="lg" wrap="nowrap">
      <ConstellationMark size={28} />
      <Text size="sm" fw={600}>
        {name}
      </Text>
    </Group>
  );
}

/** An empty list: an icon, a title, one line of reason, and one action. */
export function ListEmpty({
  icon,
  title,
  text,
  action,
  order = 2,
}: {
  icon: ReactNode;
  title: string;
  text: ReactNode;
  action?: ReactNode;
  order?: 2 | 3;
}) {
  return (
    <Box py={56} px="md">
      <EmptyState icon={icon}>
        <EmptyState.Title order={order}>{title}</EmptyState.Title>
        <EmptyState.Description>{text}</EmptyState.Description>
        {action ? <EmptyState.Actions mt="sm">{action}</EmptyState.Actions> : null}
      </EmptyState>
    </Box>
  );
}

/** The button that removes all filter values of a list. It shows only when a filter has a value. */
export function ClearFilters({
  text = 'Clear filters',
  onClick,
}: {
  text?: string;
  onClick: () => void;
}) {
  return (
    <Button
      variant="default"
      leftSection={<IconX size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
      onClick={onClick}
    >
      {text}
    </Button>
  );
}

/** The line height in px of the body text. A skeleton box has this height. */
const TEXT_LINE_HEIGHT = 20;

/** A skeleton bar in a box with the line height of the real text, so the row keeps its height (UD21). */
export function Bar({
  w,
  h = 10,
  lh = TEXT_LINE_HEIGHT,
  circle = false,
}: {
  w: number | string;
  h?: number;
  lh?: number;
  circle?: boolean;
}) {
  return (
    <Box h={lh} className={classes.barBox}>
      <Skeleton h={h} w={circle ? h : w} circle={circle} />
    </Box>
  );
}

/** Placeholder records of a skeleton table. */
export const skeletonRows = (n: number) =>
  Array.from({ length: n }, (_, i) => ({ id: `s${i}`, i }));

/** The number of different widths that the skeleton bars of a column use. */
const VARY_STEPS = 3;

/** The width of a skeleton bar changes from row to row, so the skeleton does not look like a grid. */
export const vary = (i: number, base: number, step = 12) => `${base - (i % VARY_STEPS) * step}%`;

/** An email address that breaks only after the `@` sign when each part fits on the line (UD26). */
export function EmailText({ email }: { email: string }) {
  const at = email.indexOf('@');
  if (at < 0) return <span className={classes.emailPart}>{email}</span>;
  return (
    <span>
      <span className={classes.emailPart}>{email.slice(0, at + 1)}</span>
      <wbr />
      <span className={classes.emailPart}>{email.slice(at + 1)}</span>
    </span>
  );
}

/** An email address in a narrow value column: one line with an ellipsis and the full address in a tooltip (UD11). */
export function EmailLine({ email, size = 'xs' }: { email: string; size?: 'xs' | 'sm' }) {
  return (
    <Tooltip label={email} openDelay={300} multiline maw={320}>
      <Text size={size} c="dimmed" truncate="end" title={email}>
        {email}
      </Text>
    </Tooltip>
  );
}

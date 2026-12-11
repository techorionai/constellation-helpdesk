import type { components } from '../api/schema';

type Status = components['schemas']['TicketStatus'];
type Priority = components['schemas']['TicketPriority'];

/** The Badge color of each ticket status (guideline section 3.2, D18 of plan 024). */
const STATUS_COLORS: Record<Status, string> = {
  open: 'constellation',
  pending: 'orange',
  resolved: 'green',
  closed: 'gray',
};

/** The text of each ticket status. It starts with a capital letter (guideline section 15). */
const STATUS_LABELS: Record<Status, string> = {
  open: 'Open',
  pending: 'Pending',
  resolved: 'Resolved',
  closed: 'Closed',
};

/** The Badge color of each priority. Low and normal are gray (D18). */
const PRIORITY_COLORS: Record<Priority, string> = {
  low: 'gray',
  normal: 'gray',
  high: 'orange',
  urgent: 'red',
};

/** The text of each priority in a list column. */
const PRIORITY_LABELS: Record<Priority, string> = {
  low: 'Low',
  normal: 'Normal',
  high: 'High',
  urgent: 'Urgent',
};

/** The Badge color of a ticket status. An unknown status gives `gray` (D4). */
export function statusColor(status: string): string {
  return Object.hasOwn(STATUS_COLORS, status) ? STATUS_COLORS[status as Status] : 'gray';
}

/** The text of a ticket status. An unknown status shows as it is. */
export function statusLabel(status: string): string {
  return Object.hasOwn(STATUS_LABELS, status) ? STATUS_LABELS[status as Status] : status;
}

/** The Badge color of a priority. An unknown priority gives `gray`. */
export function priorityColor(priority: string): string {
  return Object.hasOwn(PRIORITY_COLORS, priority) ? PRIORITY_COLORS[priority as Priority] : 'gray';
}

/** The text of a priority in a list column, for example "High" (D17). */
export function priorityLabel(priority: string): string {
  return Object.hasOwn(PRIORITY_LABELS, priority)
    ? PRIORITY_LABELS[priority as Priority]
    : priority;
}

/** The text of a priority badge, with the word "priority", for example "High priority" (D17). */
export function priorityBadgeLabel(priority: string): string {
  return Object.hasOwn(PRIORITY_LABELS, priority)
    ? `${PRIORITY_LABELS[priority as Priority]} priority`
    : priority;
}

export const STATUS_VALUES: Status[] = ['open', 'pending', 'resolved', 'closed'];
export const PRIORITY_VALUES: Priority[] = ['low', 'normal', 'high', 'urgent'];

/** The text of a ticket channel. An unknown channel shows its raw value (D12). */
export function channelLabel(channel: string): string {
  return channel === 'api'
    ? 'API'
    : channel === 'email'
      ? 'Email'
      : channel === 'web'
        ? 'Web form'
        : channel;
}

/** The options of the status control of the ticket header. */
export const STATUS_OPTIONS = STATUS_VALUES.map((value) => ({
  value,
  label: statusLabel(value),
  color: statusColor(value),
}));

/** The options of the priority control of the ticket header. Each option has its level. */
export const PRIORITY_OPTIONS = PRIORITY_VALUES.map((value) => ({
  value,
  label: priorityLabel(value),
  priorityLevel: value,
}));

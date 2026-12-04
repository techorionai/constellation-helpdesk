import type { components } from '../api/schema';

type Status = components['schemas']['TicketStatus'];

/** The Badge color of each ticket status (guideline section 3.2). */
const STATUS_COLORS: Record<Status, string> = {
  open: 'constellation',
  pending: 'orange',
  resolved: 'green',
  closed: 'gray',
};

/** The Badge color of a ticket status. An unknown status gives `gray` (D4). */
export function statusColor(status: string): string {
  return Object.hasOwn(STATUS_COLORS, status) ? STATUS_COLORS[status as Status] : 'gray';
}

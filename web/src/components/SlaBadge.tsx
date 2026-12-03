import { Badge } from '@mantine/core';
import { slaSummary, type TicketSla } from './sla';

/** The SLA badge of a ticket in the ticket list (D1). It shows nothing if no badge is needed. */
export function SlaBadge({ sla, now }: { sla: TicketSla | undefined; now: number }) {
  const summary = slaSummary(sla, now);
  if (!summary) return null;
  return (
    <Badge variant="light" color={summary.color}>
      {summary.text}
    </Badge>
  );
}

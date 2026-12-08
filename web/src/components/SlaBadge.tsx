import { Badge, Text, Tooltip, VisuallyHidden } from '@mantine/core';
import { listSla, NO_SLA_TEXT, SLA_LABELS, type SlaPolicy, type TicketSla } from './sla';

/**
 * The SLA state of a ticket in the ticket list and in a card (D22). It shows the text and the
 * color of the kit `timerState`, the same as the ticket page. The target name is in the tooltip
 * and in the accessible name. A ticket with no SLA shows "No SLA" in dimmed text.
 */
export function SlaBadge({
  sla,
  priority,
  policies,
  now,
}: {
  sla: TicketSla | undefined;
  priority: string;
  policies: readonly SlaPolicy[] | undefined;
  now: number;
}) {
  const view = listSla(sla, priority, policies, now);
  if (!view) {
    return (
      <Text size="sm" c="dimmed">
        {NO_SLA_TEXT}
      </Text>
    );
  }
  const name = SLA_LABELS[view.kind];
  return (
    <Tooltip label={name}>
      <Badge variant="light" color={view.state.color} data-sla-status={view.state.status}>
        <VisuallyHidden component="span">{`${name}: `}</VisuallyHidden>
        <span>{view.state.text}</span>
      </Badge>
    </Tooltip>
  );
}

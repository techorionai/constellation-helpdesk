import { Text, Tooltip, VisuallyHidden } from '@mantine/core';
import { listSla, NO_SLA_TEXT, SLA_LABELS, type SlaPolicy, type TicketSla } from './sla';

/** The text color of an SLA state. Red and orange use shade 8 in light and shade 3 in dark (D5). */
function slaColor(color: string): string | undefined {
  if (color === 'red' || color === 'orange' || color === 'green') {
    return `light-dark(var(--mantine-color-${color}-8), var(--mantine-color-${color}-3))`;
  }
  return undefined;
}

/**
 * The SLA state of a ticket in the ticket list and in a card (D5). It shows the text and the
 * color of the kit `timerState` as colored text, not as a badge. The target name is in the
 * tooltip and in the accessible name. A ticket with no SLA shows "No SLA" in dimmed text.
 */
export function SlaText({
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
      <Text size="sm" c="dimmed" span>
        {NO_SLA_TEXT}
      </Text>
    );
  }
  const name = SLA_LABELS[view.kind];
  const color = slaColor(view.state.color);
  const strong = view.state.color === 'red' || view.state.color === 'orange';
  return (
    <Tooltip label={name}>
      <Text
        size="sm"
        fw={strong ? 500 : 400}
        span
        {...(color ? { c: color } : {})}
        data-sla-status={view.state.status}
      >
        <VisuallyHidden component="span">{`${name}: `}</VisuallyHidden>
        <span>{view.state.text}</span>
      </Text>
    </Tooltip>
  );
}

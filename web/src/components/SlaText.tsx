import { Text, Tooltip, VisuallyHidden } from '@mantine/core';
import classes from './hd.module.css';
import {
  listSla,
  NO_SLA_TEXT,
  listTimerText,
  SLA_LABELS,
  type SlaPolicy,
  type TicketSla,
} from './sla';

/** The text color of an SLA state. Red and orange use shade 8 in light and shade 3 in dark (D5). */
function slaColor(color: string): string {
  if (color === 'red' || color === 'orange' || color === 'green') {
    return `light-dark(var(--mantine-color-${color}-8), var(--mantine-color-${color}-3))`;
  }
  return 'dimmed';
}

/**
 * The SLA state of a ticket in the ticket list and in a card (D5). It shows the short text (R13) and the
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
    <Tooltip label={`${name}: ${view.state.text}`}>
      <Text size="sm" fw={strong ? 500 : 400} span c={color} data-sla-status={view.state.status}>
        <VisuallyHidden component="span">{`${name}: `}</VisuallyHidden>
        <span className={classes.slaText}>{listTimerText(view.state.text)}</span>
      </Text>
    </Tooltip>
  );
}

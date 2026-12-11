import { Stack, Text } from '@mantine/core';
import { TimerProgress } from '@techorionai/constellation-ui-kit';
import {
  FIRST_RESPONSE_STOPPED_TEXT,
  NO_SLA_TEXT,
  SLA_LABELS,
  shortTimerState,
  ticketSla,
  type SlaPolicy,
  type TicketSla,
} from './sla';
import { useNow } from './useNow';

/**
 * The SLA timers of the side panel of the ticket page (D5, D22, D23). Each target is a kit
 * `TimerProgress`. A ticket with no SLA shows one dimmed text.
 */
export function SlaPanel({
  sla,
  priority,
  policies,
  now,
  hideResolution = false,
}: {
  sla: TicketSla | undefined;
  priority: string;
  policies: readonly SlaPolicy[] | undefined;
  now?: number;
  /** Hide the resolution timer, because the triage card shows it (UD6). */
  hideResolution?: boolean;
}) {
  const clock = useNow();
  const view = ticketSla(sla, priority, policies, now ?? clock);
  if (!view) {
    return (
      <Text size="sm" c="dimmed">
        {NO_SLA_TEXT}
      </Text>
    );
  }
  return (
    <Stack gap="md">
      <Stack gap={4}>
        <TimerProgress
          label={SLA_LABELS.first_response}
          state={shortTimerState(view.firstResponse)}
        />
        {view.firstResponseStopped ? (
          <Text size="xs" c="dimmed">
            {FIRST_RESPONSE_STOPPED_TEXT}
          </Text>
        ) : null}
      </Stack>
      {hideResolution ? null : (
        <TimerProgress label={SLA_LABELS.resolution} state={shortTimerState(view.resolution)} />
      )}
    </Stack>
  );
}

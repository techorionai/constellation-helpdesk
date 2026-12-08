import { Stack, Text } from '@mantine/core';
import { splitMinutes } from '@techorionai/constellation-ui-kit';

/** The text of a duration in minutes with the number and the unit of the kit, for example "7 days". */
export function durationText(minutes: number): string {
  const { value, unit } = splitMinutes(minutes);
  return `${value} ${value === 1 ? unit.replace(/s$/, '') : unit}`;
}

/**
 * The read view of a duration (D5, D20). It has the same place as the kit `DurationInput` and
 * follows the read view rule of kit D12: a small dimmed label above the value, with no colon. It
 * shows no raw minutes.
 */
export function DurationReadView({
  label,
  minutes,
}: {
  label: string;
  minutes: number | undefined;
}) {
  return (
    <Stack gap={2}>
      <Text size="sm" c="dimmed">
        {label}
      </Text>
      <Text>{minutes === undefined ? 'No target' : durationText(minutes)}</Text>
    </Stack>
  );
}

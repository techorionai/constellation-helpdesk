import { Tooltip } from '@mantine/core';
import { formatDateTime, formatRelative } from '../lib/format';

/** A time in a list: relative, with the absolute time in a tooltip (guideline section 12.2). */
export function RelativeTime({ value }: { value: string }) {
  return (
    <Tooltip label={formatDateTime(value)}>
      <time dateTime={value}>{formatRelative(value)}</time>
    </Tooltip>
  );
}

/** A time on a detail page: the date and the time (guideline section 12.2). */
export function DateTime({ value }: { value: string }) {
  return <time dateTime={value}>{formatDateTime(value)}</time>;
}

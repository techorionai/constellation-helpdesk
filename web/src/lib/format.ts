import { dayjs } from './dayjs';

// The format helpers of guideline section 12.2. The times show in the time zone of the browser.

const MINUTE = 60_000;

function parse(value: string) {
  const date = dayjs(value);
  return date.isValid() ? date : null;
}

/** A relative time for lists, for example "5 minutes ago". `now` is in milliseconds. */
export function formatRelative(value: string, now: number = Date.now()): string {
  const date = parse(value);
  return date ? date.from(dayjs(now)) : value;
}

/** A date and a time for detail pages, for example "4 Dec 2026, 14:05". */
export function formatDateTime(value: string): string {
  const date = parse(value);
  return date ? date.format('D MMM YYYY, HH:mm') : value;
}

/** A date with no time, for example "4 Dec 2026". */
export function formatDate(value: string): string {
  const date = parse(value);
  return date ? date.format('D MMM YYYY') : value;
}

/**
 * A duration in milliseconds, for example "45 min", "2 h 15 min", or "1 d 3 h" for 24 hours or
 * more (D10).
 */
export function formatDuration(ms: number): string {
  const total = Math.max(0, Math.floor(ms / MINUTE));
  if (total < 1) return 'less than 1 min';
  const days = Math.floor(total / 1440);
  const hours = Math.floor((total % 1440) / 60);
  const minutes = total % 60;
  if (days > 0) return hours > 0 ? `${days} d ${hours} h` : `${days} d`;
  if (hours > 0) return minutes > 0 ? `${hours} h ${minutes} min` : `${hours} h`;
  return `${minutes} min`;
}

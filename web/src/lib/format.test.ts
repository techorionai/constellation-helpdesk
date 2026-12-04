import { describe, expect, it } from 'vitest';
import { formatDate, formatDateTime, formatDuration, formatRelative } from './format';

// The test run uses the time zone UTC (vitest.config.ts).
const TIME = '2026-12-04T14:05:12Z';
const MIN = 60_000;
const HOUR = 60 * MIN;

describe('format helpers', () => {
  // U13
  it('U13 formats the times and the durations', () => {
    expect(Intl.DateTimeFormat().resolvedOptions().timeZone).toBe('UTC');
    expect(formatRelative(TIME, Date.parse(TIME) + 5 * MIN)).toBe('5 minutes ago');
    expect(formatDateTime(TIME)).toBe('4 Dec 2026, 14:05');
    expect(formatDate(TIME)).toBe('4 Dec 2026');
    expect(formatDuration(45 * MIN)).toBe('45 min');
    expect(formatDuration(2 * HOUR + 15 * MIN)).toBe('2 h 15 min');
    expect(formatDuration(27 * HOUR)).toBe('1 d 3 h');
  });

  it('gives the value back for a value that is not a time', () => {
    expect(formatDateTime('not a time')).toBe('not a time');
    expect(formatRelative('not a time')).toBe('not a time');
  });

  it('gives the short durations', () => {
    expect(formatDuration(30_000)).toBe('less than 1 min');
    expect(formatDuration(2 * HOUR)).toBe('2 h');
    expect(formatDuration(48 * HOUR)).toBe('2 d');
  });
});

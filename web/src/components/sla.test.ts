import { describe, expect, it } from 'vitest';
import { slaSummary, type SlaTarget } from './sla';

const NOW = Date.parse('2026-12-03T12:00:00Z');
const at = (ms: number) => new Date(NOW + ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;

function target(extra: Partial<SlaTarget> = {}): SlaTarget {
  return { dueAt: at(HOUR), breached: false, paused: false, ...extra };
}

describe('slaSummary', () => {
  // U2
  it('U2 shows "Due in 30 min" in yellow for a first response due in 30 minutes', () => {
    expect(slaSummary({ firstResponse: target({ dueAt: at(30 * MIN) }) }, NOW)).toEqual({
      text: 'Due in 30 min',
      color: 'yellow',
    });
  });

  it('shows the default color for a target due in 3 hours, and uses the nearest target', () => {
    const sla = {
      firstResponse: target({ dueAt: at(5 * HOUR) }),
      resolution: target({ dueAt: at(3 * HOUR) }),
    };
    expect(slaSummary(sla, NOW)).toEqual({ text: 'Due in 3 h', color: 'blue' });
  });

  // U3
  it('U3 shows "Breached" in red for a breached resolution', () => {
    expect(slaSummary({ resolution: target({ breached: true }) }, NOW)).toEqual({
      text: 'Breached',
      color: 'red',
    });
  });

  // U4
  it('U4 shows "Paused, 2 h left" in gray for a paused resolution and a complete first response', () => {
    const sla = {
      firstResponse: target({ completedAt: at(-HOUR) }),
      resolution: target({
        paused: true,
        pausedAt: at(-30 * MIN),
        dueAt: at(90 * MIN),
      }),
    };
    expect(slaSummary(sla, NOW)).toEqual({ text: 'Paused, 2 h left', color: 'gray' });
  });

  // U12
  it('U12 shows no badge for a stopped first response and a complete resolution', () => {
    const sla = {
      firstResponse: target({ stoppedAt: at(-HOUR) }),
      resolution: target({ completedAt: at(-HOUR) }),
    };
    expect(slaSummary(sla, NOW)).toBeNull();
  });

  it('shows no badge for a ticket with no sla', () => {
    expect(slaSummary(undefined, NOW)).toBeNull();
  });

  // U13
  it('U13 shows "Overdue 2 min" in red for a running target in the past', () => {
    expect(slaSummary({ firstResponse: target({ dueAt: at(-2 * MIN) }) }, NOW)).toEqual({
      text: 'Overdue 2 min',
      color: 'red',
    });
  });

  it('U13 shows "Breached" in red for a complete and breached first response', () => {
    const sla = { firstResponse: target({ completedAt: at(-MIN), breached: true }) };
    expect(slaSummary(sla, NOW)).toEqual({ text: 'Breached', color: 'red' });
  });
});

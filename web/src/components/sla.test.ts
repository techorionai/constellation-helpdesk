import { describe, expect, it } from 'vitest';
import { listSla, targetState, ticketSla, type SlaPolicy, type SlaTarget } from './sla';

const NOW = Date.parse('2026-12-03T12:00:00Z');
const at = (ms: number) => new Date(NOW + ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;

function target(extra: Partial<SlaTarget> = {}): SlaTarget {
  return { dueAt: at(HOUR), breached: false, paused: false, ...extra };
}

const POLICIES: SlaPolicy[] = [
  {
    priority: 'high',
    firstResponseMinutes: 240,
    resolutionMinutes: 1440,
    updatedAt: '2026-11-01T10:00:00Z',
  },
];

describe('the SLA helper', () => {
  // 47-U13
  it('47-U13 gives "Due in 30 minutes" in orange and a progress for 30 minutes of a 4-hour target', () => {
    const view = listSla({ firstResponse: target({ dueAt: at(30 * MIN) }) }, 'high', POLICIES, NOW);
    expect(view?.kind).toBe('first_response');
    expect(view?.state.text).toBe('Due in 30 minutes');
    expect(view?.state.color).toBe('orange');
    expect(view?.state.progress).toBeCloseTo(87.5);
  });

  // 47-U13
  it('47-U13 gives "Breached 2 hours ago" in red for a breached target', () => {
    const view = listSla(
      { resolution: target({ dueAt: at(-2 * HOUR), breached: true }) },
      'high',
      POLICIES,
      NOW,
    );
    expect(view?.state.text).toBe('Breached 2 hours ago');
    expect(view?.state.color).toBe('red');
  });

  // 47-U13
  it('47-U13 gives no SLA view for a ticket with no sla', () => {
    expect(listSla(undefined, 'high', POLICIES, NOW)).toBeNull();
    expect(ticketSla(undefined, 'high', POLICIES, NOW)).toBeNull();
  });

  it('shows the open target that is due first, and not a target with a stop or a completion', () => {
    const sla = {
      firstResponse: target({ dueAt: at(5 * HOUR) }),
      resolution: target({ dueAt: at(3 * HOUR) }),
    };
    expect(listSla(sla, 'high', POLICIES, NOW)?.kind).toBe('resolution');
    const met = {
      firstResponse: target({ dueAt: at(HOUR), completedAt: at(-HOUR) }),
      resolution: target({ dueAt: at(9 * HOUR) }),
    };
    const view = listSla(met, 'high', POLICIES, NOW);
    expect(view?.kind).toBe('resolution');
    expect(view?.state.text).toBe('Due in 9 hours');
  });

  it('shows the state of the resolution target when no target is open', () => {
    const sla = {
      firstResponse: target({ stoppedAt: at(-HOUR) }),
      resolution: target({ completedAt: at(-HOUR) }),
    };
    const view = listSla(sla, 'high', POLICIES, NOW);
    expect(view?.kind).toBe('resolution');
    expect(view?.state.text).toBe('Met');
    expect(view?.state.color).toBe('green');
  });

  // 47-U14
  it('47-U14 uses the 1-hour rule only and no progress with no policy target', () => {
    const view = listSla({ firstResponse: target({ dueAt: at(30 * MIN) }) }, 'low', POLICIES, NOW);
    expect(view?.state.color).toBe('orange');
    expect(view?.state.progress).toBeUndefined();
    const later = listSla(
      { firstResponse: target({ dueAt: at(3 * HOUR) }) },
      'low',
      undefined,
      NOW,
    );
    expect(later?.state.color).toBe('gray');
    expect(later?.state.progress).toBeUndefined();
  });

  it('gives null for a target that has a date that is not valid', () => {
    expect(targetState(target({ dueAt: 'not a date' }), NOW)).toBeNull();
  });

  it('ticketSla marks a stopped first response target', () => {
    const view = ticketSla(
      { firstResponse: target({ stoppedAt: at(-MIN) }), resolution: target() },
      'high',
      POLICIES,
      NOW,
    );
    expect(view?.firstResponseStopped).toBe(true);
    expect(view?.firstResponse?.text).toBe('Stopped');
    expect(view?.resolution?.text).toBe('Due in 1 hour');
  });
});

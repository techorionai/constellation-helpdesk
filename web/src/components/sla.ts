import type { components } from '../api/schema';
import { formatDuration } from '../lib/format';

export type SlaTarget = components['schemas']['SlaTarget'];
export type TicketSla = components['schemas']['TicketSla'];

const HOUR = 60 * 60_000;

function time(value: string): number {
  return new Date(value).getTime();
}

/** A target runs if it has no completion, no stop, and no pause, and it did not breach. */
export function isRunning(target: SlaTarget): boolean {
  return (
    !target.breached &&
    !target.paused &&
    target.completedAt === undefined &&
    target.stoppedAt === undefined &&
    target.pausedAt === undefined
  );
}

export interface SlaSummary {
  text: string;
  color: 'red' | 'yellow' | 'blue' | 'gray';
}

/**
 * The summary of the SLA of a ticket for the ticket list (D1). It returns `null` if the ticket
 * needs no badge. `now` is the time of the browser clock in milliseconds.
 */
export function slaSummary(sla: TicketSla | undefined, now: number): SlaSummary | null {
  if (!sla) return null;
  const targets = [sla.firstResponse, sla.resolution].filter(
    (t): t is SlaTarget => t !== undefined,
  );
  if (targets.some((t) => t.breached)) return { text: 'Breached', color: 'red' };
  const running = targets.filter(isRunning).sort((a, b) => time(a.dueAt) - time(b.dueAt))[0];
  if (running) {
    const left = time(running.dueAt) - now;
    if (left < 0) return { text: `Overdue ${formatDuration(-left)}`, color: 'red' };
    return {
      text: `Due in ${formatDuration(left)}`,
      color: left < HOUR ? 'yellow' : 'blue',
    };
  }
  const resolution = sla.resolution;
  if (
    resolution &&
    resolution.paused &&
    resolution.pausedAt !== undefined &&
    resolution.completedAt === undefined &&
    resolution.stoppedAt === undefined
  ) {
    const left = time(resolution.dueAt) - time(resolution.pausedAt);
    return { text: `Paused, ${formatDuration(left)} left`, color: 'gray' };
  }
  return null;
}

export type SlaTargetKind = 'first_response' | 'resolution';

export interface SlaTargetState {
  state:
    | 'none'
    | 'running'
    | 'overdue'
    | 'paused'
    | 'complete'
    | 'stopped'
    | 'breached'
    | 'breached_complete'
    | 'breached_stopped';
  /** The main text of the row. If the state has a time, it is the text before the time. */
  text: string;
  /**
   * The time of the state as an ISO 8601 text, if the state has one. The panel shows it in a
   * `<time>` element after `text` (guideline section 12.2).
   */
  at?: string;
  /** The text after the time, if the state has one. */
  after?: string;
  /** The text about the duration, if the state has one. */
  detail?: string;
}

/** The state of one target for the SLA panel (D3). */
export function slaTargetState(
  target: SlaTarget | undefined,
  now: number,
  kind: SlaTargetKind = 'first_response',
): SlaTargetState {
  if (!target) return { state: 'none', text: 'No target' };
  const due = time(target.dueAt);
  if (target.breached) {
    if (target.completedAt !== undefined) {
      return {
        state: 'breached_complete',
        text: 'Complete at',
        at: target.completedAt,
        after: ', breached',
        detail: `${formatDuration(time(target.completedAt) - due)} over`,
      };
    }
    if (target.stoppedAt !== undefined) {
      return {
        state: 'breached_stopped',
        text: 'Stopped at',
        at: target.stoppedAt,
        after: ', breached',
      };
    }
    return { state: 'breached', text: 'Breached', detail: `${formatDuration(now - due)} over` };
  }
  if (target.completedAt !== undefined) {
    return { state: 'complete', text: 'Complete at', at: target.completedAt };
  }
  if (target.stoppedAt !== undefined) {
    const reason =
      kind === 'first_response' ? '. A person resolved the ticket before the first reply.' : '.';
    return { state: 'stopped', text: 'Stopped at', at: target.stoppedAt, after: reason };
  }
  if (target.paused && target.pausedAt !== undefined) {
    return {
      state: 'paused',
      text: 'Paused since',
      at: target.pausedAt,
      detail: `${formatDuration(due - time(target.pausedAt))} left. The due time moves at the end of the pause.`,
    };
  }
  if (due < now) {
    return {
      state: 'overdue',
      text: 'Due',
      at: target.dueAt,
      detail: `Overdue ${formatDuration(now - due)}`,
    };
  }
  return {
    state: 'running',
    text: 'Due',
    at: target.dueAt,
    detail: `${formatDuration(due - now)} left`,
  };
}

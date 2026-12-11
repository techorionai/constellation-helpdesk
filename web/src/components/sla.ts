import { timerState, type TimerState } from '@techorionai/constellation-ui-kit';
import type { components } from '../api/schema';

export type SlaTarget = components['schemas']['SlaTarget'];
export type TicketSla = components['schemas']['TicketSla'];
export type SlaPolicy = components['schemas']['SlaPolicy'];

export type SlaKind = 'first_response' | 'resolution';

/** The names of the targets, for the labels of the timers and the accessible names (D22). */
export const SLA_LABELS: Record<SlaKind, string> = {
  first_response: 'First response',
  resolution: 'Resolution',
};

/** The text of a stopped first response target (D23). */
export const FIRST_RESPONSE_STOPPED_TEXT = 'The ticket was resolved before the first reply.';

/** The text of a ticket with no SLA (D22). */
export const NO_SLA_TEXT = 'No SLA';

const MINUTE = 60_000;

/** The target time of one target in milliseconds, or `undefined` with no policy target (D5). */
function totalOf(
  policies: readonly SlaPolicy[] | undefined,
  priority: string,
  kind: SlaKind,
): number | undefined {
  const policy = policies?.find((item) => item.priority === priority);
  const minutes =
    kind === 'first_response' ? policy?.firstResponseMinutes : policy?.resolutionMinutes;
  return typeof minutes === 'number' && minutes > 0 ? minutes * MINUTE : undefined;
}

/**
 * The state of one target on the kit `timerState` (D5). `totalMs` is the target time of the
 * policy. It gives the progress and the "due soon" rule. A value that is not a date gives `null`,
 * so the bad data of one target does not break the page.
 */
export function targetState(
  target: SlaTarget | undefined,
  now: number,
  totalMs?: number,
): TimerState | null {
  if (!target) return null;
  try {
    return timerState({
      dueAt: target.dueAt,
      now,
      completedAt: target.completedAt ?? null,
      stoppedAt: target.stoppedAt ?? null,
      pausedAt: target.paused ? (target.pausedAt ?? null) : null,
      breached: target.breached,
      ...(totalMs !== undefined ? { totalMs } : {}),
    });
  } catch {
    return null;
  }
}

export interface TicketSlaView {
  firstResponse: TimerState | null;
  resolution: TimerState | null;
  /** The first response target stopped, because a person resolved the ticket first (D23). */
  firstResponseStopped: boolean;
}

/** The states of both targets of a ticket, for the side panel of the ticket page (D22). */
export function ticketSla(
  sla: TicketSla | undefined,
  priority: string,
  policies: readonly SlaPolicy[] | undefined,
  now: number,
): TicketSlaView | null {
  if (!sla) return null;
  return {
    firstResponse: targetState(
      sla.firstResponse,
      now,
      totalOf(policies, priority, 'first_response'),
    ),
    resolution: targetState(sla.resolution, now, totalOf(policies, priority, 'resolution')),
    firstResponseStopped: sla.firstResponse?.stoppedAt !== undefined,
  };
}

export interface ListSla {
  kind: SlaKind;
  state: TimerState;
}

/**
 * The target for the ticket list and the cards (D22). It is the target with no completion and no
 * stop that is due first. With no such target, it is the resolution target, or the first
 * response target. It returns `null` for a ticket with no SLA or with no valid target.
 */
export function listSla(
  sla: TicketSla | undefined,
  priority: string,
  policies: readonly SlaPolicy[] | undefined,
  now: number,
): ListSla | null {
  if (!sla) return null;
  const targets: { kind: SlaKind; target: SlaTarget }[] = [];
  if (sla.firstResponse) targets.push({ kind: 'first_response', target: sla.firstResponse });
  if (sla.resolution) targets.push({ kind: 'resolution', target: sla.resolution });
  const open = targets
    .filter(({ target }) => target.completedAt === undefined && target.stoppedAt === undefined)
    .sort((a, b) => Date.parse(a.target.dueAt) - Date.parse(b.target.dueAt));
  const rest = [...targets].reverse();
  for (const { kind, target } of [...open, ...rest]) {
    const state = targetState(target, now, totalOf(policies, priority, kind));
    if (state) return { kind, state };
  }
  return null;
}

const UNIT = '(?:years?|months?|weeks?|days?|hours?|minutes?|seconds?)';
const TWO_UNITS = new RegExp(`(\\d+ ${UNIT}) \\d+ ${UNIT}`);
const PAUSED_LEFT = /^Paused, .* left$/;

/** A short form of the timer text for a side panel (R23). It keeps one time unit. */
export function shortTimerText(text: string): string {
  return text.replace(TWO_UNITS, '$1');
}

/**
 * The timer text of a table cell and a card (R13, R23). It keeps one time unit and it drops the
 * time that is left of a paused timer. The full text is in the tooltip.
 */
export function listTimerText(text: string): string {
  return PAUSED_LEFT.test(text) ? 'Paused' : shortTimerText(text);
}

/** The timer state with the short text, for a `TimerProgress` in a narrow place. */
export function shortTimerState(state: TimerState | null): TimerState | null {
  return state ? { ...state, text: shortTimerText(state.text) } : null;
}

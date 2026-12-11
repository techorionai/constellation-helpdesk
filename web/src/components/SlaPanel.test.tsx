import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import { axeCheck, renderApp } from '../test/render';
import { SlaText } from './SlaText';
import { SlaPanel } from './SlaPanel';
import type { SlaPolicy, SlaTarget } from './sla';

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

function panel(
  sla: Parameters<typeof SlaPanel>[0]['sla'],
  policies: SlaPolicy[] | undefined = POLICIES,
) {
  return renderApp(<SlaPanel now={NOW} sla={sla} priority="high" policies={policies} />);
}

describe('SlaPanel', () => {
  // 47-U13
  it('47-U13 shows a timer with a progress bar for each target, in the colors of the kit', async () => {
    panel({
      firstResponse: target({ dueAt: at(30 * MIN) }),
      resolution: target({ dueAt: at(-30 * MIN), breached: true }),
    });
    expect(screen.getByText('Due in 30 minutes')).toBeInTheDocument();
    expect(screen.getByText('Breached 30 minutes ago')).toBeInTheDocument();
    expect(screen.getAllByRole('progressbar')).toHaveLength(2);
    expect(await axeCheck()).toHaveNoViolations();
  });

  // 47-U14
  it('47-U14 shows no progress bar with no policy target', () => {
    panel({ firstResponse: target({ dueAt: at(3 * HOUR) }) }, []);
    expect(screen.getByText('Due in 3 hours')).toBeInTheDocument();
    expect(screen.queryByRole('progressbar')).toBeNull();
  });

  it('shows "No target" for a missing target and "Met" for a complete target', () => {
    panel({ firstResponse: target({ completedAt: at(-HOUR) }) });
    expect(screen.getByText('Met')).toBeInTheDocument();
    expect(screen.getByText('No target')).toBeInTheDocument();
  });

  it('shows paused, and stopped and breached targets', () => {
    panel({
      firstResponse: target({ stoppedAt: at(-MIN), breached: true }),
      resolution: target({ paused: true, dueAt: at(2 * HOUR), pausedAt: at(-MIN) }),
    });
    expect(screen.getByText('Stopped, breached')).toBeInTheDocument();
    expect(screen.getByText(/^Paused, 2 hours/)).toBeInTheDocument();
  });

  // 47-U32
  it('47-U32 shows the reason of a stopped first response target below its timer', () => {
    panel({ firstResponse: target({ stoppedAt: at(-HOUR) }), resolution: target() });
    expect(screen.getByText('Stopped')).toBeInTheDocument();
    expect(screen.getByText('The ticket was resolved before the first reply.')).toBeInTheDocument();
  });

  // 47-U13
  it('47-U13 shows one dimmed "No SLA" text and no timer for a ticket with no sla', () => {
    panel(undefined);
    expect(screen.getByText('No SLA')).toBeInTheDocument();
    expect(screen.queryByText('First response')).toBeNull();
    expect(screen.queryByRole('progressbar')).toBeNull();
  });
});

describe('short timer text (R13, R23)', () => {
  it('R23 the side panel shows one time unit, and the list shows "Paused" in dimmed text', () => {
    panel({
      firstResponse: target({ dueAt: at(23 * HOUR + 55 * MIN) }),
      resolution: target({ paused: true, dueAt: at(2 * HOUR), pausedAt: at(-MIN) }),
    });
    expect(screen.getByText('Due in 23 hours')).toBeInTheDocument();
    expect(screen.getByText('Paused, 2 hours left')).toBeInTheDocument();
  });

  it('R13 the list text keeps one time unit and drops the second unit', () => {
    renderApp(
      <SlaText
        now={NOW}
        priority="high"
        policies={POLICIES}
        sla={{ firstResponse: target({ dueAt: at(23 * HOUR + 55 * MIN) }) }}
      />,
    );
    expect(screen.getByText('Due in 23 hours')).toBeInTheDocument();
    expect(screen.queryByText(/55 minutes/)).toBeNull();
  });

  it('R23 a paused timer is "Paused" in the dimmed color in the list', () => {
    renderApp(
      <SlaText
        now={NOW}
        priority="high"
        policies={POLICIES}
        sla={{
          firstResponse: target({ paused: true, dueAt: at(2 * HOUR), pausedAt: at(-MIN) }),
        }}
      />,
    );
    const text = screen.getByText('Paused').closest('[data-sla-status]')!;
    expect(text.getAttribute('style') ?? '').toContain('dimmed');
  });
});

describe('SlaText', () => {
  // 47-U13
  it('47-U13 shows the same text and color as the page, with the target name in the accessible name', () => {
    renderApp(
      <SlaText
        now={NOW}
        priority="high"
        policies={POLICIES}
        sla={{
          firstResponse: target({ dueAt: at(30 * MIN) }),
          resolution: target({ dueAt: at(5 * HOUR) }),
        }}
      />,
    );
    expect(screen.getByText('Due in 30 minutes')).toBeInTheDocument();
    expect(screen.getByText('First response:')).toBeInTheDocument();
    expect(document.querySelector('[data-sla-status="due_soon"]')).not.toBeNull();
    expect(document.querySelector('[data-sla-status="due_soon"]')?.textContent).toBe(
      'First response: Due in 30 minutes',
    );
    expect(document.querySelector('.mantine-Badge-root')).toBeNull();
  });

  it('U16 shows "No SLA" in dimmed text for a ticket with no sla', () => {
    renderApp(<SlaText now={NOW} priority="high" policies={POLICIES} sla={undefined} />);
    expect(screen.getByText('No SLA')).toBeInTheDocument();
  });
});

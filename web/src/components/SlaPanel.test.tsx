import { describe, expect, it } from 'vitest';
import { screen, within } from '@testing-library/react';
import { axeCheck, renderApp } from '../test/render';
import { SlaPanel } from './SlaPanel';
import { formatDateTime } from '../lib/format';
import type { SlaTarget } from './sla';

const NOW = Date.parse('2026-12-03T12:00:00Z');
const at = (ms: number) => new Date(NOW + ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;

function target(extra: Partial<SlaTarget> = {}): SlaTarget {
  return { dueAt: at(HOUR), breached: false, paused: false, ...extra };
}

const row = (name: string) => within(screen.getByRole('row', { name: new RegExp(`^${name}`) }));

/**
 * The main cell of a target has the text, and the time of the state in a `<time>` element with
 * the ISO 8601 value in `dateTime` (D10, guideline section 12.2).
 */
function expectStateText(name: string, text: string, time: string) {
  const cell = row(name).getAllByRole('cell')[0]!;
  expect(cell.textContent).toBe(text);
  const element = cell.querySelector('time');
  expect(element).not.toBeNull();
  expect(element).toHaveAttribute('dateTime', time);
  expect(element).toHaveTextContent(formatDateTime(time));
}

describe('SlaPanel', () => {
  // U6
  it('U6 shows a running, a complete, and a breached and running target', async () => {
    renderApp(
      <SlaPanel
        now={NOW}
        sla={{
          firstResponse: target({ dueAt: at(45 * MIN) }),
          resolution: target({ dueAt: at(-30 * MIN), breached: true }),
        }}
      />,
    );
    expectStateText('First response', `Due ${formatDateTime(at(45 * MIN))}`, at(45 * MIN));
    expect(row('First response').getByText('45 min left')).toBeInTheDocument();
    expect(row('Resolution').getByText('Breached')).toBeInTheDocument();
    expect(row('Resolution').getByText('30 min over')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });

  it('U6 shows a complete target', () => {
    renderApp(<SlaPanel now={NOW} sla={{ firstResponse: target({ completedAt: at(-HOUR) }) }} />);
    expectStateText('First response', `Complete at ${formatDateTime(at(-HOUR))}`, at(-HOUR));
  });

  it('shows an overdue target that did not breach yet', () => {
    renderApp(<SlaPanel now={NOW} sla={{ firstResponse: target({ dueAt: at(-2 * MIN) }) }} />);
    expect(row('First response').getByText('Overdue 2 min')).toBeInTheDocument();
  });

  // U14
  it('U14 shows a paused, a stopped, a complete and breached, and a stopped and breached target', async () => {
    renderApp(
      <SlaPanel
        now={NOW}
        sla={{
          firstResponse: target({ stoppedAt: at(-HOUR) }),
          resolution: target({
            paused: true,
            dueAt: at(-10 * MIN),
            pausedAt: at(-70 * MIN),
          }),
        }}
      />,
    );
    const resolution = row('Resolution');
    expectStateText('Resolution', `Paused since ${formatDateTime(at(-70 * MIN))}`, at(-70 * MIN));
    expect(resolution.getByText(/^1 h left/)).toBeInTheDocument();
    expect(screen.queryByText(/over/)).toBeNull();
    expectStateText(
      'First response',
      `Stopped at ${formatDateTime(at(-HOUR))}. A person resolved the ticket before the first reply.`,
      at(-HOUR),
    );
    expect(await axeCheck()).toHaveNoViolations();
  });

  it('U14 shows the breached states and "No target"', async () => {
    renderApp(
      <SlaPanel
        now={NOW}
        sla={{
          firstResponse: target({ completedAt: at(-MIN), dueAt: at(-11 * MIN), breached: true }),
        }}
      />,
    );
    expectStateText(
      'First response',
      `Complete at ${formatDateTime(at(-MIN))}, breached`,
      at(-MIN),
    );
    expect(row('First response').getByText('10 min over')).toBeInTheDocument();
    expect(row('Resolution').getByText('No target')).toBeInTheDocument();
    expect(await axeCheck()).toHaveNoViolations();
  });

  it('U14 shows a stopped and breached target', () => {
    renderApp(
      <SlaPanel
        now={NOW}
        sla={{ firstResponse: target({ stoppedAt: at(-MIN), breached: true }) }}
      />,
    );
    expectStateText('First response', `Stopped at ${formatDateTime(at(-MIN))}, breached`, at(-MIN));
  });

  it('shows no panel for a ticket with no sla', () => {
    renderApp(<SlaPanel sla={undefined} />);
    expect(screen.queryByRole('heading', { name: 'SLA' })).toBeNull();
  });
});

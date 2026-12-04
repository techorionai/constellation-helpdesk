import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  AGENT_SCOPES,
  axeCheck,
  fakeApi,
  jsonResponse,
  problemResponse,
  renderRoute,
  type Recorded,
} from '../test/render';
import { SlaPoliciesPage } from './SlaPoliciesPage';

const POLICIES = [
  {
    priority: 'urgent',
    firstResponseMinutes: 15,
    resolutionMinutes: 240,
    updatedAt: '2026-11-01T10:00:00Z',
  },
  {
    priority: 'high',
    firstResponseMinutes: 60,
    resolutionMinutes: 480,
    updatedAt: '2026-11-01T10:00:00Z',
  },
  { priority: 'normal', firstResponseMinutes: 240, updatedAt: '2026-11-01T10:00:00Z' },
  { priority: 'low', updatedAt: '2026-11-01T10:00:00Z' },
];

function setup(put?: (r: Recorded) => Response) {
  const { api, requests } = fakeApi((r) => {
    if (r.method === 'PUT') {
      const priority = r.url.pathname.split('/').pop();
      return put
        ? put(r)
        : jsonResponse({ priority, ...(r.body as object), updatedAt: '2026-12-01T10:00:00Z' });
    }
    return jsonResponse({ items: POLICIES });
  });
  renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
  return requests;
}

const puts = (requests: Recorded[]) => requests.filter((r) => r.method === 'PUT');

async function rowOf(priority: string) {
  const form = await screen.findByRole('form', { name: `Change the ${priority} policy` });
  return within(form);
}

describe('SlaPoliciesPage', () => {
  // U10
  it('U15 U10 has no axe violation and a label for each input', async () => {
    setup();
    await screen.findByRole('heading', { name: 'SLA policies' });
    expect(
      await screen.findAllByRole('textbox', { name: 'First response (minutes)' }),
    ).toHaveLength(4);
    expect(screen.getAllByRole('textbox', { name: 'Resolution (minutes)' })).toHaveLength(4);
    expect(await axeCheck()).toHaveNoViolations();
  });

  it('shows the values in hours and days', async () => {
    setup();
    const urgent = await rowOf('urgent');
    expect(urgent.getByText('15 min')).toBeInTheDocument();
    expect(urgent.getByText('4 h')).toBeInTheDocument();
    const low = await rowOf('low');
    expect(low.getAllByText('No target')).toHaveLength(2);
  });

  // U8, U11
  it.each([
    ['-1', true],
    ['0', true],
    ['1', false],
    ['525600', false],
    ['525601', true],
    ['abc', true],
  ])('U8 checks the value %s (error: %s)', async (value, error) => {
    const requests = setup();
    const row = await rowOf('urgent');
    const input = row.getByRole('textbox', { name: 'First response (minutes)' });
    await userEvent.clear(input);
    await userEvent.type(input, value);
    await userEvent.click(row.getByRole('button', { name: 'Save' }));
    if (error) {
      expect(await row.findByText(/Enter a whole number from 1 to 525600/)).toBeInTheDocument();
      expect(puts(requests)).toHaveLength(0);
    } else {
      await waitFor(() => expect(puts(requests)).toHaveLength(1));
      expect(puts(requests)[0]?.body).toEqual({
        firstResponseMinutes: Number(value),
        resolutionMinutes: 240,
      });
    }
  });

  // U8
  it('U8 sends no target for an empty value', async () => {
    const requests = setup();
    const row = await rowOf('high');
    await userEvent.clear(row.getByRole('textbox', { name: 'Resolution (minutes)' }));
    await userEvent.click(row.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.url.pathname).toBe('/v1/sla-policies/high');
    expect(puts(requests)[0]?.body).toEqual({ firstResponseMinutes: 60 });
  });

  // U9
  it('U9 shows the role text for a 403', async () => {
    setup(() => problemResponse(403, 'insufficient_scope'));
    const row = await rowOf('urgent');
    await userEvent.type(row.getByRole('textbox', { name: 'First response (minutes)' }), '0');
    await userEvent.click(row.getByRole('button', { name: 'Save' }));
    expect(await row.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });

  // U15
  it('U15 shows the text for a 404 sla_policy_not_found on the row', async () => {
    setup(() => problemResponse(404, 'sla_policy_not_found'));
    const row = await rowOf('urgent');
    await userEvent.type(row.getByRole('textbox', { name: 'First response (minutes)' }), '0');
    await userEvent.click(row.getByRole('button', { name: 'Save' }));
    expect(await row.findByText('This SLA policy does not exist.')).toBeInTheDocument();
  });

  // U15
  it('U15 puts the errors of a 422 validation_failed on the 2 inputs', async () => {
    setup(() =>
      problemResponse(422, 'validation_failed', {
        errors: [
          { field: '/firstResponseMinutes', message: 'First is bad.' },
          { field: '/resolutionMinutes', message: 'Resolution is bad.' },
        ],
      }),
    );
    const row = await rowOf('urgent');
    await userEvent.type(row.getByRole('textbox', { name: 'First response (minutes)' }), '0');
    await userEvent.click(row.getByRole('button', { name: 'Save' }));
    expect(await row.findByText('First is bad.')).toBeInTheDocument();
    expect(row.getByText('Resolution is bad.')).toBeInTheDocument();
  });

  // U16
  it('U16 turns "Save" off, on, off', async () => {
    setup();
    const row = await rowOf('urgent');
    const save = row.getByRole('button', { name: 'Save' });
    const input = row.getByRole('textbox', { name: 'First response (minutes)' });
    expect(save).toBeDisabled();
    await userEvent.type(input, '0');
    expect(save).toBeEnabled();
    await userEvent.type(input, '{Backspace}');
    expect(save).toBeDisabled();
  });

  it('shows the permission text for a 403 load', async () => {
    const { api } = fakeApi(() => problemResponse(403, 'insufficient_scope'));
    renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  // U11
  it('U11 shows "SLA policy saved" after a save with 200', async () => {
    setup();
    const row = await rowOf('urgent');
    const input = row.getByRole('textbox', { name: 'First response (minutes)' });
    await userEvent.clear(input);
    await userEvent.type(input, '30');
    await userEvent.click(row.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('SLA policy saved')).toBeInTheDocument();
    // The new row has the saved value and a disabled "Save" button.
    const saved = await rowOf('urgent');
    expect(saved.getByRole('textbox', { name: 'First response (minutes)' })).toHaveValue('30');
    expect(saved.getByText('30 min')).toBeInTheDocument();
    expect(saved.getByRole('button', { name: 'Save' })).toBeDisabled();
  });
});

describe('SlaPoliciesPage without the write scope', () => {
  function setupAgent() {
    const { api, requests } = fakeApi(() => jsonResponse({ items: POLICIES }));
    renderRoute(
      <SlaPoliciesPage />,
      '/settings/sla',
      '/settings/sla',
      api,
      undefined,
      AGENT_SCOPES,
    );
    return requests;
  }

  // U10
  it('U10 shows a read-only table with no input and no "Save" to an agent', async () => {
    setupAgent();
    const table = await screen.findByRole('table');
    const urgent = within(table).getByRole('row', { name: /urgent/ });
    expect(urgent).toHaveTextContent('15 min');
    expect(urgent).toHaveTextContent('4 h');
    expect(within(table).getByRole('row', { name: /low/ })).toHaveTextContent('No target');
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
  });

  // U16
  it('U16 the read-only table has no axe violation', async () => {
    setupAgent();
    await screen.findByRole('table');
    expect(await axeCheck()).toHaveNoViolations();
  });
});

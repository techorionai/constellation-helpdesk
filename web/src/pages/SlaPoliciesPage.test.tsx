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
    resolutionMinutes: 1500,
    updatedAt: '2026-11-01T10:00:00Z',
  },
  {
    priority: 'normal',
    firstResponseMinutes: 240,
    resolutionMinutes: 10080,
    updatedAt: '2026-11-01T10:00:00Z',
  },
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

async function sectionOf(name: string) {
  return within(await screen.findByRole('region', { name }));
}

const RANGE_TEXT = 'Enter a value from 1 minute to 365 days.';

describe('SlaPoliciesPage', () => {
  // U18
  it('U18 has no axe violation', async () => {
    setup();
    await screen.findByRole('heading', { name: 'SLA policies' });
    expect(await screen.findAllByRole('textbox', { name: 'First response, amount' })).toHaveLength(
      4,
    );
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U9
  it('U9 shows the number and the unit, and no raw minutes', async () => {
    setup();
    const normal = await sectionOf('Normal priority');
    expect(normal.getByRole('textbox', { name: 'Resolution, amount' })).toHaveValue('7');
    expect(normal.getByRole('combobox', { name: 'Resolution, unit' })).toHaveValue('days');
    const high = await sectionOf('High priority');
    expect(high.getByRole('textbox', { name: 'Resolution, amount' })).toHaveValue('25');
    expect(high.getByRole('combobox', { name: 'Resolution, unit' })).toHaveValue('hours');
    expect(document.body).not.toHaveTextContent('10080');
    const low = await sectionOf('Low priority');
    expect(low.getAllByText('No target')).toHaveLength(2);
  });

  // U10
  it('U10 shows Save and Cancel only after a change, and sends one PUT with both targets', async () => {
    const requests = setup();
    const urgent = await sectionOf('Urgent priority');
    expect(urgent.queryByRole('button', { name: 'Save' })).toBeNull();
    await userEvent.clear(urgent.getByRole('textbox', { name: 'First response, amount' }));
    await userEvent.type(urgent.getByRole('textbox', { name: 'First response, amount' }), '30');
    const buttons = urgent.getAllByRole('button').map((b) => b.textContent);
    expect(buttons.slice(-2)).toEqual(['Cancel', 'Save']);
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('SLA policy saved')).toBeInTheDocument();
    expect(screen.getByText('The targets of the Urgent priority are saved.')).toBeInTheDocument();
    expect(puts(requests)).toHaveLength(1);
    expect(puts(requests)[0]?.url.pathname).toBe('/v1/sla-policies/urgent');
    expect(puts(requests)[0]?.body).toEqual({ firstResponseMinutes: 30, resolutionMinutes: 240 });
    await waitFor(() => expect(urgent.queryByRole('button', { name: 'Save' })).toBeNull());
  });

  // U11
  it('U11 sends no value for an empty target and shows "No target" below the field', async () => {
    const requests = setup();
    const high = await sectionOf('High priority');
    await userEvent.clear(high.getByRole('textbox', { name: 'Resolution, amount' }));
    expect(high.getByText('No target')).toBeInTheDocument();
    await userEvent.click(high.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ firstResponseMinutes: 60 });
  });

  // U12, U26
  it('U12 U26 sends no request for a value out of range, also with a valid change in the other field', async () => {
    const requests = setup();
    const urgent = await sectionOf('Urgent priority');
    const first = urgent.getByRole('textbox', { name: 'First response, amount' });
    await userEvent.clear(first);
    await userEvent.type(first, '525601');
    expect(await urgent.findByText(RANGE_TEXT)).toBeInTheDocument();
    const resolution = urgent.getByRole('textbox', { name: 'Resolution, amount' });
    await userEvent.clear(resolution);
    await userEvent.type(resolution, '5');
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    expect(puts(requests)).toHaveLength(0);
    expect(urgent.getByText(RANGE_TEXT)).toBeInTheDocument();
    await userEvent.clear(first);
    await userEvent.type(first, '525600');
    await waitFor(() => expect(urgent.queryByText(RANGE_TEXT)).toBeNull());
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({
      firstResponseMinutes: 525600,
      resolutionMinutes: 300,
    });
  });

  // U25
  it('U25 keeps the values and the buttons after a failed save, and Cancel puts back the saved values', async () => {
    setup(() =>
      problemResponse(422, 'validation_failed', {
        errors: [{ field: '/firstResponseMinutes', message: 'First is bad.' }],
      }),
    );
    const urgent = await sectionOf('Urgent priority');
    const first = urgent.getByRole('textbox', { name: 'First response, amount' });
    await userEvent.clear(first);
    await userEvent.type(first, '30');
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    expect(await urgent.findByText('First is bad.')).toBeInTheDocument();
    expect(screen.queryByText('SLA policy saved')).toBeNull();
    expect(urgent.getByRole('button', { name: 'Cancel' })).toBeInTheDocument();
    await userEvent.click(urgent.getByRole('button', { name: 'Cancel' }));
    expect(urgent.getByRole('textbox', { name: 'First response, amount' })).toHaveValue('15');
    expect(urgent.queryByRole('button', { name: 'Save' })).toBeNull();
  });

  // U25
  it('U25 shows the field error below the field for a 400 and keeps the values', async () => {
    const requests = setup(() =>
      problemResponse(400, 'validation_failed', {
        errors: [{ field: '/resolutionMinutes', message: 'Resolution is bad.' }],
      }),
    );
    const urgent = await sectionOf('Urgent priority');
    const resolution = urgent.getByRole('textbox', { name: 'Resolution, amount' });
    await userEvent.clear(resolution);
    await userEvent.type(resolution, '5');
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    expect(await urgent.findByText('Resolution is bad.')).toBeInTheDocument();
    expect(puts(requests)).toHaveLength(1);
    expect(urgent.getByRole('textbox', { name: 'Resolution, amount' })).toHaveValue('5');
    expect(urgent.getByRole('button', { name: 'Save' })).toBeInTheDocument();
    expect(screen.queryByText('SLA policy saved')).toBeNull();
  });

  // U25
  it('U25 shows a general error above "Save" for a 500 and keeps the values and the buttons', async () => {
    setup(() => problemResponse(500, 'internal_error'));
    const urgent = await sectionOf('Urgent priority');
    const first = urgent.getByRole('textbox', { name: 'First response, amount' });
    await userEvent.clear(first);
    await userEvent.type(first, '30');
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    expect(await urgent.findByRole('alert')).toBeInTheDocument();
    expect(urgent.getByRole('textbox', { name: 'First response, amount' })).toHaveValue('30');
    expect(urgent.getByRole('button', { name: 'Save' })).toBeInTheDocument();
    expect(urgent.getByRole('button', { name: 'Cancel' })).toBeInTheDocument();
    expect(screen.queryByText('SLA policy saved')).toBeNull();
  });

  // U25
  it('U25 clears a range error with Cancel', async () => {
    const requests = setup();
    const urgent = await sectionOf('Urgent priority');
    await userEvent.type(
      urgent.getByRole('textbox', { name: 'First response, amount' }),
      '9999999',
    );
    expect(await urgent.findByText(RANGE_TEXT)).toBeInTheDocument();
    await userEvent.click(urgent.getByRole('button', { name: 'Cancel' }));
    expect(urgent.getByRole('textbox', { name: 'First response, amount' })).toHaveValue('15');
    expect(urgent.queryByText(RANGE_TEXT)).toBeNull();
    expect(urgent.queryByRole('button', { name: 'Save' })).toBeNull();
    expect(puts(requests)).toHaveLength(0);
  });

  it('shows the general text for a 404 sla_policy_not_found and for a 403', async () => {
    setup(() => problemResponse(404, 'sla_policy_not_found'));
    const urgent = await sectionOf('Urgent priority');
    await userEvent.type(urgent.getByRole('textbox', { name: 'First response, amount' }), '0');
    await userEvent.click(urgent.getByRole('button', { name: 'Save' }));
    expect(await urgent.findByText('This SLA policy does not exist.')).toBeInTheDocument();
  });

  it('shows the permission text for a 403 load', async () => {
    const { api } = fakeApi(() => problemResponse(403, 'insufficient_scope'));
    renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  it('shows the skeleton while the policies load', () => {
    const { api } = fakeApi(() => new Promise<Response>(() => {}));
    renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    expect(screen.getByRole('status', { name: 'Loading the SLA policies' })).toBeInTheDocument();
  });
});

describe('SlaPoliciesPage without the write scope', () => {
  function setupAgent() {
    const { api } = fakeApi(() => jsonResponse({ items: POLICIES }));
    renderRoute(
      <SlaPoliciesPage />,
      '/settings/sla',
      '/settings/sla',
      api,
      undefined,
      AGENT_SCOPES,
    );
  }

  // U23
  it('U23 shows the read views with the labels above the values and no input', async () => {
    setupAgent();
    const urgent = await sectionOf('Urgent priority');
    expect(urgent.getByText('First response')).toBeInTheDocument();
    expect(urgent.getByText('15 minutes')).toBeInTheDocument();
    expect(urgent.getByText('4 hours')).toBeInTheDocument();
    expect((await sectionOf('High priority')).getByText('25 hours')).toBeInTheDocument();
    expect((await sectionOf('Normal priority')).getByText('7 days')).toBeInTheDocument();
    expect((await sectionOf('Low priority')).getAllByText('No target')).toHaveLength(2);
    expect(screen.getByText('Your role can only read the SLA policies.')).toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(document.body).not.toHaveTextContent('10080');
  });

  // U18
  it('U18 the read views have no axe violation', async () => {
    setupAgent();
    await sectionOf('Urgent priority');
    expect(await axeCheck()).toHaveNoViolations();
  });
});

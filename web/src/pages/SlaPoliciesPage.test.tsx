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
  setViewportWidth,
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

/** Open the edit drawer of one priority and give its content (D12). */
async function openDrawer(priority: string) {
  await userEvent.click(await screen.findByRole('button', { name: `Edit the ${priority} policy` }));
  return within(await screen.findByRole('dialog'));
}

const RANGE_TEXT = 'Enter a value from 1 minute to 365 days.';

describe('SlaPoliciesPage', () => {
  // U13
  it('U13 shows a table of 4 rows with the columns, and the long text of each target', async () => {
    setViewportWidth(1200);
    setup();
    const table = within(await screen.findByRole('table', { name: 'SLA policies' }));
    expect(table.getAllByRole('columnheader').map((th) => th.textContent)).toEqual([
      'Priority',
      'First response',
      'Resolution',
      'Changed',
      'Actions',
    ]);
    expect(table.getAllByRole('row')).toHaveLength(5);
    expect(table.getByText('15 minutes')).toBeInTheDocument();
    expect(table.getAllByText('4 hours').length).toBeGreaterThan(0);
    expect(table.getByText('1 day 1 hour')).toBeInTheDocument();
    expect(table.getByText('7 days')).toBeInTheDocument();
    expect(table.getAllByText('No target')).toHaveLength(2);
    expect(document.body).not.toHaveTextContent('10080');
  });

  // U18
  it('U18 has no axe violation, also with the drawer open', async () => {
    setup();
    await screen.findByRole('heading', { name: 'SLA policies' });
    await screen.findByRole('table', { name: 'SLA policies' });
    expect(await axeCheck()).toHaveNoViolations();
    await openDrawer('Urgent');
    expect(await axeCheck()).toHaveNoViolations();
  });

  // U9
  it('U9 shows the number and the unit in the drawer, and no raw minutes', async () => {
    setup();
    const normal = await openDrawer('Normal');
    expect(normal.getByRole('textbox', { name: 'Resolution, amount' })).toHaveValue('7');
    expect(normal.getByRole('combobox', { name: 'Resolution, unit' })).toHaveValue('days');
    expect(screen.getByText('Edit the Normal policy')).toBeInTheDocument();
    expect(normal.getByText('An empty field means no target.')).toBeInTheDocument();
  });

  // U10
  it('U10 sends one PUT with both targets from "Save policy", and shows the new text', async () => {
    const requests = setup();
    const drawer = await openDrawer('Urgent');
    await userEvent.clear(drawer.getByRole('textbox', { name: 'First response, amount' }));
    await userEvent.type(drawer.getByRole('textbox', { name: 'First response, amount' }), '30');
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    expect(await screen.findByText('SLA policy saved')).toBeInTheDocument();
    expect(screen.getByText('The targets of the Urgent priority are saved.')).toBeInTheDocument();
    expect(puts(requests)).toHaveLength(1);
    expect(puts(requests)[0]?.url.pathname).toBe('/v1/sla-policies/urgent');
    expect(puts(requests)[0]?.body).toEqual({ firstResponseMinutes: 30, resolutionMinutes: 240 });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  // U11
  it('U11 sends no value for an empty target', async () => {
    const requests = setup();
    const drawer = await openDrawer('High');
    await userEvent.clear(drawer.getByRole('textbox', { name: 'Resolution, amount' }));
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({ firstResponseMinutes: 60 });
  });

  // U12, U26
  it('U12 U26 sends no request for a value out of range, also with a valid change in the other field', async () => {
    const requests = setup();
    const drawer = await openDrawer('Urgent');
    const first = drawer.getByRole('textbox', { name: 'First response, amount' });
    await userEvent.clear(first);
    await userEvent.type(first, '525601');
    expect(await drawer.findByText(RANGE_TEXT)).toBeInTheDocument();
    const resolution = drawer.getByRole('textbox', { name: 'Resolution, amount' });
    await userEvent.clear(resolution);
    await userEvent.type(resolution, '5');
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    expect(puts(requests)).toHaveLength(0);
    expect(drawer.getByText(RANGE_TEXT)).toBeInTheDocument();
    await userEvent.clear(first);
    await userEvent.type(first, '525600');
    await waitFor(() => expect(drawer.queryByText(RANGE_TEXT)).toBeNull());
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    await waitFor(() => expect(puts(requests)).toHaveLength(1));
    expect(puts(requests)[0]?.body).toEqual({
      firstResponseMinutes: 525600,
      resolutionMinutes: 300,
    });
  });

  // U23, D18
  it('U23 asks before the drawer closes with a change, and Stay on page keeps the value', async () => {
    setup();
    const drawer = await openDrawer('Urgent');
    await userEvent.type(drawer.getByRole('textbox', { name: 'First response, amount' }), '0');
    for (const close of [
      () => userEvent.click(drawer.getByRole('button', { name: 'Close' })),
      () => userEvent.click(drawer.getByRole('button', { name: 'Cancel' })),
      () => userEvent.keyboard('{Escape}'),
    ]) {
      await close();
      const modal = within(await screen.findByRole('dialog', { name: 'Unsaved changes' }));
      await userEvent.click(modal.getByRole('button', { name: 'Stay on page' }));
      await waitFor(() =>
        expect(screen.queryByRole('dialog', { name: 'Unsaved changes' })).toBeNull(),
      );
      expect(screen.getByRole('textbox', { name: 'First response, amount' })).toHaveValue('150');
    }
    await userEvent.click(drawer.getByRole('button', { name: 'Cancel' }));
    const modal = within(await screen.findByRole('dialog', { name: 'Unsaved changes' }));
    await userEvent.click(modal.getByRole('button', { name: 'Leave page' }));
    await waitFor(() =>
      expect(screen.queryByRole('textbox', { name: 'First response, amount' })).toBeNull(),
    );
    expect(screen.getByText('15 minutes')).toBeInTheDocument();
  });

  it('U23 closes the drawer at once with no change', async () => {
    setup();
    const drawer = await openDrawer('Urgent');
    await userEvent.click(drawer.getByRole('button', { name: 'Cancel' }));
    await waitFor(() =>
      expect(screen.queryByRole('textbox', { name: 'First response, amount' })).toBeNull(),
    );
    expect(screen.queryByRole('dialog', { name: 'Unsaved changes' })).toBeNull();
  });

  // U30
  it('U30 shows a ProblemAlert above the footer for a 500 and keeps the values', async () => {
    setup(() => problemResponse(500, 'internal_error'));
    const drawer = await openDrawer('Urgent');
    const first = drawer.getByRole('textbox', { name: 'First response, amount' });
    await userEvent.clear(first);
    await userEvent.type(first, '30');
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    expect(await drawer.findByText('Problem internal_error')).toBeInTheDocument();
    expect(drawer.getByRole('textbox', { name: 'First response, amount' })).toHaveValue('30');
    expect(screen.queryByText('SLA policy saved')).toBeNull();
    expect(drawer.getByRole('textbox', { name: 'First response, amount' })).not.toHaveAttribute(
      'aria-invalid',
      'true',
    );
  });

  // U25
  it('U25 shows the field error below the field for a 400 and keeps the values', async () => {
    const requests = setup(() =>
      problemResponse(400, 'validation_failed', {
        errors: [{ field: '/resolutionMinutes', message: 'Resolution is bad.' }],
      }),
    );
    const drawer = await openDrawer('Urgent');
    const resolution = drawer.getByRole('textbox', { name: 'Resolution, amount' });
    await userEvent.clear(resolution);
    await userEvent.type(resolution, '5');
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    expect(await drawer.findByText('Resolution is bad.')).toBeInTheDocument();
    expect(puts(requests)).toHaveLength(1);
    expect(drawer.getByRole('textbox', { name: 'Resolution, amount' })).toHaveValue('5');
    expect(screen.queryByText('SLA policy saved')).toBeNull();
  });

  it('shows the general text for a 404 sla_policy_not_found', async () => {
    setup(() => problemResponse(404, 'sla_policy_not_found'));
    const drawer = await openDrawer('Urgent');
    await userEvent.type(drawer.getByRole('textbox', { name: 'First response, amount' }), '0');
    await userEvent.click(drawer.getByRole('button', { name: 'Save policy' }));
    expect(await drawer.findByText('This SLA policy does not exist.')).toBeInTheDocument();
  });

  it('shows the permission text for a 403 load', async () => {
    const { api } = fakeApi(() => problemResponse(403, 'insufficient_scope'));
    renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    expect(
      await screen.findByText('You do not have permission to see this page.'),
    ).toBeInTheDocument();
  });

  it('U29 shows the skeleton with the column header row while the policies load', () => {
    const { api } = fakeApi(() => new Promise<Response>(() => {}));
    renderRoute(<SlaPoliciesPage />, '/settings/sla', '/settings/sla', api);
    const status = screen.getByRole('status', { name: 'Loading the SLA policies' });
    expect(within(status).getAllByRole('columnheader', { hidden: true }).length).toBeGreaterThan(0);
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

  // U14
  it('U14 shows the read table with no edit button and no input', async () => {
    setupAgent();
    const table = within(await screen.findByRole('table', { name: 'SLA policies' }));
    expect(table.getByText('15 minutes')).toBeInTheDocument();
    expect(table.getByText('7 days')).toBeInTheDocument();
    expect(screen.getByText('Your role can only read the SLA policies.')).toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Edit the / })).not.toBeInTheDocument();
  });

  // U18
  it('U18 the read table has no axe violation', async () => {
    setupAgent();
    await screen.findByRole('table', { name: 'SLA policies' });
    expect(await axeCheck()).toHaveNoViolations();
  });
});

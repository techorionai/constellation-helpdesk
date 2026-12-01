import { describe, expect, it, vi } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'vitest-axe';
import { renderWithTheme } from './test/render';

// The App needs a login service, so the test replaces it. The test of the error page does not
// reach it.
vi.mock('./App', () => ({ App: () => <p>The app</p> }));

import { Root } from './Root';

describe('Root', () => {
  // U17
  it('U17 shows an error page with a retry, and a click sends the request again', async () => {
    const load = vi
      .fn()
      .mockRejectedValueOnce(new Error('down'))
      .mockResolvedValueOnce({ issuer: 'https://id.example.com', clientId: 'helpdesk-ui' });
    renderWithTheme(<Root load={load} />);
    expect(
      await screen.findByRole('heading', { name: 'The app cannot start' }),
    ).toBeInTheDocument();
    expect(load).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('The app')).toBeInTheDocument();
    expect(load).toHaveBeenCalledTimes(2);
  });

  // U22
  it('U22 the error page has no axe violation', async () => {
    const load = vi.fn().mockRejectedValue(new Error('down'));
    const { container } = renderWithTheme(<Root load={load} />);
    await screen.findByRole('heading', { name: 'The app cannot start' });
    expect(await axe(container)).toHaveNoViolations();
  });
});

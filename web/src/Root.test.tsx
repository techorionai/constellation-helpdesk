import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'vitest-axe';
import { renderApp } from './test/render';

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
    renderApp(<Root load={load} />);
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
    const { container } = renderApp(<Root load={load} />);
    await screen.findByRole('heading', { name: 'The app cannot start' });
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe('Root titles', () => {
  // 45-U7
  it('45-U7 sets the title for the loading state, the error page, and a retry', async () => {
    let resolve: (c: { issuer: string; clientId: string }) => void = () => {};
    const load = vi
      .fn()
      .mockRejectedValueOnce(new Error('down'))
      .mockImplementationOnce(() => new Promise((r) => (resolve = r)));
    document.title = 'Tickets - Helpdesk';
    renderApp(<Root load={load} />);
    expect(document.title).toBe('Helpdesk');
    await screen.findByRole('heading', { name: 'The app cannot start' });
    expect(document.title).toBe('The app cannot start - Helpdesk');
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(document.title).toBe('Helpdesk'));
    // 45-U11: the app shows after the load, and the title stays "Helpdesk".
    resolve({ issuer: 'https://id.example.com', clientId: 'helpdesk-ui' });
    expect(await screen.findByText('The app')).toBeInTheDocument();
    expect(document.title).toBe('Helpdesk');
  });
});

describe('Root at /support', () => {
  // R9
  it('R9 shows the public form at /support/ with a trailing slash', async () => {
    vi.stubGlobal('fetch', async () => new Response('{}', { status: 404 }));
    window.history.pushState({}, '', '/support/');
    try {
      const load = vi.fn().mockRejectedValue(new Error('down'));
      renderApp(<Root load={load} />);
      expect(await screen.findByRole('heading', { name: 'Contact support' })).toBeInTheDocument();
      // 45-U7
      expect(document.title).toBe('Contact support - Helpdesk');
      expect(load).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
      window.history.pushState({}, '', '/');
    }
  });

  // U2
  it('U2 shows the public form with no config, no login, and no Authorization header', async () => {
    const seen: Request[] = [];
    vi.stubGlobal('fetch', async (input: Request) => {
      seen.push(input);
      return new Response(
        JSON.stringify({
          algorithm: 'SHA-256',
          challenge: 'a'.repeat(64),
          maxnumber: 10,
          salt: 'x?expires=4102444800',
          signature: 'b'.repeat(64),
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      );
    });
    window.history.pushState({}, '', '/support');
    try {
      const load = vi.fn().mockRejectedValue(new Error('down'));
      renderApp(<Root load={load} />);
      expect(await screen.findByRole('button', { name: 'Send request' })).toBeInTheDocument();
      expect(screen.getByRole('heading', { name: 'Contact support' })).toBeInTheDocument();
      expect(load).not.toHaveBeenCalled();
      expect(screen.queryByText('The app cannot start')).not.toBeInTheDocument();
      expect(screen.queryByText('The app')).not.toBeInTheDocument();
      expect(seen.length).toBeGreaterThan(0);
      for (const request of seen) {
        expect(request.headers.get('authorization')).toBeNull();
        expect(new URL(request.url).pathname).toBe('/v1/public/web-form/challenges');
      }
    } finally {
      vi.unstubAllGlobals();
      window.history.pushState({}, '', '/');
    }
  });
});

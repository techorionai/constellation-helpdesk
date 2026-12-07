import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NO_ROLE_TEXT } from '../components/messages';
import { axeCheck, renderApp } from '../test/render';

const kit = vi.hoisted(() => ({ login: vi.fn() }));
vi.mock('@techorionai/constellation-ui-kit', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@techorionai/constellation-ui-kit')>();
  return { ...actual, useAuth: () => ({ ...actual.useAuth(), login: kit.login }) };
});

import { NoRolePage } from './NoRolePage';

const DESCRIPTION = 'The user has no permission for the requested scope.';

function renderPage() {
  return renderApp(<NoRolePage issuer="http://localhost:8080/" description={DESCRIPTION} />);
}

describe('NoRolePage', () => {
  // U1
  it('U1 shows one h1, one main landmark, the text, and the details', () => {
    renderPage();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(screen.getByRole('heading', { level: 1, name: 'No help desk role' })).toBeVisible();
    expect(screen.getAllByRole('main')).toHaveLength(1);
    expect(screen.getByText(NO_ROLE_TEXT)).toBeVisible();
    expect(screen.getByText(`Details: ${DESCRIPTION}`)).toBeVisible();
    expect(document.body.textContent).not.toContain('invalid_scope');
  });

  // U2
  it('U2 has the account link in the same tab and no external link', () => {
    renderPage();
    const account = screen.getByRole('link', { name: 'See your account' });
    expect(account).toHaveAttribute('href', 'http://localhost:8080/login/done');
    expect(account).not.toHaveAttribute('target');
    expect(account).not.toHaveAttribute('rel');
    expect(screen.getByText(/section "Sign in" of the user guide/)).toBeVisible();
    for (const link of screen.getAllByRole('link')) {
      expect(link.getAttribute('href')).not.toMatch(/^https?:\/\/(?!localhost)/);
    }
  });

  // U3
  it('U3 calls login with /tickets on Try again', async () => {
    renderPage();
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(kit.login).toHaveBeenCalledWith('/tickets');
  });

  // U4
  it('U4 sets the document title and the focus', async () => {
    renderPage();
    expect(document.title).toBe('No help desk role - Helpdesk');
    await waitFor(() => expect(screen.getByRole('heading', { level: 1 })).toHaveFocus());
  });

  // U5
  it('U5 has no axe violation', async () => {
    const { container } = renderPage();
    expect(await axeCheck(container)).toHaveNoViolations();
  });
});

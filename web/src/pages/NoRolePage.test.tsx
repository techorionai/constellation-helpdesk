import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NO_ROLE_TEXT } from '../components/messages';
import { USER_GUIDE_SIGN_IN_URL } from '../lib/docs';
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
  it('U2 has the user guide link and the account link', () => {
    renderPage();
    const guide = screen.getByRole('link', { name: 'Read the user guide' });
    const account = screen.getByRole('link', { name: 'See your account' });
    expect(guide).toHaveAttribute('href', USER_GUIDE_SIGN_IN_URL);
    expect(account).toHaveAttribute('href', 'http://localhost:8080/login/done');
    for (const link of [guide, account]) {
      expect(link).toHaveAttribute('target', '_blank');
      expect(link).toHaveAttribute('rel', 'noopener noreferrer');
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

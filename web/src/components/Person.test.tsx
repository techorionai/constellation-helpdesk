import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { OTHER_ID, USER_ID, UUID_USER, renderApp } from '../test/render';
import { Person, principalName } from './Person';

describe('Person', () => {
  // 47-U38
  it('47-U38 shows the name of the current user in a PersonLabel and not in a Badge', () => {
    renderApp(<Person id={USER_ID} type="user" />, { user: UUID_USER });
    expect(screen.getByText('Ada Agent')).toBeInTheDocument();
    expect(document.querySelector('.mantine-Badge-root')).toBeNull();
    expect(document.querySelector('.mantine-Avatar-root')).not.toBeNull();
  });

  // 47-U38
  it('47-U38 shows "User 1a2b3c4d" and the full ID in a tooltip for another ID', async () => {
    renderApp(<Person id={OTHER_ID} type="user" />, { user: UUID_USER });
    const text = screen.getByText(`User ${OTHER_ID.slice(0, 8)}`);
    expect(document.querySelector('.mantine-Badge-root')).toBeNull();
    await userEvent.hover(text);
    expect(await screen.findByText(OTHER_ID)).toBeInTheDocument();
  });

  it('shows the type "Agent" and a suffix', () => {
    renderApp(<Person id={OTHER_ID} type="agent" suffix="(not a member)" />, { user: UUID_USER });
    expect(screen.getByText(`Agent ${OTHER_ID.slice(0, 8)} (not a member)`)).toBeInTheDocument();
  });

  it('gives an unknown type as user, and the option text of a select', () => {
    expect(principalName(OTHER_ID, 'robot', UUID_USER)).toBe(`User ${OTHER_ID.slice(0, 8)}`);
    expect(principalName(USER_ID, 'user', UUID_USER)).toBe('Ada Agent (you)');
  });
});

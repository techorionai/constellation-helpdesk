import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import { renderWithTheme } from '../test/render';
import { AuthorTypeBadge } from './AuthorTypeBadge';

describe('AuthorTypeBadge', () => {
  // U7
  it.each([
    ['agent', undefined, 'Agent'],
    ['user', undefined, 'Person'],
    ['service', undefined, 'Service'],
    ['workflow', undefined, 'Workflow'],
    ['agent', 'agent-sub', 'Agent for a person'],
  ])('U7 shows the badge for %s with actId %s', (authorType, actId, label) => {
    renderWithTheme(<AuthorTypeBadge authorType={authorType} actId={actId} />);
    expect(screen.getByText(label as string)).toBeInTheDocument();
  });

  // U7
  it('U7 shows no badge for an unknown value, for no value, or for a key of Object', () => {
    const { container } = renderWithTheme(
      <>
        <AuthorTypeBadge authorType="robot" />
        <AuthorTypeBadge authorType={undefined} />
        <AuthorTypeBadge authorType="constructor" />
      </>,
    );
    expect(container.querySelector('.mantine-Badge-root')).toBeNull();
  });
});

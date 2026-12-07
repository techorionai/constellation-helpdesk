import { describe, expect, it } from 'vitest';
import { renderHook } from '@testing-library/react';
import { usePageTitle } from './pageTitle';

describe('usePageTitle', () => {
  // 45-U1
  it('45-U1 sets the title and keeps it when the page is null', () => {
    const { rerender } = renderHook(({ page }: { page: string | null }) => usePageTitle(page), {
      initialProps: { page: 'Tickets' as string | null },
    });
    expect(document.title).toBe('Tickets - Helpdesk');
    rerender({ page: null });
    expect(document.title).toBe('Tickets - Helpdesk');
  });
});

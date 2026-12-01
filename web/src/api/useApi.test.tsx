import { describe, expect, it, vi } from 'vitest';
import { act, render, screen } from '@testing-library/react';
import { useApi } from './useApi';
import type { Result } from './client';

function Probe({
  id,
  load,
}: {
  id: string;
  load: (signal: AbortSignal) => Promise<Result<string>>;
}) {
  const { state } = useApi(id, load);
  return <p>{state.kind === 'ready' ? `data:${state.data}` : state.kind}</p>;
}

describe('useApi', () => {
  // U23
  it('U23 aborts the old request when the key changes and shows no old data', async () => {
    const signals: AbortSignal[] = [];
    const resolvers: ((r: Result<string>) => void)[] = [];
    const load = (signal: AbortSignal) => {
      signals.push(signal);
      return new Promise<Result<string>>((resolve) => resolvers.push(resolve));
    };
    const errors = vi.spyOn(console, 'error').mockImplementation(() => {});
    const { rerender, unmount } = render(<Probe id="a" load={load} />);
    expect(screen.getByText('loading')).toBeInTheDocument();
    rerender(<Probe id="b" load={load} />);
    expect(signals[0]?.aborted).toBe(true);
    expect(signals[1]?.aborted).toBe(false);
    await act(async () => resolvers[0]?.({ ok: true, data: 'old' }));
    expect(screen.queryByText('data:old')).not.toBeInTheDocument();
    await act(async () => resolvers[1]?.({ ok: true, data: 'new' }));
    expect(screen.getByText('data:new')).toBeInTheDocument();
    unmount();
    expect(signals[1]?.aborted).toBe(true);
    expect(errors).not.toHaveBeenCalled();
    errors.mockRestore();
  });
});

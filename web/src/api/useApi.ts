import { useCallback, useEffect, useEffectEvent, useState } from 'react';
import type { Problem } from '@techorionai/constellation-ui-kit';
import type { Result } from './client';

export type LoadState<T> =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'error'; problem: Problem }
  | { kind: 'ready'; data: T };

/**
 * Load data with one request. Give a `key` that names the request, for example the route
 * parameters. A new key starts a new request and aborts the old request. A `null` key sends no
 * request. The state never shows the data of an old key.
 */
export function useApi<T>(
  key: string | null,
  load: (signal: AbortSignal) => Promise<Result<T>>,
): { state: LoadState<T>; setData: (data: T) => void; reload: () => void } {
  const [attempt, setAttempt] = useState(0);
  const [loaded, setLoaded] = useState<{ id: string; state: LoadState<T> } | null>(null);
  const id = key === null ? null : `${key}#${attempt}`;
  const run = useEffectEvent(load);

  useEffect(() => {
    if (id === null) return;
    const controller = new AbortController();
    void run(controller.signal).then((result) => {
      if (controller.signal.aborted) return;
      setLoaded({
        id,
        state: result.ok
          ? { kind: 'ready', data: result.data }
          : { kind: 'error', problem: result.problem },
      });
    });
    return () => controller.abort();
  }, [id]);

  const state: LoadState<T> =
    id === null
      ? { kind: 'idle' }
      : loaded && loaded.id === id
        ? loaded.state
        : { kind: 'loading' };
  const setData = useCallback(
    (data: T) => {
      if (id !== null) setLoaded({ id, state: { kind: 'ready', data } });
    },
    [id],
  );
  const reload = useCallback(() => setAttempt((n) => n + 1), []);
  return { state, setData, reload };
}

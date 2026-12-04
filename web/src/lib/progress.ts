import { useEffect } from 'react';
import { useIsFetching, type Query } from '@tanstack/react-query';
import { nprogress } from '@mantine/nprogress';

/**
 * True for the first load of a query: the query has no data yet. A query with
 * `meta: { progress: false }` does not count, for example a Spotlight search (D14). A query that
 * shows placeholder data does not count, for example a list page change with `keepPreviousData`:
 * the old rows stay on screen (D14).
 */
export function isFirstLoad(query: Query): boolean {
  return (
    query.state.status === 'pending' &&
    query.meta?.['progress'] !== false &&
    !query.observers.some((observer) => observer.getCurrentResult().isPlaceholderData)
  );
}

/**
 * Drive the navigation progress bar of the kit `AppLayout` (D14). The bar starts when the first
 * load of a query starts, and completes when no first load runs. A background refetch has data,
 * so it does not start the bar.
 */
export function useFetchProgress() {
  const count = useIsFetching({ predicate: isFirstLoad });
  const active = count > 0;
  useEffect(() => {
    if (!active) return;
    nprogress.start();
    return () => nprogress.complete();
  }, [active]);
}

import { QueryClient } from '@tanstack/react-query';
import type { Problem } from '@techorionai/constellation-ui-kit';

declare module '@tanstack/react-query' {
  interface Register {
    // `unwrap` throws a Problem. The hooks give it as the error.
    defaultError: Problem;
  }
}

/** A query retries one time. It never retries a 4xx response (guideline section 8.2). */
export function retryQuery(failureCount: number, error: Problem): boolean {
  if (error.status >= 400 && error.status < 500) return false;
  return failureCount < 1;
}

/** Make the query client of the app with the defaults of guideline section 8.2 (D7). */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: { staleTime: 30_000, refetchOnWindowFocus: true, retry: retryQuery },
      mutations: { retry: 0 },
    },
  });
}

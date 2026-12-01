import createClient from 'openapi-fetch';
import { isProblem, type Problem } from '@techorionai/constellation-ui-kit';
import type { paths } from './schema';

export type Api = ReturnType<typeof createApi>;

/**
 * Make the typed API client. Give the `fetch` of createAuthFetch. The base URL is the origin of the
 * page, because the service serves the UI and the API on the same origin.
 */
export function createApi(fetchFn: typeof fetch, baseUrl: string = window.location.origin) {
  return createClient<paths>({ baseUrl, fetch: fetchFn });
}

/** Make a Problem from the error body of a response. */
export function toProblem(error: unknown, response: Response): Problem {
  if (isProblem(error)) return error;
  return {
    type: 'about:blank',
    title: 'Request failed',
    status: response.status,
    code: 'request_failed',
  };
}

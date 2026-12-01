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

/** The Problem for a request that did not get a response. */
export const FAILED_PROBLEM: Problem = {
  type: 'about:blank',
  title: 'Request failed',
  status: 0,
  code: 'request_failed',
};

/** The result of one API call: the data, or a Problem. */
export type Result<T> = { ok: true; data: T } | { ok: false; problem: Problem };

/** Wait for an openapi-fetch call and make a Result. A network error gives FAILED_PROBLEM. */
export async function settle<T>(
  call: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<Result<T>> {
  try {
    const { data, error, response } = await call;
    if (data !== undefined && response.ok) return { ok: true, data };
    return { ok: false, problem: toProblem(error, response) };
  } catch {
    return { ok: false, problem: FAILED_PROBLEM };
  }
}

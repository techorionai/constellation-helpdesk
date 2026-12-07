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

/**
 * Wait for an openapi-fetch call and give the data. It throws the Problem of a response that is
 * not a success. A network error throws FAILED_PROBLEM (D7).
 */
export async function unwrap<T>(
  call: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let result: { data?: T; error?: unknown; response: Response };
  try {
    result = await call;
  } catch {
    throw FAILED_PROBLEM;
  }
  const { data, error, response } = result;
  if (data !== undefined && response.ok) return data;
  throw toProblem(error, response);
}

/**
 * Wait for an openapi-fetch call with a 204 response. It gives nothing. It throws the Problem of a
 * response that is not a success. A network error throws FAILED_PROBLEM.
 */
export async function unwrapEmpty(
  call: Promise<{ data?: unknown; error?: unknown; response: Response }>,
): Promise<void> {
  let result: { error?: unknown; response: Response };
  try {
    result = await call;
  } catch {
    throw FAILED_PROBLEM;
  }
  if (result.response.ok) return;
  throw toProblem(result.error, result.response);
}

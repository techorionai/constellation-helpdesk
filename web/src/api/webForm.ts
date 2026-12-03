import { isProblem, type Problem } from '@techorionai/constellation-ui-kit';
import { FAILED_PROBLEM, type Api } from './client';
import { problemToForm, type FormErrors } from './problemToForm';
import type { components } from './schema';

export type WebFormChallenge = components['schemas']['WebFormChallenge'];

export const SUCCESS_TEXT = 'We received your request. We will reply by email.';
export const NOT_AVAILABLE_TEXT = 'The request form is not available.';
export const NOT_AVAILABLE_LATER_TEXT = 'The request form is not available. Try again later.';
export const RATE_LIMITED_TEXT = 'Too many requests. Try again later.';
export const CHECK_FAILED_TEXT = 'The check failed. Try again.';
export const TOO_LONG_TEXT = 'The text is too long.';
export const SERVICE_DOWN_TEXT = 'The service is not available. Try again later.';

/** The only algorithm that the page can compute (D2). */
export const ALGORITHM = 'SHA-256';

/** The challenge is old when it has less than this time left. The unit is seconds. */
const EXPIRY_MARGIN_SECONDS = 5;

/** The proof of a solved challenge: the base64 of the JSON of the 5 fields (contract D3). */
export function makeProof(challenge: WebFormChallenge, number: number): string {
  return btoa(
    JSON.stringify({
      algorithm: challenge.algorithm,
      challenge: challenge.challenge,
      number,
      salt: challenge.salt,
      signature: challenge.signature,
    }),
  );
}

/** True if the `expires` value in the salt is in the past. A salt with no value is not expired. */
export function isExpired(challenge: WebFormChallenge, nowMs: number = Date.now()): boolean {
  const match = /[?&]expires=(\d+)/.exec(challenge.salt);
  if (match === null) return false;
  return Number(match[1]) - EXPIRY_MARGIN_SECONDS <= nowMs / 1000;
}

/** True if the browser can compute SHA-256 (a secure context). */
export function canDigest(): boolean {
  return typeof crypto !== 'undefined' && crypto.subtle !== undefined;
}

/** The result of a call of a public operation. */
export type PublicResult<T> = { ok: true; data: T } | { ok: false; problem: Problem };

function problemOf(error: unknown, response: Response): Problem {
  if (isProblem(error)) return error;
  return { type: 'about:blank', title: 'Request failed', status: response.status, code: '' };
}

/** Ask for a new challenge. */
export async function fetchChallenge(api: Api): Promise<PublicResult<WebFormChallenge>> {
  try {
    const { data, error, response } = await api.POST('/v1/public/web-form/challenges');
    if (data !== undefined && response.ok) return { ok: true, data };
    return { ok: false, problem: problemOf(error, response) };
  } catch {
    return { ok: false, problem: FAILED_PROBLEM };
  }
}

export interface SubmitFields {
  name: string;
  email: string;
  subject: string;
  text: string;
  website: string;
}

/**
 * Send the form. The 202 has no body (D4), so the result comes from the status and not from
 * `settle()`.
 */
export async function submitForm(
  api: Api,
  fields: SubmitFields,
  proof: string,
): Promise<PublicResult<null>> {
  try {
    const { error, response } = await api.POST('/v1/public/web-form/submissions', {
      body: { ...fields, proof },
    });
    if (response.status === 202) return { ok: true, data: null };
    return { ok: false, problem: problemOf(error, response) };
  } catch {
    return { ok: false, problem: FAILED_PROBLEM };
  }
}

export const FORM_FIELDS = ['name', 'email', 'subject', 'text'];

/** The texts for an error of an operation (D5). `invalid_proof` is not here. The page handles it. */
export function errorToForm(problem: Problem): FormErrors {
  if (problem.status === 404) return { fields: {}, text: NOT_AVAILABLE_TEXT };
  if (problem.status === 429) return { fields: {}, text: RATE_LIMITED_TEXT };
  if (problem.status === 413) return { fields: {}, text: TOO_LONG_TEXT };
  if (problem.status === 422 && problem.code === 'validation_failed') {
    const errors = problemToForm(problem, { fields: FORM_FIELDS });
    // A field that the visitor cannot see (`/proof`, `/website`) goes to the general text.
    if (Object.keys(errors.fields).length === 0 && errors.text === undefined) {
      return { fields: {}, text: CHECK_FAILED_TEXT };
    }
    return { fields: errors.fields, ...(errors.text !== undefined ? { text: errors.text } : {}) };
  }
  if (problem.status === 422) return { fields: {}, text: CHECK_FAILED_TEXT };
  return { fields: {}, text: SERVICE_DOWN_TEXT };
}

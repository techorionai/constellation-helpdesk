import { LOOKUP_EMAIL_TEXT, problemToForm } from './problemToForm';
import { unwrap, type Api } from './client';
import type { components } from './schema';
import { isProblem, type Problem } from '@techorionai/constellation-ui-kit';
import { isPlainEmail } from '../lib/ids';

type Customer = components['schemas']['Customer'];

export const NOT_FOUND_EMAIL_TEXT = 'No customer has this email address.';

/**
 * Find a customer by exact email. It sends no request for a value that is not a plain address.
 * A Problem for which `rethrow` gives true is thrown. Each other Problem gives an error text.
 * The `signal` cancels the request.
 */
export async function lookupCustomer(
  api: Api,
  email: string,
  rethrow: (problem: Problem) => boolean = () => false,
  signal?: AbortSignal,
): Promise<{ customer: Customer } | { error: string }> {
  if (!isPlainEmail(email)) return { error: LOOKUP_EMAIL_TEXT };
  try {
    return {
      customer: await unwrap(api.POST('/v1/customers:lookup', { body: { email }, signal })),
    };
  } catch (problem) {
    if (!isProblem(problem) || rethrow(problem)) throw problem;
    if (problem.code === 'customer_not_found') return { error: NOT_FOUND_EMAIL_TEXT };
    const form = problemToForm(problem, { fields: ['email'], lookup: true });
    return { error: form.fields['email'] ?? form.text ?? problem.title };
  }
}

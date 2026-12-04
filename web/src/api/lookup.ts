import { LOOKUP_EMAIL_TEXT, problemToForm } from './problemToForm';
import { unwrap, type Api } from './client';
import type { components } from './schema';
import { isProblem } from '@techorionai/constellation-ui-kit';
import { isPlainEmail } from '../lib/ids';

type Customer = components['schemas']['Customer'];

export const NOT_FOUND_EMAIL_TEXT = 'No customer has this email address.';

/** Find a customer by exact email. It sends no request for a value that is not a plain address. */
export async function lookupCustomer(
  api: Api,
  email: string,
): Promise<{ customer: Customer } | { error: string }> {
  if (!isPlainEmail(email)) return { error: LOOKUP_EMAIL_TEXT };
  try {
    return { customer: await unwrap(api.POST('/v1/customers:lookup', { body: { email } })) };
  } catch (problem) {
    if (!isProblem(problem)) throw problem;
    if (problem.code === 'customer_not_found') return { error: NOT_FOUND_EMAIL_TEXT };
    const form = problemToForm(problem, { fields: ['email'], lookup: true });
    return { error: form.fields['email'] ?? form.text ?? problem.title };
  }
}

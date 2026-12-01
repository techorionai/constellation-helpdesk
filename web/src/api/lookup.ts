import { LOOKUP_EMAIL_TEXT, problemToForm } from './problemToForm';
import { settle, type Api } from './client';
import type { components } from './schema';
import { isPlainEmail } from '../forms/validate';

export type Customer = components['schemas']['Customer'];

export const NOT_FOUND_EMAIL_TEXT = 'No customer has this email address.';

/** Find a customer by exact email. It sends no request for a value that is not a plain address. */
export async function lookupCustomer(
  api: Api,
  email: string,
  signal?: AbortSignal,
): Promise<{ customer: Customer } | { error: string }> {
  if (!isPlainEmail(email)) return { error: LOOKUP_EMAIL_TEXT };
  const result = await settle(api.POST('/v1/customers:lookup', { body: { email }, signal }));
  if (result.ok) return { customer: result.data };
  if (result.problem.code === 'customer_not_found') return { error: NOT_FOUND_EMAIL_TEXT };
  const form = problemToForm(result.problem, { fields: ['email'], lookup: true });
  return { error: form.fields['email'] ?? form.text ?? result.problem.title };
}

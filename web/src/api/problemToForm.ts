import type { Problem } from '@techorionai/constellation-ui-kit';

export const FORBIDDEN_TEXT = 'Your role does not permit this action.';
export const EMAIL_TAKEN_TEXT = 'Another customer has this email address.';
export const CUSTOMER_UNKNOWN_TEXT = 'This customer does not exist.';
export const TICKET_CLOSED_TEXT = 'This ticket is closed.';
export const REPLY_IN_PROGRESS_TEXT = 'The reply is in progress. Try again.';
export const SLA_POLICY_UNKNOWN_TEXT = 'This SLA policy does not exist.';
export const LOOKUP_EMAIL_TEXT = 'Enter a valid email address.';

/** The errors of a form. `fields` has the text for each field. */
export interface FormErrors {
  fields: Record<string, string>;
  /** A general text for the form. */
  text?: string;
  /** A Problem that has no better place. The form shows it with ProblemAlert. */
  problem?: Problem;
}

export interface ProblemToFormOptions {
  /** The names of the fields of the form. A pointer `/<name>` goes to the field `<name>`. */
  fields: string[];
  /** The request is a customer lookup. A 400 `invalid_request` is an error of the email field. */
  lookup?: boolean;
}

/** Map a Problem of the API to the errors of a form. */
export function problemToForm(problem: Problem, options: ProblemToFormOptions): FormErrors {
  const result: FormErrors = { fields: {} };
  switch (problem.code) {
    case 'validation_failed': {
      for (const error of problem.errors ?? []) {
        const name = error.field.replace(/^\//, '');
        if (options.fields.includes(name)) {
          result.fields[name] ??= error.message;
        } else {
          result.text ??= error.message;
        }
      }
      if (Object.keys(result.fields).length === 0 && result.text === undefined) {
        result.problem = problem;
      }
      return result;
    }
    case 'customer_email_taken':
      result.fields['email'] = EMAIL_TAKEN_TEXT;
      return result;
    case 'customer_unknown':
      result.fields['customerId'] = CUSTOMER_UNKNOWN_TEXT;
      return result;
    case 'sla_policy_not_found':
      result.text = SLA_POLICY_UNKNOWN_TEXT;
      return result;
    case 'ticket_closed':
      result.text = TICKET_CLOSED_TEXT;
      return result;
    case 'idempotency_request_in_progress':
      result.text = REPLY_IN_PROGRESS_TEXT;
      return result;
    case 'idempotency_key_reused':
      // The form makes a new key. It shows the Problem with its title.
      result.problem = problem;
      return result;
    case 'insufficient_scope':
      result.text = FORBIDDEN_TEXT;
      return result;
    case 'invalid_request':
      if (options.lookup) {
        result.fields['email'] = LOOKUP_EMAIL_TEXT;
        return result;
      }
      result.problem = problem;
      return result;
    default:
      result.problem = problem;
      return result;
  }
}

/** True if a Problem means that the page does not exist. */
export function isNotFound(problem: Problem): boolean {
  return problem.code === 'ticket_not_found' || problem.code === 'customer_not_found';
}

/** The part of a Mantine form that `applyProblem` uses. */
export interface ErrorTarget {
  setErrors: (errors: Record<string, string>) => void;
}

/**
 * Put the field errors of a Problem on the form, and give the errors for `FormMessage` (D5). The
 * field errors replace the old errors of the form.
 */
export function applyProblem(
  form: ErrorTarget,
  problem: Problem,
  options: ProblemToFormOptions,
): FormErrors {
  const errors = problemToForm(problem, options);
  form.setErrors(errors.fields);
  return errors;
}

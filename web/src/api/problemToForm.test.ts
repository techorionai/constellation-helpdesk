import { describe, expect, it } from 'vitest';
import type { Problem } from '@techorionai/constellation-ui-kit';
import { vi } from 'vitest';
import { applyProblem, problemToForm } from './problemToForm';

function problem(code: string, status: number, errors?: Problem['errors']): Problem {
  return { type: 'about:blank', title: 'T', status, code, errors };
}

const options = { fields: ['subject', 'description', 'email', 'customerId'] };

describe('problemToForm', () => {
  // U1
  it('U1 maps validation_failed pointers to the fields', () => {
    const result = problemToForm(
      problem('validation_failed', 422, [
        { field: '/subject', code: 'required', message: 'Subject is bad.' },
        { field: '/description', code: 'too_long', message: 'Description is bad.' },
      ]),
      options,
    );
    expect(result.fields).toEqual({
      subject: 'Subject is bad.',
      description: 'Description is bad.',
    });
    expect(result.text).toBeUndefined();
  });

  // U2
  it('U2 puts a pointer with no field in the general error', () => {
    const result = problemToForm(
      problem('validation_failed', 422, [{ field: '/other', code: 'x', message: 'Other is bad.' }]),
      options,
    );
    expect(result.fields).toEqual({});
    expect(result.text).toBe('Other is bad.');
  });

  // U3
  it('U3 maps customer_email_taken, customer_unknown, and insufficient_scope', () => {
    expect(problemToForm(problem('customer_email_taken', 409), options).fields['email']).toBe(
      'Another customer has this email address.',
    );
    expect(problemToForm(problem('customer_unknown', 422), options).fields['customerId']).toBe(
      'This customer does not exist.',
    );
    expect(problemToForm(problem('insufficient_scope', 403), options).text).toBe(
      'Your role does not permit this action.',
    );
  });

  it('maps invalid_request of a lookup to the email field and keeps other codes as a Problem', () => {
    expect(
      problemToForm(problem('invalid_request', 400), { ...options, lookup: true }).fields['email'],
    ).toBe('Enter a valid email address.');
    expect(problemToForm(problem('internal_error', 500), options).problem?.code).toBe(
      'internal_error',
    );
  });
});

describe('applyProblem', () => {
  it('puts the field errors on the form and gives the general text', () => {
    const form = { setErrors: vi.fn() };
    const result = applyProblem(
      form,
      problem('validation_failed', 422, [
        { field: '/subject', code: 'x', message: 'Subject is bad.' },
        { field: '/other', code: 'x', message: 'Other is bad.' },
      ]),
      options,
    );
    expect(form.setErrors).toHaveBeenCalledWith({ subject: 'Subject is bad.' });
    expect(result.text).toBe('Other is bad.');
  });
});

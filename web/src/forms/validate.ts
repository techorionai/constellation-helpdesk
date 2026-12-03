// Client checks. They follow the field rules of docs/api.md. The server stays the source of truth.

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
// eslint-disable-next-line no-control-regex
const CONTROL = /[\u0000-\u001f\u007f]/;
// eslint-disable-next-line no-control-regex
const CONTROL_EXCEPT_BREAKS = /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/;
const PLAIN_EMAIL = /^[^\s@<>()[\],;:"\\]+@[^\s@<>()[\],;:"\\]+\.[^\s@<>()[\],;:"\\]+$/;

export function isUuid(value: string | undefined | null): value is string {
  return typeof value === 'string' && UUID.test(value);
}

/** The length in characters, not in UTF-16 units. */
function length(value: string): number {
  return [...value].length;
}

export function isPlainEmail(value: string): boolean {
  return length(value) <= 254 && PLAIN_EMAIL.test(value);
}

/** Each function gives an error text, or `undefined` if the value is good. */
export function checkSubject(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a subject.';
  if (length(value) > 200) return 'The subject has a maximum of 200 characters.';
  if (CONTROL.test(value)) return 'The subject has a character that is not allowed.';
  return undefined;
}

/** `required` is true if the field cannot be empty. */
export function checkDescription(value: string, required: boolean): string | undefined {
  if (value === '') return required ? 'The description cannot be removed.' : undefined;
  if (length(value) > 10000) return 'The description has a maximum of 10000 characters.';
  if (CONTROL_EXCEPT_BREAKS.test(value))
    return 'The description has a character that is not allowed.';
  return undefined;
}

export function checkName(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a name.';
  if (length(value) > 200) return 'The name has a maximum of 200 characters.';
  if (CONTROL.test(value)) return 'The name has a character that is not allowed.';
  return undefined;
}

export function checkEmail(value: string): string | undefined {
  if (value === '') return 'Enter an email address.';
  if (!isPlainEmail(value)) return 'Enter a valid email address.';
  return undefined;
}

export function checkPhone(value: string, required: boolean): string | undefined {
  if (value === '') return required ? 'The phone number cannot be removed.' : undefined;
  if (length(value) > 32) return 'The phone number has a maximum of 32 characters.';
  if (CONTROL.test(value)) return 'The phone number has a character that is not allowed.';
  return undefined;
}

/** The text of a web form request has 1 to 10000 characters. Line breaks and tabs are valid. */
export function checkRequestText(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a text.';
  if (length(value) > 10000) return 'The text has a maximum of 10000 characters.';
  if (CONTROL_EXCEPT_BREAKS.test(value)) return 'The text has a character that is not allowed.';
  return undefined;
}

/** The reply text has 1 to 65536 characters. Line breaks and tabs are valid. */
export function checkReply(value: string): string | undefined {
  if (value.trim() === '') return 'Enter a reply.';
  if (length(value) > 65536) return 'The reply has a maximum of 65536 characters.';
  if (CONTROL_EXCEPT_BREAKS.test(value)) return 'The reply has a character that is not allowed.';
  return undefined;
}

/** Remove the undefined values of an error record. */
export function compact(errors: Record<string, string | undefined>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(errors)) {
    if (value !== undefined) out[key] = value;
  }
  return out;
}

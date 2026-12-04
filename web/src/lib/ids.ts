// Checks of IDs and addresses. The forms and the routes use them.

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const PLAIN_EMAIL = /^[^\s@<>()[\],;:"\\]+@[^\s@<>()[\],;:"\\]+\.[^\s@<>()[\],;:"\\]+$/;

export function isUuid(value: string | undefined | null): value is string {
  return typeof value === 'string' && UUID.test(value);
}

/** The length in characters (code points), not in UTF-16 units. */
export function codePoints(value: string): number {
  return [...value].length;
}

export function isPlainEmail(value: string): boolean {
  return codePoints(value) <= 254 && PLAIN_EMAIL.test(value);
}

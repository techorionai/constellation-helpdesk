/** The parts of a challenge that the solver needs. */
export interface SolverInput {
  salt: string;
  challenge: string;
  maxnumber: number;
}

export const NO_SOLUTION = 'No number solves the challenge.';

function hexToBytes(hex: string): Uint8Array | null {
  if (hex.length % 2 !== 0 || !/^[0-9a-f]*$/i.test(hex)) return null;
  const bytes = new Uint8Array(hex.length / 2);
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  return bytes;
}

function same(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
}

/**
 * Find the number from 0 to `maxnumber` with `SHA-256(salt + number) = challenge` (D2). It throws
 * if no number fits.
 */
export async function solve({ salt, challenge, maxnumber }: SolverInput): Promise<number> {
  const target = hexToBytes(challenge);
  if (target === null) throw new Error(NO_SOLUTION);
  const encoder = new TextEncoder();
  for (let number = 0; number <= maxnumber; number++) {
    const digest = new Uint8Array(
      await crypto.subtle.digest('SHA-256', encoder.encode(`${salt}${number}`)),
    );
    if (same(digest, target)) return number;
  }
  throw new Error(NO_SOLUTION);
}

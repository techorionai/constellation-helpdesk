import { describe, expect, it } from 'vitest';
import { problemResponse } from '../test/render';
import { errorToForm, isExpired, makeProof, type WebFormChallenge } from './webForm';
import type { Problem } from '@techorionai/constellation-ui-kit';

const CHALLENGE: WebFormChallenge = {
  algorithm: 'SHA-256',
  challenge: 'a'.repeat(64),
  maxnumber: 1000,
  salt: 'abcd?expires=2000000000',
  signature: 'b'.repeat(64),
};

async function problemOf(status: number, code: string, extra = {}): Promise<Problem> {
  return (await problemResponse(status, code, extra).json()) as Problem;
}

describe('web form helpers', () => {
  // U11
  it('U11 the proof is the base64 of the JSON of the 5 fields', () => {
    const proof = makeProof(CHALLENGE, 42);
    expect(JSON.parse(atob(proof))).toEqual({
      algorithm: 'SHA-256',
      challenge: CHALLENGE.challenge,
      number: 42,
      salt: CHALLENGE.salt,
      signature: CHALLENGE.signature,
    });
    expect(Object.keys(JSON.parse(atob(proof)))).toEqual([
      'algorithm',
      'challenge',
      'number',
      'salt',
      'signature',
    ]);
  });

  // U12
  it('U12 finds an expired salt', () => {
    expect(isExpired(CHALLENGE, 1_999_999_000_000)).toBe(false);
    expect(isExpired(CHALLENGE, 2_000_000_001_000)).toBe(true);
    // The margin of 5 seconds.
    expect(isExpired(CHALLENGE, 1_999_999_996_000)).toBe(true);
    expect(isExpired({ ...CHALLENGE, salt: 'abcd' })).toBe(false);
  });

  // U7
  it('U7 maps a validation error of a field and of a field that is not visible', async () => {
    const errors = errorToForm(
      await problemOf(422, 'validation_failed', {
        errors: [
          { field: '/email', code: 'invalid_value', message: 'Bad email.' },
          { field: '/proof', code: 'required', message: 'The proof is required.' },
        ],
      }),
    );
    expect(errors.fields).toEqual({ email: 'Bad email.' });
    expect(errors.text).toBe('The proof is required.');
  });
});

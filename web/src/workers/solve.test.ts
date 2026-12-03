import { describe, expect, it } from 'vitest';
import { solve } from './solve';

async function hashOf(value: string): Promise<string> {
  const digest = new Uint8Array(
    await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value)),
  );
  return [...digest].map((byte) => byte.toString(16).padStart(2, '0')).join('');
}

describe('solve', () => {
  // U3
  it('U3 finds the number of a challenge', async () => {
    const salt = 'aabbccdd?expires=4102444800';
    const challenge = await hashOf(`${salt}${137}`);
    expect(await solve({ salt, challenge, maxnumber: 500 })).toBe(137);
  });

  // U3
  it('U3 finds the number 0 and the number maxnumber', async () => {
    const salt = 'salt';
    expect(await solve({ salt, challenge: await hashOf('salt0'), maxnumber: 10 })).toBe(0);
    expect(await solve({ salt, challenge: await hashOf('salt10'), maxnumber: 10 })).toBe(10);
  });

  // U4
  it('U4 stops with an error if no number up to maxnumber fits', async () => {
    const salt = 'salt';
    const challenge = await hashOf('salt11');
    await expect(solve({ salt, challenge, maxnumber: 10 })).rejects.toThrow();
  });

  // U4
  it('U4 stops with an error if the challenge is not a hash', async () => {
    await expect(solve({ salt: 's', challenge: 'zz', maxnumber: 3 })).rejects.toThrow();
  });
});

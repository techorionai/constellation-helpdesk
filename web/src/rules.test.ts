import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';

// Vitest runs in the folder `web`.
const SRC = join(process.cwd(), 'src');
const SELF = join(SRC, 'rules.test.ts');

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return files(path);
    return /\.(ts|tsx)$/.test(name) && path !== SELF ? [path] : [];
  });
}

describe('source rules', () => {
  // U16
  it.each(['style={{', 'useApi', 'toLocaleString', 'forms/validate'])(
    'U16 no file of web/src has %s',
    (pattern) => {
      const matches = files(SRC)
        .filter((path) => readFileSync(path, 'utf8').includes(pattern))
        .map((path) => relative(SRC, path));
      expect(matches).toEqual([]);
    },
  );
});

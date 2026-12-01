import { spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

function check(args: string[]) {
  return spawnSync(process.execPath, ['scripts/generate-api.mjs', '--check', ...args], {
    encoding: 'utf8',
  });
}

describe('schema.d.ts', () => {
  // U24
  it('U24 the check passes for the committed file', () => {
    const result = check([]);
    expect(result.status, result.stderr).toBe(0);
  });

  it('U24 the check fails for a stale file and names generate:api', () => {
    const file = join(mkdtempSync(join(tmpdir(), 'schema-')), 'schema.d.ts');
    writeFileSync(file, 'export interface paths {}\n');
    const result = check(['--out', file]);
    expect(result.status).toBe(1);
    expect(result.stderr).toContain('generate:api');
  });
});

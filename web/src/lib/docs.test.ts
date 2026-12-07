import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

describe('docs', () => {
  // U8
  it('U8 the page has no external URL in the source', () => {
    const text = readFileSync(resolve(process.cwd(), 'src', 'pages', 'NoRolePage.tsx'), 'utf8');
    expect(text).not.toMatch(/https?:\/\//);
  });

  // U10
  it('U10 the docs describe the page', () => {
    for (const file of ['user-guide.md', 'web-ui.md']) {
      const text = readFileSync(resolve(process.cwd(), '..', 'docs', file), 'utf8');
      expect(text).toContain('No help desk role');
    }
  });
});

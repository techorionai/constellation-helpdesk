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

  // U18
  it('U18 the user guide has no "Not available yet" text for the assignee, and the UI doc names /teams', () => {
    const guide = readFileSync(resolve(process.cwd(), '..', 'docs', 'user-guide.md'), 'utf8');
    const section = guide.split('## Not available yet')[1]?.split(/\n## /)[0] ?? '';
    expect(section).not.toMatch(/assignee|team/i);
    const ui = readFileSync(resolve(process.cwd(), '..', 'docs', 'web-ui.md'), 'utf8');
    expect(ui).toContain('/teams');
  });
});

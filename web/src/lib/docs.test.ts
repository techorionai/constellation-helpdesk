import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { USER_GUIDE_SIGN_IN_URL } from './docs';

describe('docs', () => {
  // U8
  it('U8 has the user guide URL', () => {
    expect(USER_GUIDE_SIGN_IN_URL).toBe(
      'https://github.com/techorionai/constellation-helpdesk/blob/main/docs/user-guide.md#sign-in',
    );
  });

  // U10
  it('U10 the docs describe the page', () => {
    for (const file of ['user-guide.md', 'web-ui.md']) {
      const text = readFileSync(resolve(process.cwd(), '..', 'docs', file), 'utf8');
      expect(text).toContain('No help desk role');
    }
  });
});

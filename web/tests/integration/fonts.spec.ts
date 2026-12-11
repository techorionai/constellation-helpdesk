// Browser tests of the Inter font and the CSP (issue 52, plan 026). The runner (run.mjs) starts
// the containers. The CSP has no `font-src`, so a `data:` font is blocked and each font is a file.
import { expect, test } from '@playwright/test';
import { ORIGIN, USERS, login, ticketTable, watch } from './helpers';

test.setTimeout(90_000);

test.describe('font', () => {
  // I1
  test('I1 the CSS of the build has the Inter files as separate files and no data: font', async ({
    page,
  }) => {
    await page.goto(`${ORIGIN}/support`);
    const links = await page
      .locator('link[rel="stylesheet"]')
      .evaluateAll((nodes) => nodes.map((node) => (node as HTMLLinkElement).href));
    expect(links.length).toBeGreaterThan(0);
    for (const href of links) {
      const css = await (await fetch(href)).text();
      expect(css).not.toMatch(/url\(\s*["']?data:(font|application\/font)/);
      expect(css).toMatch(/\.woff2/);
    }
  });

  // I2
  test('I2 the font loads from the same origin with no CSP violation', async ({ page }) => {
    const problems = watch(page);
    const fonts: string[] = [];
    page.on('request', (request) => {
      if (request.resourceType() === 'font') fonts.push(request.url());
    });
    await login(page, USERS.agent!, '/tickets');
    await expect(ticketTable(page)).toBeVisible();
    expect(await page.evaluate(() => document.fonts.check('14px "Inter Variable"'))).toBe(true);
    expect(fonts.length).toBeGreaterThan(0);
    for (const url of fonts) expect(url.startsWith(ORIGIN)).toBe(true);
    expect(problems).toEqual([]);
  });
});

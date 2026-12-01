import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'tests/integration',
  testMatch: '*.spec.ts',
  fullyParallel: false,
  workers: 1,
  reporter: [['list']],
  use: { browserName: 'chromium' },
});

import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./vitest.setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    // The CSS modules give their class names. The tests examine the classes, not the styles.
    css: { include: [/\.module\.css$/], modules: { classNameStrategy: 'non-scoped' } },
    // The format tests use fixed times in UTC.
    env: { TZ: 'UTC' },
  },
});

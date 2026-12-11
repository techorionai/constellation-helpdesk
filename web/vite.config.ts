import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { constellationColorScheme } from '@techorionai/constellation-ui-kit/vite';

// For local development, `npm run dev` proxies the API and the runtime config to a local
// helpdesk service. Set HELPDESK_DEV_TARGET to change the address.
const target = process.env.HELPDESK_DEV_TARGET ?? 'http://127.0.0.1:8080';

export default defineConfig({
  plugins: [react(), constellationColorScheme()],
  build: {
    // The CSP has no `font-src`, so `default-src 'self'` applies and a `data:` font is blocked (D15).
    // A font file stays a separate file at any size. Other small assets can stay inline.
    assetsInlineLimit: (file) => (/\.woff2?$/.test(file) ? false : undefined),
  },
  server: {
    proxy: {
      '/v1': target,
      '/config.json': target,
    },
  },
});

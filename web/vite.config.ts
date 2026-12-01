import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { constellationColorScheme } from '@techorionai/constellation-ui-kit/vite';

// For local development, `npm run dev` proxies the API and the runtime config to a local
// helpdesk service. Set HELPDESK_DEV_TARGET to change the address.
const target = process.env.HELPDESK_DEV_TARGET ?? 'http://127.0.0.1:8080';

export default defineConfig({
  plugins: [react(), constellationColorScheme()],
  server: {
    proxy: {
      '/v1': target,
      '/config.json': target,
    },
  },
});

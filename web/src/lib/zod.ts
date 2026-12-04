import { z } from 'zod/v4';

// The CSP of the UI has no 'unsafe-eval'. Without `jitless`, Zod tests `new Function('')` to turn
// on its compiler, and the browser reports a CSP violation (D3). Import this module first.
z.config({ jitless: true });

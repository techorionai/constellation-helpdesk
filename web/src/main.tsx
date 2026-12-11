// The Zod config must run before a module makes a Zod schema (D3). The dayjs plugins load once.
import './lib/zod';
import './lib/dayjs';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@techorionai/constellation-ui-kit/font.css';
import '@mantine/core/styles.css';
import '@mantine/dates/styles.css';
import '@mantine/notifications/styles.css';
import '@mantine/spotlight/styles.css';
import '@mantine/nprogress/styles.css';
import 'mantine-datatable/styles.css';
import '@techorionai/constellation-ui-kit/styles.css';
import { Root } from './Root';

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);

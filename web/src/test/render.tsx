import type { ReactElement } from 'react';
import { render } from '@testing-library/react';
import { ConstellationProvider } from '@techorionai/constellation-ui-kit';

/** Render inside the provider of the kit. */
export function renderWithTheme(ui: ReactElement) {
  return render(<ConstellationProvider>{ui}</ConstellationProvider>);
}

export function jsonResponse(body: unknown, status = 200, contentType = 'application/json') {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': contentType } });
}

import '@testing-library/jest-dom/vitest';
import { afterEach, expect } from 'vitest';
import * as axeMatchers from 'vitest-axe/matchers';

expect.extend(axeMatchers);

// The width of the viewport for `min-width` queries. A test sets it with `setViewportWidth`. The
// default is 0, so no `min-width` query matches. Other queries match only when they are empty. A
// browser matches the empty query, and `mantine-datatable` uses it for a column with no
// `visibleMediaQuery`.
const viewport = window as unknown as { __viewportWidth?: number };
afterEach(() => {
  viewport.__viewportWidth = 0;
});
function matches(query: string): boolean {
  if (query.trim() === '') return true;
  // A `max-width` query matches only after a test sets a width (`setViewportWidth`).
  const max = /^\(max-width:\s*([\d.]+)(em|px)\)$/.exec(query.trim());
  if (max) {
    const width = viewport.__viewportWidth ?? 0;
    return width > 0 && width <= Number(max[1]) * (max[2] === 'em' ? 16 : 1);
  }
  const min = /^\(min-width:\s*([\d.]+)(em|px)\)$/.exec(query.trim());
  if (!min) return false;
  const px = Number(min[1]) * (min[2] === 'em' ? 16 : 1);
  return (viewport.__viewportWidth ?? 0) >= px;
}
Object.defineProperty(window, 'matchMedia', {
  writable: true,
  configurable: true,
  value: (query: string) => ({
    matches: matches(query),
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  }),
});

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
window.ResizeObserver = ResizeObserverStub;
(window.HTMLElement.prototype as { scrollIntoView?: () => void }).scrollIntoView = () => {};

// jsdom has its own ArrayBuffer class. The digest of Node.js returns an ArrayBuffer of the other
// class, so `instanceof ArrayBuffer` in oauth4webapi fails. Copy the result into a jsdom buffer.
const subtle = globalThis.crypto.subtle;
const digest = subtle.digest.bind(subtle);
subtle.digest = async (...args: Parameters<SubtleCrypto['digest']>) => {
  const result = new Uint8Array(await digest(...args));
  const copy = new ArrayBuffer(result.byteLength);
  new Uint8Array(copy).set(result);
  return copy;
};

// The app imports this module first (D3). The tests do the same.
import './src/lib/zod';
import { notifications } from '@mantine/notifications';

// The notifications store is global. Each test starts with no notification.
afterEach(() => {
  notifications.clean();
});

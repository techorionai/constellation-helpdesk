import { describe, expect, it } from 'vitest';
import { createApi } from './client';

describe('createApi', () => {
  // U18
  it('U18 sends the request to /v1/tickets through the given fetch', async () => {
    const urls: string[] = [];
    const fake: typeof fetch = async (input) => {
      urls.push(input instanceof Request ? input.url : String(input));
      return new Response(JSON.stringify({ items: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    };
    const api = createApi(fake);
    const { data } = await api.GET('/v1/tickets', { params: { query: { pageSize: 50 } } });
    expect(data).toEqual({ items: [] });
    expect(urls).toHaveLength(1);
    const url = new URL(urls[0]!);
    expect(url.pathname + url.search).toBe('/v1/tickets?pageSize=50');
  });
});

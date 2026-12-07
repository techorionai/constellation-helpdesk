import { describe, expect, it } from 'vitest';
import { SCOPES, loadConfig } from './config';

function respond(body: unknown, status = 200): typeof fetch {
  return async () =>
    new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': 'application/json' },
    });
}

describe('loadConfig', () => {
  // U16
  it('U16 returns the config for a good response', async () => {
    await expect(
      loadConfig(respond({ issuer: 'https://id.example.com', clientId: 'helpdesk-ui' })),
    ).resolves.toEqual({ issuer: 'https://id.example.com', clientId: 'helpdesk-ui' });
  });

  it('U16 throws for a 500', async () => {
    await expect(loadConfig(respond({ error: 'x' }, 500))).rejects.toThrow();
  });

  it('U16 throws for a body with no issuer', async () => {
    await expect(loadConfig(respond({ clientId: 'helpdesk-ui' }))).rejects.toThrow();
  });
});

describe('SCOPES', () => {
  // U11
  it('U2 has the 7 permission keys', () => {
    expect(SCOPES).toEqual([
      'helpdesk:ticket:read',
      'helpdesk:ticket:write',
      'helpdesk:customer:read',
      'helpdesk:customer:write',
      'helpdesk:ticket:reply',
      'helpdesk:sla_policy:write',
      'helpdesk:team:write',
    ]);
  });
});

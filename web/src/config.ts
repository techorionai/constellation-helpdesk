import { SCOPE } from './lib/scopes';

/** The runtime config of the UI. The service gives it at /config.json. */
export interface AppConfig {
  /** The issuer URL of identity. */
  issuer: string;
  /** The ID of the public client of the UI in identity. */
  clientId: string;
}

/** The 7 permission keys that the UI requests. Identity gives the intersection with the user. */
export const SCOPES: string[] = [
  SCOPE.ticketRead,
  SCOPE.ticketWrite,
  SCOPE.customerRead,
  SCOPE.customerWrite,
  SCOPE.ticketReply,
  SCOPE.slaPolicyWrite,
  SCOPE.teamWrite,
];

/** Get /config.json. It throws an Error if the request or the body is not good. */
export async function loadConfig(fetchFn: typeof fetch = fetch): Promise<AppConfig> {
  const response = await fetchFn('/config.json', { cache: 'no-store' });
  if (!response.ok) {
    throw new Error(`The config request failed with status ${response.status}.`);
  }
  const body: unknown = await response.json();
  const record = typeof body === 'object' && body !== null ? (body as Record<string, unknown>) : {};
  const { issuer, clientId } = record;
  if (
    typeof issuer !== 'string' ||
    issuer === '' ||
    typeof clientId !== 'string' ||
    clientId === ''
  ) {
    throw new Error('The config has no issuer or no client ID.');
  }
  return { issuer, clientId };
}

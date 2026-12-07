import { ActorBadge, useAuth } from '@techorionai/constellation-ui-kit';

/**
 * The type of a principal. A client must accept an unknown value (contract D9a), so an unknown
 * type shows as `user`.
 */
export function principalType(type: string | undefined): 'user' | 'agent' {
  return type === 'agent' ? 'agent' : 'user';
}

/**
 * A principal of a team or an assignment. The badge shows the name only for the current user. For
 * other principals it shows the type and a short ID (gap G10 has the names).
 */
export function PrincipalBadge({ id, type }: { id: string; type: string | undefined }) {
  const { user } = useAuth();
  const name = user && user.sub === id ? user.name : undefined;
  return <ActorBadge actor={{ type: principalType(type), id, ...(name ? { name } : {}) }} />;
}

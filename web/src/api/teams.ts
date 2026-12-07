import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query';
import { useHelpdeskApi } from './ApiContext';
import { unwrap, unwrapEmpty } from './client';
import type { components, operations } from './schema';

export type Team = components['schemas']['Team'];
export type TeamCreate = components['schemas']['TeamCreate'];
export type TeamUpdate = components['schemas']['TeamUpdate'];
export type TeamMember = components['schemas']['TeamMember'];
export type PrincipalType = components['schemas']['TeamPrincipalType'];
export type TeamListParams = NonNullable<operations['Teams_list']['parameters']['query']>;

/** The query keys of the teams. Pages do not write keys. */
export const teamKeys = {
  all: ['teams'] as const,
  lists: () => [...teamKeys.all, 'list'] as const,
  list: (params: TeamListParams) => [...teamKeys.lists(), params] as const,
  details: () => [...teamKeys.all, 'detail'] as const,
  detail: (id: string) => [...teamKeys.details(), id] as const,
  members: (id: string) => [...teamKeys.all, 'members', id] as const,
};

/** A page of teams. The old page stays on screen while the next page loads. */
export function useTeams(params: TeamListParams, { enabled = true }: { enabled?: boolean } = {}) {
  const api = useHelpdeskApi();
  return useQuery({
    queryKey: teamKeys.list(params),
    queryFn: ({ signal }) => unwrap(api.GET('/v1/teams', { params: { query: params }, signal })),
    placeholderData: keepPreviousData,
    enabled,
  });
}

/** One team. `enabled: false` sends no request. */
export function useTeam(id: string, { enabled = true }: { enabled?: boolean } = {}) {
  const api = useHelpdeskApi();
  return useQuery({
    queryKey: teamKeys.detail(id),
    queryFn: ({ signal }) =>
      unwrap(api.GET('/v1/teams/{teamId}', { params: { path: { teamId: id } }, signal })),
    enabled,
  });
}

/** All members of a team (one page, the limit is 200 members). */
export function useTeamMembers(id: string, { enabled = true }: { enabled?: boolean } = {}) {
  const api = useHelpdeskApi();
  return useQuery({
    queryKey: teamKeys.members(id),
    queryFn: ({ signal }) =>
      unwrap(api.GET('/v1/teams/{teamId}/members', { params: { path: { teamId: id } }, signal })),
    enabled,
  });
}

/** Create a team. The team queries load again (D7). */
export function useCreateTeam() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: TeamCreate) => unwrap(api.POST('/v1/teams', { body })),
    onSuccess: () => void client.invalidateQueries({ queryKey: teamKeys.all }),
  });
}

/** Change a team. The team queries load again (D7). */
export function useUpdateTeam() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: TeamUpdate }) =>
      unwrap(api.PATCH('/v1/teams/{teamId}', { params: { path: { teamId: id } }, body })),
    onSuccess: () => void client.invalidateQueries({ queryKey: teamKeys.all }),
  });
}

/** Delete a team. The team queries load again (D7). */
export function useDeleteTeam() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      unwrapEmpty(api.DELETE('/v1/teams/{teamId}', { params: { path: { teamId: id } } })),
    onSuccess: () => void client.invalidateQueries({ queryKey: teamKeys.all }),
  });
}

/** The queries that show the members of a team and the member count (D7). */
export function invalidateMembers(client: QueryClient, id: string) {
  void client.invalidateQueries({ queryKey: teamKeys.members(id) });
  void client.invalidateQueries({ queryKey: teamKeys.detail(id) });
  void client.invalidateQueries({ queryKey: teamKeys.lists() });
}

export interface MemberRef {
  teamId: string;
  principalId: string;
  principalType: PrincipalType;
}

/** Add a member. The request is idempotent. */
export function useAddMember() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ teamId, principalId, principalType }: MemberRef) =>
      unwrap(
        api.PUT('/v1/teams/{teamId}/members/{principalId}', {
          params: { path: { teamId, principalId } },
          body: { principalType },
        }),
      ),
    onSuccess: (_member, { teamId }) => invalidateMembers(client, teamId),
  });
}

/** Remove a member. */
export function useRemoveMember() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ teamId, principalId }: Pick<MemberRef, 'teamId' | 'principalId'>) =>
      unwrapEmpty(
        api.DELETE('/v1/teams/{teamId}/members/{principalId}', {
          params: { path: { teamId, principalId } },
        }),
      ),
    onSuccess: (_data, { teamId }) => invalidateMembers(client, teamId),
  });
}

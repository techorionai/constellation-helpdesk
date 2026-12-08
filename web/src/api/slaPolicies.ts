import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useHelpdeskApi } from './ApiContext';
import { unwrap } from './client';
import type { components } from './schema';

export type SlaPolicy = components['schemas']['SlaPolicy'];
export type SlaPolicyUpdate = components['schemas']['SlaPolicyUpdate'];
type SlaPolicyList = components['schemas']['SlaPolicyList'];

/** The query keys of the SLA policies. */
export const slaPolicyKeys = {
  all: ['sla-policies'] as const,
  list: () => [...slaPolicyKeys.all, 'list'] as const,
};

export function useSlaPolicies() {
  const api = useHelpdeskApi();
  return useQuery({
    queryKey: slaPolicyKeys.list(),
    queryFn: ({ signal }) => unwrap(api.GET('/v1/sla-policies', { signal })),
  });
}

/** Change one policy. The response replaces the policy in the cached list (D8). */
export function useUpdateSlaPolicy() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ priority, body }: { priority: SlaPolicy['priority']; body: SlaPolicyUpdate }) =>
      unwrap(api.PUT('/v1/sla-policies/{priority}', { params: { path: { priority } }, body })),
    onSuccess: (policy) => {
      client.setQueryData<SlaPolicyList>(slaPolicyKeys.list(), (list) =>
        list
          ? { ...list, items: list.items.map((i) => (i.priority === policy.priority ? policy : i)) }
          : list,
      );
    },
  });
}

/**
 * The policies for the SLA totals of the ticket list and the ticket page (D5, D22). The value is
 * `undefined` while the query loads and after it fails. Then the helpers use no total.
 */
export function useSlaPolicyList(): SlaPolicy[] | undefined {
  const items = useSlaPolicies().data?.items;
  return Array.isArray(items) ? items : undefined;
}

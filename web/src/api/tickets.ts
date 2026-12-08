import {
  keepPreviousData,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import { useHelpdeskApi } from './ApiContext';
import { unwrap, type Api } from './client';
import type { components, operations } from './schema';

export type Ticket = components['schemas']['Ticket'];
export type TicketCreate = components['schemas']['TicketCreate'];
export type TicketUpdate = components['schemas']['TicketUpdate'];
export type TicketFilters = NonNullable<operations['Tickets_list']['parameters']['query']>;

/** The query keys of the tickets. Pages do not write keys. */
export const ticketKeys = {
  all: ['tickets'] as const,
  lists: () => [...ticketKeys.all, 'list'] as const,
  list: (filters: TicketFilters) => [...ticketKeys.lists(), filters] as const,
  details: () => [...ticketKeys.all, 'detail'] as const,
  detail: (id: string) => [...ticketKeys.details(), id] as const,
};

/** A page of tickets. The old page stays on screen while the next page loads. */
export function useTickets(filters: TicketFilters) {
  const api = useHelpdeskApi();
  return useQuery({
    queryKey: ticketKeys.list(filters),
    queryFn: ({ signal }) => unwrap(api.GET('/v1/tickets', { params: { query: filters }, signal })),
    placeholderData: keepPreviousData,
  });
}

/** The query of one ticket. The ticket page and the Spotlight search use it. */
export function ticketQuery(api: Api, id: string) {
  return queryOptions({
    queryKey: ticketKeys.detail(id),
    queryFn: ({ signal }) =>
      unwrap(api.GET('/v1/tickets/{ticketId}', { params: { path: { ticketId: id } }, signal })),
  });
}

export function useTicket(id: string) {
  const api = useHelpdeskApi();
  return useQuery(ticketQuery(api, id));
}

/** Create a ticket. The lists load again (D8). */
export function useCreateTicket() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: TicketCreate) => unwrap(api.POST('/v1/tickets', { body })),
    onSuccess: () => void client.invalidateQueries({ queryKey: ticketKeys.lists() }),
  });
}

/** Change a ticket. The response holds the full ticket, so it goes into the cache (D8). */
export function useUpdateTicket() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: TicketUpdate }) =>
      unwrap(api.PATCH('/v1/tickets/{ticketId}', { params: { path: { ticketId: id } }, body })),
    onSuccess: (ticket) => {
      client.setQueryData(ticketKeys.detail(ticket.id), ticket);
      void client.invalidateQueries({ queryKey: ticketKeys.lists() });
    },
  });
}

export type TicketAssignmentUpdate = components['schemas']['TicketAssignmentUpdate'];

/** The key of the assign mutation. Two components check it to run one assignment at a time. */
export const ASSIGN_MUTATION_KEY = ['tickets', 'assign'] as const;

/**
 * Assign a ticket. The body replaces the full assignment. The response holds the full ticket, so
 * it goes into the cache. The lists load again (D7). There is no optimistic update.
 */
export function useAssignTicket() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationKey: ASSIGN_MUTATION_KEY,
    mutationFn: ({ id, body }: { id: string; body: TicketAssignmentUpdate }) =>
      unwrap(
        api.PUT('/v1/tickets/{ticketId}/assignment', { params: { path: { ticketId: id } }, body }),
      ),
    onSuccess: (ticket) => {
      client.setQueryData(ticketKeys.detail(ticket.id), ticket);
      void client.invalidateQueries({ queryKey: ticketKeys.lists() });
    },
  });
}

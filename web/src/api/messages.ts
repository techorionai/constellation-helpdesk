import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useHelpdeskApi } from './ApiContext';
import { unwrap } from './client';
import type { components } from './schema';
import { ticketKeys } from './tickets';

export type TicketMessage = components['schemas']['TicketMessage'];

const PAGE_SIZE = 50;

/** The query keys of the messages of a ticket. */
export const messageKeys = {
  all: ['messages'] as const,
  list: (ticketId: string) => [...messageKeys.all, 'list', ticketId] as const,
};

/** The conversation of a ticket, oldest first. "Load more" calls `fetchNextPage` (D9). */
export function useMessages(ticketId: string) {
  const api = useHelpdeskApi();
  return useInfiniteQuery({
    queryKey: messageKeys.list(ticketId),
    queryFn: ({ pageParam, signal }) =>
      unwrap(
        api.GET('/v1/tickets/{ticketId}/messages', {
          params: {
            path: { ticketId },
            query: { pageSize: PAGE_SIZE, ...(pageParam ? { pageToken: pageParam } : {}) },
          },
          signal,
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.nextPageToken,
  });
}

/**
 * Send a reply. The `Idempotency-Key` comes from the form. The messages and the ticket load again
 * (D8).
 */
export function useReply(ticketId: string) {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ text, key }: { text: string; key: string }) =>
      unwrap(
        api.POST('/v1/tickets/{ticketId}/replies', {
          params: { path: { ticketId }, header: { 'Idempotency-Key': key } },
          body: { text },
        }),
      ),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: messageKeys.list(ticketId) });
      void client.invalidateQueries({ queryKey: ticketKeys.detail(ticketId) });
    },
  });
}

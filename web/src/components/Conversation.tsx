import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Button, Group, Stack, Title } from '@mantine/core';
import { EmptyState, LoadingState } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import type { components } from '../api/schema';
import { useApi } from '../api/useApi';
import { LoadError } from './messages';
import { MessageItem, type TicketMessage } from './MessageItem';

const PAGE_SIZE = 50;

interface Extra {
  /** The key of the first page that these items follow. */
  forKey: string;
  items: TicketMessage[];
  next: string | undefined;
}

/**
 * The conversation of a ticket. It loads the first page, then "Load more" loads the next pages. The
 * order is the API order (oldest first). `version` changes after a reply, and the list loads again.
 */
export function Conversation({
  api,
  ticketId,
  version,
}: {
  api: Api;
  ticketId: string;
  version: number;
}) {
  const [refresh, setRefresh] = useState(0);
  const key = `messages:${ticketId}:${version}:${refresh}`;
  const first = useApi(key, (signal) =>
    settle(
      api.GET('/v1/tickets/{ticketId}/messages', {
        params: { path: { ticketId }, query: { pageSize: PAGE_SIZE } },
        signal,
      }),
    ),
  );
  const [extra, setExtra] = useState<Extra | null>(null);
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreError, setMoreError] = useState<ReactNode>(null);
  // The last first page of this ticket. It stays on screen while a reload runs.
  const [last, setLast] = useState<{
    ticketId: string;
    key: string;
    page: components['schemas']['TicketMessagePage'];
  } | null>(null);
  const moreAbort = useRef<AbortController | null>(null);

  if (first.state.kind === 'ready' && (last === null || last.key !== key)) {
    setLast({ ticketId, key, page: first.state.data });
  }

  // A new key or an unmount aborts a "Load more" request that runs.
  useEffect(
    () => () => {
      moreAbort.current?.abort();
      moreAbort.current = null;
      setLoadingMore(false);
    },
    [key],
  );

  const heading = (
    <Group justify="space-between" mb="xs">
      <Title order={2} size="h3">
        Conversation
      </Title>
      <Button
        variant="default"
        size="xs"
        loading={first.state.kind === 'loading'}
        onClick={() => setRefresh((n) => n + 1)}
      >
        Refresh
      </Button>
    </Group>
  );

  const stale =
    (first.state.kind === 'loading' || first.state.kind === 'idle') &&
    last !== null &&
    last.ticketId === ticketId
      ? last
      : null;

  if (stale === null && (first.state.kind === 'loading' || first.state.kind === 'idle')) {
    return (
      <section aria-label="Conversation">
        {heading}
        <LoadingState text="Loading the conversation" />
      </section>
    );
  }
  if (first.state.kind === 'error') {
    return (
      <section aria-label="Conversation">
        {heading}
        <LoadError problem={first.state.problem} />
      </section>
    );
  }

  const page = stale ? stale.page : first.state.kind === 'ready' ? first.state.data : null;
  if (page === null) return null;
  const pageKey = stale ? stale.key : key;
  const own = extra !== null && extra.forKey === pageKey ? extra : null;
  const items = [...page.items, ...(own?.items ?? [])];
  const next = own ? own.next : page.nextPageToken;

  async function loadMore() {
    if (!next) return;
    const controller = new AbortController();
    moreAbort.current = controller;
    setLoadingMore(true);
    setMoreError(null);
    const result = await settle(
      api.GET('/v1/tickets/{ticketId}/messages', {
        params: { path: { ticketId }, query: { pageSize: PAGE_SIZE, pageToken: next } },
        signal: controller.signal,
      }),
    );
    if (controller.signal.aborted) return;
    moreAbort.current = null;
    setLoadingMore(false);
    if (result.ok) {
      setExtra({
        forKey: pageKey,
        items: [...(own?.items ?? []), ...result.data.items],
        next: result.data.nextPageToken,
      });
    } else {
      setMoreError(<LoadError problem={result.problem} />);
    }
  }

  return (
    <section aria-label="Conversation">
      {heading}
      {items.length === 0 ? (
        <EmptyState title="No messages" text="The ticket has no message." />
      ) : (
        <Stack component="ol" gap="sm" m={0} p={0}>
          {items.map((message) => (
            <MessageItem key={message.id} message={message} />
          ))}
        </Stack>
      )}
      {moreError}
      {next ? (
        <Group mt="sm">
          <Button variant="default" onClick={() => void loadMore()} loading={loadingMore}>
            Load more
          </Button>
        </Group>
      ) : null}
    </section>
  );
}

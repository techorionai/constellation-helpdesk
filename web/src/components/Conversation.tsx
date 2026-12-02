import { useState, type ReactNode } from 'react';
import { Button, Group, Stack, Title } from '@mantine/core';
import { EmptyState, LoadingState } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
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

  const heading = (
    <Group justify="space-between" mb="xs">
      <Title order={2} size="h3">
        Conversation
      </Title>
      <Button variant="default" size="xs" onClick={() => setRefresh((n) => n + 1)}>
        Refresh
      </Button>
    </Group>
  );

  if (first.state.kind === 'loading' || first.state.kind === 'idle') {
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

  const page = first.state.data;
  const own = extra !== null && extra.forKey === key ? extra : null;
  const items = [...page.items, ...(own?.items ?? [])];
  const next = own ? own.next : page.nextPageToken;

  async function loadMore() {
    if (!next) return;
    setLoadingMore(true);
    setMoreError(null);
    const result = await settle(
      api.GET('/v1/tickets/{ticketId}/messages', {
        params: { path: { ticketId }, query: { pageSize: PAGE_SIZE, pageToken: next } },
      }),
    );
    setLoadingMore(false);
    if (result.ok) {
      setExtra({
        forKey: key,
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

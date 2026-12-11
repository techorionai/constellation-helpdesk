import type { ReactNode } from 'react';
import { Button, EmptyState, Group, Paper, Stack, Text, Title } from '@mantine/core';
import { IconMessageOff, IconRefresh } from '@tabler/icons-react';
import { ICON_MD, ICON_SM, ICON_STROKE, LoadingState } from '@techorionai/constellation-ui-kit';
import { useMessages } from '../api/messages';
import { LoadError } from './messages';
import { MessageItem } from './MessageItem';

/**
 * The conversation of a ticket. It loads the first page, then "Load more" loads the next pages. The
 * order is the API order (oldest first). The old messages stay on screen while a refresh runs (D9).
 */
export function Conversation({
  ticketId,
  customer,
  notice,
}: {
  ticketId: string;
  /** A text below the title, for example the reason for a missing composer (DP26). */
  notice?: ReactNode;
  /** The customer of the ticket, for the author of a customer message (D21). */
  customer?: { id: string; name: string } | undefined;
}) {
  const query = useMessages(ticketId);
  const refreshing = query.isFetching && !query.isFetchingNextPage;
  const count = query.data?.pages.flatMap((page) => page.items).length ?? 0;

  const heading = (
    <Group justify="space-between" mb="xs">
      <Title order={2} id="conversation-title">
        Conversation
      </Title>
      <Group gap="sm" wrap="nowrap">
        {count > 0 ? (
          <Text size="sm" c="dimmed">
            {count === 1 ? '1 message' : `${count} messages`}
          </Text>
        ) : null}
        <Button
          variant="default"
          size="xs"
          loading={refreshing}
          leftSection={<IconRefresh size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
          onClick={() => void query.refetch()}
        >
          Refresh
        </Button>
      </Group>
    </Group>
  );

  let body;
  if (query.isPending) {
    body = <LoadingState text="Loading the conversation" />;
  } else if (query.data === undefined) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else {
    const items = query.data.pages.flatMap((page) => page.items);
    // A failed refresh or a failed "Load more" keeps the loaded messages on screen.
    const failed = query.isError ? query.error : null;
    const retry = query.isFetchNextPageError ? query.fetchNextPage : query.refetch;
    body = (
      <>
        {items.length === 0 ? (
          <EmptyState
            icon={<IconMessageOff size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
          >
            <EmptyState.Title order={3}>No messages</EmptyState.Title>
            <EmptyState.Description>The ticket has no message.</EmptyState.Description>
          </EmptyState>
        ) : (
          <Stack component="ol" gap={0} m={0} p={0}>
            {items.map((message) => (
              <MessageItem key={message.id} message={message} customer={customer} />
            ))}
          </Stack>
        )}
        {failed ? <LoadError problem={failed} onRetry={() => void retry()} /> : null}
        {query.hasNextPage ? (
          <Group mt="sm">
            <Button
              variant="default"
              onClick={() => void query.fetchNextPage()}
              loading={query.isFetchingNextPage}
            >
              Load more
            </Button>
          </Group>
        ) : null}
      </>
    );
  }

  return (
    <Paper p={{ base: 'md', sm: 'lg' }} component="section" aria-label="Conversation">
      {heading}
      {notice}
      {body}
    </Paper>
  );
}

import { Badge } from '@mantine/core';

/** The badge of a ticket channel. An unknown channel shows its raw value (D12). */
export function ChannelBadge({ channel }: { channel: string }) {
  const label =
    channel === 'api'
      ? 'API'
      : channel === 'email'
        ? 'Email'
        : channel === 'web'
          ? 'Web form'
          : channel;
  return <Badge variant="outline">{label}</Badge>;
}

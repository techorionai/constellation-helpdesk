import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import { renderWithTheme } from '../test/render';
import { ChannelBadge } from './ChannelBadge';
import { MessageItem, type TicketMessage } from './MessageItem';

function messageOf(extra: Record<string, unknown>): TicketMessage {
  return {
    id: '0190f0e0-0000-7000-8000-0000000000b1',
    kind: 'customer_web',
    text: 'Help me',
    createdAt: '2026-11-01T10:00:00Z',
    attachments: [],
    senderVerified: false,
    ...extra,
  } as unknown as TicketMessage;
}

describe('channel and message of the web form', () => {
  // U9
  it('U9 the badge of the channel web is "Web form"', () => {
    renderWithTheme(<ChannelBadge channel="web" />);
    expect(screen.getByText('Web form')).toBeInTheDocument();
  });

  // U9
  it('U9 a customer_web message shows the warning and no email text', () => {
    renderWithTheme(
      <ul>
        <MessageItem message={messageOf({})} />
      </ul>,
    );
    expect(screen.getByText('Customer')).toBeInTheDocument();
    expect(screen.getByText('Sender not verified')).toBeInTheDocument();
    expect(screen.getByText('The sender address is not verified.')).toBeInTheDocument();
    expect(
      screen.queryByText('The email checks found no proof of the sender address.'),
    ).not.toBeInTheDocument();
    for (const label of ['Agent', 'Person', 'Service', 'Workflow', 'pending', 'sent', 'failed']) {
      expect(screen.queryByText(label)).not.toBeInTheDocument();
    }
  });

  // U9
  it('U9 a customer_email message keeps the email text', () => {
    renderWithTheme(
      <ul>
        <MessageItem message={messageOf({ kind: 'customer_email' })} />
      </ul>,
    );
    expect(
      screen.getByText('The email checks found no proof of the sender address.'),
    ).toBeInTheDocument();
  });
});

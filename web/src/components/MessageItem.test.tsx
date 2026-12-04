import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import { renderApp } from '../test/render';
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
    renderApp(<ChannelBadge channel="web" />);
    expect(screen.getByText('Web form')).toBeInTheDocument();
  });

  // U9
  it('U9 a customer_web message shows the warning and no email text', () => {
    renderApp(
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
    renderApp(
      <ul>
        <MessageItem message={messageOf({ kind: 'customer_email' })} />
      </ul>,
    );
    expect(
      screen.getByText('The email checks found no proof of the sender address.'),
    ).toBeInTheDocument();
  });
});

describe('reply author', () => {
  const USER = '0190f0e0-0000-7000-8000-00000000a001';
  const AGENT = '0190f0e0-0000-7000-8000-00000000b002';
  const reply = (extra: Record<string, unknown>) =>
    messageOf({ kind: 'agent_reply', authorId: USER, deliveryStatus: 'sent', ...extra });
  const badges = () =>
    [...document.querySelectorAll('.mantine-Badge-root')].map((b) => b.textContent);

  function show(message: TicketMessage) {
    return renderApp(
      <ul>
        <MessageItem message={message} />
      </ul>,
    );
  }

  // U12
  it('U12 a reply of a user shows a user badge', () => {
    show(reply({ authorType: 'user' }));
    expect(badges()).toContain('User 0190f0e0');
    expect(document.querySelector('.tabler-icon-user')).not.toBeNull();
  });

  // U12
  it('U12 a reply of an agent for a user shows the agent badge "for" the user badge', () => {
    show(reply({ authorType: 'agent', actId: AGENT }));
    const author = screen.getByText('for').parentElement!;
    expect(author).toHaveTextContent(/Agent 0190f0e0\s*for\s*User 0190f0e0/);
    expect(document.querySelector('.tabler-icon-robot')).not.toBeNull();
  });

  // U12
  it('U12 a reply with no authorType shows a user badge', () => {
    show(reply({}));
    expect(badges()).toContain('User 0190f0e0');
  });

  // U12
  it('U12 a reply with an unknown type shows the unknown actor badge', () => {
    show(reply({ authorType: 'robot' }));
    expect(badges()).toContain('Unknown actor');
  });

  // U12
  it('U12 a reply of the current user shows the name of the user', () => {
    show(reply({ authorType: 'user', authorId: 'test-user' }));
    expect(badges()).toContain('Test User');
  });

  it('a reply with no authorId shows the user badge with no ID', () => {
    show(reply({ authorType: 'user', authorId: undefined }));
    expect(badges()).toContain('Unknown');
    expect(badges()).not.toContain('User ');
    expect(screen.getByRole('img', { name: 'User Unknown' })).toBeInTheDocument();
    expect(document.querySelector('.tabler-icon-user')).not.toBeNull();
  });

  it('an agent reply with no authorId shows the agent badge with no "for" part', () => {
    show(reply({ authorType: 'agent', actId: AGENT, authorId: undefined }));
    expect(badges()).toContain('Agent 0190f0e0');
    expect(screen.queryByText('for')).toBeNull();
  });

  // Acceptance: no grape badge is left
  it('shows no grape badge', () => {
    show(reply({ authorType: 'agent', actId: AGENT }));
    expect(document.querySelector('[style*="grape"]')).toBeNull();
  });
});

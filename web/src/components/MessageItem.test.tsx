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
    // 47-U33: one warning text with an icon, and no badge
    expect(screen.queryByText('Sender not verified')).not.toBeInTheDocument();
    expect(document.querySelector('.tabler-icon-alert-triangle')).not.toBeNull();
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

  // 47-U9
  it('47-U9 a reply of a user shows a person label and no badge for the author', () => {
    show(reply({ authorType: 'user' }));
    expect(screen.getByText('User 0190f0e0')).toBeInTheDocument();
    expect(badges()).toEqual(['Sent']);
    expect(document.querySelector('.mantine-Avatar-root')).not.toBeNull();
  });

  // 47-U9
  it('47-U9 a reply of an agent for a user keeps the attribution badge', () => {
    show(reply({ authorType: 'agent', actId: AGENT }));
    const author = screen.getByText('for').parentElement!;
    expect(author).toHaveTextContent(/Agent 0190f0e0\s*for\s*User 0190f0e0/);
    expect(document.querySelector('.tabler-icon-robot')).not.toBeNull();
  });

  it('a reply with no authorType shows a user label', () => {
    show(reply({}));
    expect(screen.getByText('User 0190f0e0')).toBeInTheDocument();
  });

  it('a reply of the current user shows the name of the user', () => {
    show(reply({ authorType: 'user', authorId: 'test-user' }));
    expect(screen.getByText('Test User')).toBeInTheDocument();
  });

  it('a reply with no authorId shows the text "Unknown" and no ID', () => {
    show(reply({ authorType: 'user', authorId: undefined }));
    expect(screen.getByText('Unknown')).toBeInTheDocument();
    expect(screen.queryByText(/User /)).toBeNull();
  });

  it('an agent reply with no authorId shows the agent badge with no "for" part', () => {
    show(reply({ authorType: 'agent', actId: AGENT, authorId: undefined }));
    expect(badges()).toContain('Agent 0190f0e0');
    expect(screen.queryByText('for')).toBeNull();
  });

  // 47-U9 and 47-U33
  it('47-U9 labels and styles: a customer message and a reply differ by more than the color', () => {
    renderApp(
      <ul>
        <MessageItem message={messageOf({ kind: 'customer_email', senderVerified: true })} />
        <MessageItem message={reply({ authorType: 'user' })} />
      </ul>,
    );
    const items = screen.getAllByRole('listitem');
    expect(items[0]).toHaveAttribute('data-direction', 'inbound');
    expect(items[1]).toHaveAttribute('data-direction', 'outbound');
    expect(items[0]!.className).not.toBe(items[1]!.className);
    expect(items[0]).toHaveTextContent('Customer');
    expect(items[1]).toHaveTextContent('Reply');
  });

  // 47-U21
  it('47-U21 the author of a customer message is a person label with the customer name', () => {
    renderApp(
      <ul>
        <MessageItem
          message={messageOf({ kind: 'customer_email', senderVerified: true })}
          customer={{ id: '0190f0e0-0000-7000-8000-0000000000aa', name: 'Carla Customer' }}
        />
        <MessageItem message={messageOf({ kind: 'customer_email', senderVerified: true })} />
      </ul>,
    );
    expect(screen.getAllByText('Carla Customer')).toHaveLength(1);
    expect(screen.getAllByText('Customer')).toHaveLength(2);
  });

  // 47-U33
  it('47-U33 the delivery badge shows "Pending", "Accepted", "Sent", or "Failed"', () => {
    renderApp(
      <ul>
        {['pending', 'accepted', 'sent', 'failed'].map((state) => (
          <MessageItem key={state} message={reply({ deliveryStatus: state, id: state })} />
        ))}
      </ul>,
    );
    expect(badges()).toEqual(['Pending', 'Accepted', 'Sent', 'Failed']);
  });
});

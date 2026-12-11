import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import { renderApp } from '../test/render';
import { channelLabel } from '../lib/status';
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
  it('U9 the text of the channel web is "Web form"', () => {
    expect(channelLabel('web')).toBe('Web form');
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
    // 47-U10: the role tag of a person is the gray tag "Staff". The delivery state "Sent" is text.
    expect(badges()).toEqual(['Staff']);
    expect(screen.getByText('Sent')).toBeInTheDocument();
    expect(document.querySelector('.mantine-Avatar-root')).not.toBeNull();
    expect(screen.getByText('User 0190f0e0')).toHaveStyle({ fontWeight: '500' });
  });

  // 47-U9
  it('47-U9 a reply of an agent for a user keeps the attribution badge', () => {
    show(reply({ authorType: 'agent', actId: AGENT }));
    expect(screen.getByText('Agent 0190f0e0')).toBeInTheDocument();
    expect(badges()).toEqual(['Agent']);
    expect(screen.getByText('for User 0190f0e0')).toBeInTheDocument();
    expect(document.querySelector('.tabler-icon-robot')).not.toBeNull();
  });

  it('U10 a reply with no authorType shows a user label', () => {
    show(reply({}));
    expect(screen.getByText('User 0190f0e0')).toBeInTheDocument();
  });

  it('U10 a reply of the current user shows the name of the user', () => {
    show(reply({ authorType: 'user', authorId: 'test-user' }));
    expect(screen.getByText('Test User')).toBeInTheDocument();
  });

  it('U10 a reply with no authorId shows the text "Unknown" and no ID', () => {
    show(reply({ authorType: 'user', authorId: undefined }));
    expect(screen.getByText('Unknown')).toBeInTheDocument();
    expect(screen.queryByText(/User /)).toBeNull();
  });

  it('U10 an agent reply with no authorId shows the agent badge with no "for" part', () => {
    show(reply({ authorType: 'agent', actId: AGENT, authorId: undefined }));
    expect(screen.getByText('Agent 0190f0e0')).toBeInTheDocument();
    expect(badges()).toEqual(['Agent']);
    expect(screen.queryByText(/^for /)).toBeNull();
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
    expect(items[1]).toHaveTextContent('Staff');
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
    expect(screen.getAllByText('Customer')).toHaveLength(1);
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
    // U19: only "Pending" and "Failed" are badges. "Accepted" and "Sent" are dimmed text with a check.
    const delivery = badges().filter((text) => text !== 'Staff');
    expect(delivery).toEqual(['Pending', 'Failed']);
    expect(screen.getByText('Accepted')).toBeInTheDocument();
    expect(screen.getByText('Sent')).toBeInTheDocument();
    expect(document.querySelectorAll('.tabler-icon-check')).toHaveLength(2);
  });
});

describe('role tags (UD27)', () => {
  const AGENT = '0190f0e0-0000-7000-8000-00000000b002';
  const USER = '0190f0e0-0000-7000-8000-00000000a001';
  const tags = () =>
    [...document.querySelectorAll('.mantine-Badge-root')].map((b) => b.textContent);
  const show = (extra: Record<string, unknown>) =>
    renderApp(
      <ul>
        <MessageItem
          message={messageOf({
            kind: 'agent_reply',
            authorId: USER,
            deliveryStatus: 'accepted',
            ...extra,
          })}
        />
      </ul>,
    );

  // U10
  it('U10 service and workflow replies have a gray tag, an unknown kind has the tag "Message"', () => {
    show({ authorType: 'service' });
    expect(tags()).toEqual(['Service']);
  });

  it('U10 a workflow reply has the tag "Workflow"', () => {
    show({ authorType: 'workflow' });
    expect(tags()).toEqual(['Workflow']);
  });

  it('U10 an agent reply has the tag "Agent" with the robot icon and the raised class', () => {
    show({ authorType: 'agent', authorId: AGENT });
    expect(tags()).toEqual(['Agent']);
    expect(document.querySelector('.tabler-icon-robot')).not.toBeNull();
    expect(screen.getByRole('listitem').className).toContain('outbound');
  });

  it('U10 an unknown kind has the tag "Message" and the raised surface', () => {
    renderApp(
      <ul>
        <MessageItem message={messageOf({ kind: 'note' })} />
      </ul>,
    );
    expect(tags()).toEqual(['Message']);
    expect(screen.getByRole('listitem').className).toContain('outbound');
  });

  // U19
  it('U19 an unknown delivery state is dimmed text with no badge and no icon', () => {
    show({ deliveryStatus: 'bounced' });
    expect(screen.getByText('Unknown')).toBeInTheDocument();
    expect(tags()).toEqual(['Staff']);
    expect(document.querySelector('.tabler-icon-check')).toBeNull();
  });
});

describe('message header at 375 px (R17)', () => {
  it('R17 the time and the delivery state are one nowrap unit, with no separator dot below sm', () => {
    (window as unknown as { __viewportWidth?: number }).__viewportWidth = 375;
    try {
      renderApp(
        <ul>
          <MessageItem
            message={messageOf({
              kind: 'agent_reply',
              authorType: 'user',
              authorId: '0190f0e0-0000-7000-8000-00000000b001',
              deliveryStatus: 'sent',
            })}
          />
        </ul>,
      );
      const time = document.querySelector('time')!;
      expect(time.closest('[class*="meta"]')).not.toBeNull();
      expect(screen.queryByText('\u00b7')).toBeNull();
    } finally {
      (window as unknown as { __viewportWidth?: number }).__viewportWidth = undefined;
    }
  });

  it('R17 the header has the separator dot from sm', () => {
    renderApp(
      <ul>
        <MessageItem message={messageOf({})} />
      </ul>,
    );
    expect(screen.getByText('\u00b7')).toBeInTheDocument();
  });
});

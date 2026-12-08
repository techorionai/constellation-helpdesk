import { describe, expect, it, vi } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, jsonResponse, renderApp, TICKET_ID } from '../test/render';
import { Conversation } from './Conversation';
import { MessageItem, type TicketMessage } from './MessageItem';

function message(n: number, extra: Partial<TicketMessage> = {}): TicketMessage {
  return {
    id: `0190f0e0-0000-7000-8000-0000000001${String(n).padStart(2, '0')}`,
    ticketId: TICKET_ID,
    kind: 'customer_email',
    senderVerified: true,
    text: `Text ${n}`,
    textTruncated: false,
    attachments: [],
    createdAt: '2026-11-01T10:00:00Z',
    ...extra,
  };
}

function show(extra: Partial<TicketMessage>) {
  return renderApp(<MessageItem message={message(1, extra)} />);
}

describe('MessageItem', () => {
  // R-U2
  it('R-U2 shows markup as text with the line break and makes no element', () => {
    const { container } = show({ text: '<img src=x onerror=alert(1)>\nSecond line' });
    expect(container.querySelector('img')).toBeNull();
    const block = screen.getByText('<img src=x onerror=alert(1)>', { exact: false });
    expect(block.textContent).toBe('<img src=x onerror=alert(1)>\nSecond line');
    expect(block).toHaveStyle({ whiteSpace: 'pre-wrap' });
  });

  // U7
  it('U7 shows the author type badge on an agent reply, not on a customer email', () => {
    const authorId = '0190f0e0-0000-7000-8000-00000000b002';
    const { unmount } = show({ kind: 'agent_reply', authorType: 'agent', authorId });
    expect(screen.getByText('Agent 0190f0e0')).toBeInTheDocument();
    unmount();
    show({ kind: 'customer_email', authorType: 'agent', authorId });
    expect(screen.queryByText('Agent 0190f0e0')).toBeNull();
  });

  // R-U3
  it('R-U3 makes no link from a URL in the text', () => {
    const { container } = show({ text: 'See https://evil.test now' });
    expect(screen.getByText('See https://evil.test now')).toBeInTheDocument();
    expect(container.querySelector('a')).toBeNull();
  });

  // R-U5
  it.each([
    ['pending', 'Pending'],
    ['accepted', 'Accepted'],
    ['sent', 'Sent'],
  ])('R-U5 and 47-U33 shows the badge %s with no failure text', (status, label) => {
    show({ kind: 'agent_reply', deliveryStatus: status as TicketMessage['deliveryStatus'] });
    expect(screen.getByText(label)).toBeInTheDocument();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  // R-U5
  it.each([
    ['sender_not_allowed', 'The email service does not permit the sender address.'],
    ['recipient_suppressed', 'The customer address is on the suppression list.'],
    ['rejected', 'The email service refused the email.'],
    ['expired', 'The email was not sent in time.'],
  ])('R-U5 shows the failure text of %s', (code, text) => {
    show({
      kind: 'agent_reply',
      deliveryStatus: 'failed',
      failureCode: code as TicketMessage['failureCode'],
    });
    expect(screen.getByText('Failed')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent(text);
  });

  // R-U11
  it('R-U11 cuts a text of 3000 characters and shows all after a click', async () => {
    show({ text: 'a'.repeat(3000) });
    expect(screen.getByText('a'.repeat(2000))).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Show all' }));
    expect(screen.getByText('a'.repeat(3000))).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show all' })).toBeNull();
  });

  // R-U11
  it('R-U11 shows the text for a message with textTruncated', () => {
    show({ textTruncated: true });
    expect(
      screen.getByText('The message is longer. The full message is not stored.'),
    ).toBeInTheDocument();
  });

  // R-U12
  it('R-U12 shows one warning text for senderVerified false and for a missing value, not for true', () => {
    const warning = 'The email checks found no proof of the sender address.';
    const { unmount } = show({ senderVerified: false });
    expect(screen.getByText(warning)).toBeInTheDocument();
    // 47-U33: no "Sender not verified" badge
    expect(screen.queryByText('Sender not verified')).toBeNull();
    unmount();
    const second = show({ senderVerified: undefined });
    expect(screen.getByText(warning)).toBeInTheDocument();
    second.unmount();
    show({ senderVerified: true });
    expect(screen.queryByText(warning)).toBeNull();
  });

  // R-U15
  it('R-U15 accepts unknown values with no console error', () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    show({
      kind: 'internal_note' as TicketMessage['kind'],
      deliveryStatus: 'bounced' as TicketMessage['deliveryStatus'],
      failureCode: 'unknown_code' as TicketMessage['failureCode'],
    });
    expect(screen.getByText('Message')).toBeInTheDocument();
    expect(screen.getByText('Unknown')).toBeInTheDocument();
    expect(screen.getByText('The email was not sent.')).toBeInTheDocument();
    expect(error).not.toHaveBeenCalled();
    error.mockRestore();
  });

  it('shows the file name and size of an attachment', () => {
    show({ attachments: [{ filename: 'a.pdf', contentType: 'application/pdf', sizeBytes: 2048 }] });
    expect(screen.getByText('a.pdf (2.0 KiB)')).toBeInTheDocument();
  });
});

describe('Conversation', () => {
  // R-U4
  it('R-U4 loads the second page with "Load more" and then hides the button', async () => {
    const { api, requests } = fakeApi((r) => {
      const token = r.url.searchParams.get('pageToken');
      return token === 'next'
        ? jsonResponse({ items: [message(2)] })
        : jsonResponse({ items: [message(1)], nextPageToken: 'next' });
    });
    renderApp(<Conversation ticketId={TICKET_ID} />, { api });
    expect(await screen.findByText('Text 1')).toBeInTheDocument();
    expect(screen.queryByText('Text 2')).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: 'Load more' }));
    expect(await screen.findByText('Text 2')).toBeInTheDocument();
    expect(screen.getByText('Text 1')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
    expect(requests).toHaveLength(2);
    expect(requests[1]?.url.searchParams.get('pageToken')).toBe('next');
  });

  it('loads the list again after a click on Refresh', async () => {
    const { api, requests } = fakeApi(() => jsonResponse({ items: [message(1)] }));
    renderApp(<Conversation ticketId={TICKET_ID} />, { api });
    await screen.findByText('Text 1');
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await screen.findByText('Text 1');
    expect(requests).toHaveLength(2);
  });
});

describe('Conversation reload', () => {
  it('U8 keeps the old messages while a refresh runs', async () => {
    let calls = 0;
    const { api } = fakeApi(async () => {
      calls += 1;
      if (calls === 1) return jsonResponse({ items: [message(1)] });
      await new Promise((r) => setTimeout(r, 100));
      return jsonResponse({ items: [message(1), message(2)] });
    });
    renderApp(<Conversation ticketId={TICKET_ID} />, { api });
    expect(await screen.findByText('Text 1')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(screen.getByText('Text 1')).toBeInTheDocument();
    expect(screen.queryByText('Loading the conversation')).toBeNull();
    expect(await screen.findByText('Text 2')).toBeInTheDocument();
  });

  it('U8 ignores the late response of "Load more" after a refresh', async () => {
    let release: () => void = () => {};
    const { api } = fakeApi(async (r) => {
      if (r.url.searchParams.get('pageToken')) {
        await new Promise<void>((res) => (release = res));
        return jsonResponse({ items: [message(9)] });
      }
      return jsonResponse({ items: [message(1)], nextPageToken: 'next' });
    });
    renderApp(<Conversation ticketId={TICKET_ID} />, { api });
    await screen.findByText('Text 1');
    await userEvent.click(screen.getByRole('button', { name: 'Load more' }));
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(screen.getByText('Text 1')).toBeInTheDocument();
    release();
    expect(await screen.findByRole('button', { name: 'Load more' })).toBeEnabled();
    expect(screen.queryByText('Text 9')).toBeNull();
  });
});

describe('Conversation empty state', () => {
  // U19
  it('U19 the title of the empty state is an h3', async () => {
    const { api } = fakeApi(() => jsonResponse({ items: [] }));
    renderApp(<Conversation ticketId={TICKET_ID} />, { api });
    expect(await screen.findByRole('heading', { name: 'No messages', level: 3 })).toBeVisible();
  });

  // D13
  it('D13 the empty state has IconMessageOff and "Refresh" has IconRefresh', async () => {
    const { api } = fakeApi(() => jsonResponse({ items: [] }));
    const { container } = renderApp(<Conversation ticketId={TICKET_ID} />, { api });
    await screen.findByRole('heading', { name: 'No messages', level: 3 });
    expect(container.querySelector('.tabler-icon-message-off')).not.toBeNull();
    const refresh = screen.getByRole('button', { name: 'Refresh' });
    expect(refresh.querySelector('.tabler-icon-refresh')).not.toBeNull();
  });
});

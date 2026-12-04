import { beforeEach, describe, expect, it, vi } from 'vitest';
import { notifications } from '@mantine/notifications';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createApi } from '../api/client';
import { messageKeys } from '../api/messages';
import { ticketKeys } from '../api/tickets';
import {
  fakeApi,
  jsonResponse,
  problemResponse,
  renderApp,
  testQueryClient,
  TICKET_ID,
} from '../test/render';
import { ReplyForm } from './ReplyForm';

const accepted = () =>
  jsonResponse(
    {
      id: '0190f0e0-0000-7000-8000-000000000199',
      ticketId: TICKET_ID,
      kind: 'agent_reply',
      text: 'x',
      textTruncated: false,
      attachments: [],
      deliveryStatus: 'pending',
      createdAt: '2026-11-01T10:00:00Z',
    },
    202,
  );

function setup(handler: Parameters<typeof fakeApi>[0]) {
  const { api, requests } = fakeApi(handler);
  const queryClient = testQueryClient();
  const invalidate = vi.spyOn(queryClient, 'invalidateQueries');
  renderApp(<ReplyForm ticketId={TICKET_ID} />, { api, queryClient });
  // The form shows the notification after each 202.
  const sent = () => screen.queryAllByText('Reply sent').length;
  return { requests, invalidate, sent };
}

const box = () => screen.getByRole('textbox', { name: 'Reply' });
const send = () => screen.getByRole('button', { name: 'Send reply' });
async function typeText(value: string) {
  await userEvent.clear(box());
  await userEvent.click(box());
  await userEvent.paste(value);
}

describe('ReplyForm', () => {
  // R-U7
  it('R-U7 disables the button for an empty text and shows the length error', async () => {
    const { requests } = setup(accepted);
    expect(send()).toBeDisabled();
    await typeText('a'.repeat(65537));
    await userEvent.click(send());
    expect(await screen.findByText('The reply has a maximum of 65536 characters.')).toBeVisible();
    expect(requests).toHaveLength(0);
  });

  // R-U7
  it('R-U7 sends one request for a double click', async () => {
    const { requests } = setup(async () => {
      await new Promise((r) => setTimeout(r, 50));
      return accepted();
    });
    await typeText('Hello');
    await userEvent.dblClick(send());
    await waitFor(() => expect(box()).toHaveValue(''));
    expect(requests).toHaveLength(1);
  });

  // R-U8, U7
  it('U7 clears the form, shows "Reply sent", and loads the messages and the ticket again', async () => {
    const { requests, invalidate } = setup(accepted);
    await typeText('Hello\nWorld');
    await userEvent.click(send());
    expect(await screen.findByText('Reply sent')).toBeInTheDocument();
    expect(box()).toHaveValue('');
    expect(invalidate).toHaveBeenCalledWith({ queryKey: messageKeys.list(TICKET_ID) });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ticketKeys.detail(TICKET_ID) });
    expect(requests[0]?.method).toBe('POST');
    expect(requests[0]?.url.pathname).toBe(`/v1/tickets/${TICKET_ID}/replies`);
    expect(requests[0]?.body).toEqual({ text: 'Hello\nWorld' });
  });

  // R-U9
  it('R-U9 shows the text of a 409 ticket_closed and no notification', async () => {
    const { sent } = setup(() => problemResponse(409, 'ticket_closed'));
    await typeText('Hello');
    await userEvent.click(send());
    expect(await screen.findByText('This ticket is closed.')).toBeInTheDocument();
    expect(sent()).toBe(0);
  });

  // R-U9
  it('R-U9 keeps the text for a 409 idempotency_request_in_progress', async () => {
    setup(() => problemResponse(409, 'idempotency_request_in_progress'));
    await typeText('Hello');
    await userEvent.click(send());
    expect(await screen.findByText('The reply is in progress. Try again.')).toBeInTheDocument();
    expect(box()).toHaveValue('Hello');
  });

  // R-U9
  it('R-U9 shows the role text for a 403', async () => {
    setup(() => problemResponse(403, 'insufficient_scope'));
    await typeText('Hello');
    await userEvent.click(send());
    expect(await screen.findByText('Your role does not permit this action.')).toBeInTheDocument();
  });
});

describe('ReplyForm while a send runs', () => {
  it('disables the text area during the send', async () => {
    setup(async () => {
      await new Promise((r) => setTimeout(r, 50));
      return accepted();
    });
    await typeText('Hello');
    await userEvent.click(send());
    await waitFor(() => expect(box()).toBeDisabled());
    await waitFor(() => expect(box()).toBeEnabled());
  });
});

describe('ReplyForm idempotency key', () => {
  /** Record the Idempotency-Key header of each request. */
  function keyed(responses: Array<() => Response | Promise<Response>>) {
    const keys: Array<string | null> = [];
    let n = 0;
    const fake: typeof fetch = async (input) => {
      const request = input as Request;
      keys.push(request.headers.get('Idempotency-Key'));
      const respond = responses[Math.min(n, responses.length - 1)]!;
      n += 1;
      return respond();
    };
    return { fake, keys };
  }

  function render(fake: typeof fetch) {
    renderApp(<ReplyForm ticketId={TICKET_ID} />, { api: createApi(fake, 'http://localhost') });
  }

  /** Wait for the notification of the reply number `n` and close the notifications. */
  async function sentReply(n: number) {
    await waitFor(() => expect(screen.getAllByText('Reply sent')).toHaveLength(1));
    sentCount += 1;
    expect(sentCount).toBe(n);
    notifications.clean();
    await waitFor(() => expect(screen.queryByText('Reply sent')).toBeNull());
  }
  let sentCount = 0;
  beforeEach(() => {
    sentCount = 0;
  });

  // R-U13
  it('R-U13 keeps the key for a retry, changes it for a new text and after a 202', async () => {
    const { fake, keys } = keyed([
      () => {
        throw new TypeError('network');
      },
      () => accepted(),
      () => accepted(),
      () => accepted(),
    ]);
    render(fake);
    await typeText('Hello');
    await userEvent.click(send());
    await screen.findByRole('button', { name: 'Send reply' });
    await waitFor(() => expect(send()).toBeEnabled());
    expect(box()).toHaveValue('Hello');
    // Retry of the same text.
    await userEvent.click(send());
    await sentReply(1);
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    // The same text again after the 202 is a new reply with a new key.
    await typeText('Hello');
    await userEvent.click(send());
    await sentReply(2);
    expect(keys[2]).toBeTruthy();
    expect(keys[2]).not.toBe(keys[1]);
  });

  // R-U13
  it('R-U13 makes a new key when the text changes after an error', async () => {
    const { fake, keys } = keyed([() => problemResponse(503, 'unavailable'), accepted]);
    render(fake);
    await typeText('Hello');
    await userEvent.click(send());
    await screen.findByText('Problem unavailable');
    await typeText('Hello again');
    await userEvent.click(send());
    await sentReply(1);
    expect(keys[1]).not.toBe(keys[0]);
  });

  // R-U9
  it('R-U9 sends the same key on the retry after a 409 idempotency_request_in_progress', async () => {
    const { fake, keys } = keyed([
      () => problemResponse(409, 'idempotency_request_in_progress'),
      accepted,
    ]);
    render(fake);
    await typeText('Hello');
    await userEvent.click(send());
    await screen.findByText('The reply is in progress. Try again.');
    await userEvent.click(send());
    await sentReply(1);
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
  });

  // R-U16
  it('R-U16 keeps the key after a 503 and makes a new key after a 422 idempotency_key_reused', async () => {
    const { fake, keys } = keyed([
      () => problemResponse(503, 'unavailable'),
      () => problemResponse(422, 'idempotency_key_reused'),
      () => accepted(),
    ]);
    render(fake);
    await typeText('Hello');
    await userEvent.click(send());
    await screen.findByText('Problem unavailable');
    expect(box()).toHaveValue('Hello');
    await userEvent.click(send());
    await screen.findByText('Problem idempotency_key_reused');
    expect(keys[1]).toBe(keys[0]);
    await userEvent.click(send());
    await sentReply(1);
    expect(keys[2]).not.toBe(keys[1]);
  });
});

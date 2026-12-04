import { describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axeCheck, fakeApi, jsonResponse, problemResponse, renderApp } from '../test/render';
import type { Recorded } from '../test/render';
import { SupportFormPage } from './SupportFormPage';

const FUTURE = Math.floor(Date.now() / 1000) + 600;

function challengeOf(n: number, extra: Record<string, unknown> = {}) {
  return {
    algorithm: 'SHA-256',
    challenge: `${n}`.repeat(64).slice(0, 64),
    maxnumber: 1000,
    salt: `salt${n}?expires=${FUTURE}`,
    signature: 'f'.repeat(64),
    ...extra,
  };
}

const ACCEPTED = () => new Response(null, { status: 202, headers: { 'Content-Length': '0' } });

/** A server that gives numbered challenges and answers each submission with `onSubmit`. */
function server(onSubmit: (request: Recorded, n: number) => Response, challenge = challengeOf) {
  let challenges = 0;
  let submissions = 0;
  return fakeApi((request) => {
    if (request.url.pathname.endsWith('/challenges')) return jsonResponse(challenge(++challenges));
    return onSubmit(request, ++submissions);
  });
}

const solver = () => vi.fn().mockResolvedValue(7);

async function fill(email = 'visitor@example.com') {
  await userEvent.type(screen.getByLabelText('Name'), 'Vera Visitor');
  await userEvent.type(screen.getByLabelText('Email'), email);
  await userEvent.type(screen.getByLabelText('Subject'), 'Printer problem');
  await userEvent.type(screen.getByLabelText('Request'), 'The printer does not work.');
}

const send = () => userEvent.click(screen.getByRole('button', { name: 'Send' }));
const challengeCount = (requests: Recorded[]) =>
  requests.filter((r) => r.url.pathname.endsWith('/challenges')).length;
const submissionsOf = (requests: Recorded[]) =>
  requests.filter((r) => r.url.pathname.endsWith('/submissions'));

describe('SupportFormPage', () => {
  // U13
  it('U13 a 202 with no body shows the success text and clears the form', async () => {
    const { api, requests } = server(ACCEPTED);
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await fill();
    await send();
    expect(
      await screen.findByText('We received your request. We will reply by email.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toHaveValue('');
    expect(screen.getByLabelText('Request')).toHaveValue('');
    const body = submissionsOf(requests)[0]!.body as Record<string, string>;
    expect(body).toMatchObject({
      name: 'Vera Visitor',
      email: 'visitor@example.com',
      subject: 'Printer problem',
      text: 'The printer does not work.',
      website: '',
    });
    expect(JSON.parse(atob(body.proof!))).toMatchObject({
      number: 7,
      salt: 'salt1?expires=' + FUTURE,
    });
  });

  // U5
  it('U5 checks the limits before the send', async () => {
    const { api, requests } = server(ACCEPTED);
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await userEvent.type(screen.getByLabelText('Email'), 'not an email');
    await send();
    expect(await screen.findByText('Enter a name.')).toBeInTheDocument();
    expect(screen.getByText('Enter a valid email address.')).toBeInTheDocument();
    expect(screen.getByText('Enter a subject.')).toBeInTheDocument();
    expect(screen.getByText('Enter a text.')).toBeInTheDocument();
    expect(submissionsOf(requests)).toHaveLength(0);
  });

  // U6
  it('U15 U6 the hidden field is out of the tab order, has aria-hidden, and the page has no axe violation', async () => {
    const { api } = server(ACCEPTED);
    const { container } = renderApp(<SupportFormPage solver={solver()} />, { api });
    const hidden = screen.getByLabelText('Leave this field empty', { selector: 'input' });
    expect(hidden).toHaveAttribute('tabindex', '-1');
    expect(hidden).toHaveAttribute('autocomplete', 'off');
    expect(hidden.closest('[aria-hidden="true"]')).not.toBeNull();
    expect(await axeCheck(container)).toHaveNoViolations();
  });

  // U7
  it.each([
    [404, 'web_form_disabled', 'The request form is not available.'],
    [429, 'rate_limited', 'Too many requests. Try again later.'],
    [413, 'content_too_large', 'The text is too long.'],
    [415, 'unsupported_media_type', 'The service is not available. Try again later.'],
    [500, 'internal', 'The service is not available. Try again later.'],
    [503, 'unavailable', 'The service is not available. Try again later.'],
  ])('U7 the submission gives %i %s', async (status, code, expected) => {
    const { api } = server(() => problemResponse(status, code));
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await fill();
    await send();
    expect(await screen.findByText(expected)).toBeInTheDocument();
  });

  // U7
  it('U7 a network error on the send gives the service text', async () => {
    const { api } = server(() => {
      throw new TypeError('network');
    });
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await fill();
    await send();
    expect(
      await screen.findByText('The service is not available. Try again later.'),
    ).toBeInTheDocument();
  });

  // U7
  it.each([429, 503])('U7 the challenge gives %i', async (status) => {
    const { api } = fakeApi(() =>
      problemResponse(status, status === 429 ? 'rate_limited' : 'unavailable'),
    );
    renderApp(<SupportFormPage solver={solver()} />, { api });
    const expected =
      status === 429
        ? 'Too many requests. Try again later.'
        : 'The service is not available. Try again later.';
    expect(await screen.findByText(expected)).toBeInTheDocument();
  });

  // U7
  it('U7 the challenge gives 404 and the page shows no form', async () => {
    const { api } = fakeApi(() => problemResponse(404, 'web_form_disabled'));
    renderApp(<SupportFormPage solver={solver()} />, { api });
    expect(await screen.findByText('The request form is not available.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Send' })).not.toBeInTheDocument();
  });

  // U7
  it('U7 a validation error of the email is on the field and one of the proof is in the general text', async () => {
    const { api } = server(() =>
      problemResponse(422, 'validation_failed', {
        errors: [
          { field: '/email', code: 'invalid_value', message: 'The address is not valid.' },
          { field: '/proof', code: 'required', message: 'The proof is required.' },
        ],
      }),
    );
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await fill();
    await send();
    expect(await screen.findByText('The address is not valid.')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('The proof is required.');
    expect(screen.getByLabelText('Email')).toHaveAttribute('aria-invalid', 'true');
  });

  // U8
  it('U8 invalid_proof gives one retry with a new challenge, then the success text', async () => {
    const { api, requests } = server((_request, n) =>
      n === 1 ? problemResponse(422, 'invalid_proof') : ACCEPTED(),
    );
    const solve = solver();
    renderApp(<SupportFormPage solver={solve} />, { api });
    await fill();
    await send();
    expect(
      await screen.findByText('We received your request. We will reply by email.'),
    ).toBeInTheDocument();
    expect(submissionsOf(requests)).toHaveLength(2);
    expect(solve).toHaveBeenCalledTimes(challengeCount(requests));
    const proofs = submissionsOf(requests).map((r) => (r.body as { proof: string }).proof);
    expect(proofs[0]).not.toBe(proofs[1]);
  });

  // U8
  it('U8 two invalid_proof answers show the check text', async () => {
    const { api, requests } = server(() => problemResponse(422, 'invalid_proof'));
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await fill();
    await send();
    expect(await screen.findByText('The check failed. Try again.')).toBeInTheDocument();
    expect(submissionsOf(requests)).toHaveLength(2);
  });

  // U4
  it('U4 a solver that finds no number shows the check text', async () => {
    const { api, requests } = server(ACCEPTED);
    const failing = vi.fn().mockRejectedValue(new Error('no number'));
    renderApp(<SupportFormPage solver={failing} />, { api });
    await fill();
    await send();
    expect(await screen.findByText('The check failed. Try again.')).toBeInTheDocument();
    expect(submissionsOf(requests)).toHaveLength(0);
  });

  // R5
  it('R5 stops the solver when the page unmounts', async () => {
    const { api, requests } = server(ACCEPTED);
    const signals: AbortSignal[] = [];
    const solve = vi.fn((_input: unknown, signal?: AbortSignal) => {
      if (signal) signals.push(signal);
      return new Promise<number>(() => {});
    });
    const { unmount } = renderApp(<SupportFormPage solver={solve} />, { api });
    await waitFor(() => expect(challengeCount(requests)).toBe(1));
    await waitFor(() => expect(signals.length).toBeGreaterThan(0));
    const last = signals[signals.length - 1]!;
    expect(last.aborted).toBe(false);
    unmount();
    expect(last.aborted).toBe(true);
  });

  // U10
  it('U10 an algorithm that the page cannot compute starts no worker', async () => {
    const { api } = server(ACCEPTED, (n) => challengeOf(n, { algorithm: 'SHA-512' }));
    const solve = solver();
    renderApp(<SupportFormPage solver={solve} />, { api });
    expect(
      await screen.findByText('The request form is not available. Try again later.'),
    ).toBeInTheDocument();
    expect(solve).not.toHaveBeenCalled();
  });

  // U12
  it('U12 asks for a new challenge after a 202 and before a send with an expired salt', async () => {
    const past = Math.floor(Date.now() / 1000) - 60;
    const { api, requests } = server(ACCEPTED, (n) =>
      challengeOf(n, { salt: n === 3 ? `salt${n}?expires=${past}` : `salt${n}?expires=${FUTURE}` }),
    );
    renderApp(<SupportFormPage solver={solver()} />, { api });
    await waitFor(() => expect(challengeCount(requests)).toBe(1));
    await fill();
    await send();
    await screen.findByText('We received your request. We will reply by email.');
    // The first 202 gave the second challenge. The third challenge has an expired salt.
    await waitFor(() => expect(challengeCount(requests)).toBe(2));
    await fill('second@example.com');
    await send();
    await waitFor(() => expect(submissionsOf(requests)).toHaveLength(2));
    const salts = submissionsOf(requests).map(
      (r) => JSON.parse(atob((r.body as { proof: string }).proof)).salt as string,
    );
    expect(salts[0]).toContain('salt1');
    expect(salts[1]).toContain('salt2');
    // After the second 202 the page asks for the challenge 3, which has an expired salt.
    await waitFor(() => expect(challengeCount(requests)).toBe(3));
    await fill('third@example.com');
    await send();
    await waitFor(() => expect(submissionsOf(requests)).toHaveLength(3));
    const third = JSON.parse(atob((submissionsOf(requests)[2]!.body as { proof: string }).proof));
    expect(third.salt).toContain('salt4');
  });

  // U12
  it('U12 shows the result texts on the page and no notification, and the hidden field has no style', async () => {
    const { api } = server((_request, n) =>
      n === 1
        ? problemResponse(422, 'invalid_proof')
        : n === 2
          ? ACCEPTED()
          : problemResponse(422, 'validation_failed', {
              errors: [{ field: '/name', code: 'x', message: 'The name is bad.' }],
            }),
    );
    renderApp(<SupportFormPage solver={solver()} />, { api });
    const hidden = screen.getByLabelText('Leave this field empty', { selector: 'input' });
    const box = hidden.closest('[aria-hidden="true"]');
    expect(box).not.toBeNull();
    expect(box).not.toHaveAttribute('style');
    expect(box).toHaveClass('honeypot');
    expect(hidden).toHaveAttribute('tabindex', '-1');
    await fill();
    await send();
    // The first answer is invalid_proof. The page retries one time and gets the 202.
    expect(
      await screen.findByText('We received your request. We will reply by email.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Subject')).toHaveValue('');
    await fill();
    await send();
    expect(await screen.findByText('The name is bad.')).toBeInTheDocument();
    expect(screen.getByLabelText('Name')).toHaveAttribute('aria-invalid', 'true');
    expect(document.querySelector('.mantine-Notification-root')).toBeNull();
  });
});

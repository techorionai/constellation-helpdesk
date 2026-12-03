import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Button, Container, Stack, Text, TextInput, Textarea, Title } from '@mantine/core';
import type { Api } from '../api/client';
import type { FormErrors } from '../api/problemToForm';
import {
  ALGORITHM,
  CHECK_FAILED_TEXT,
  NOT_AVAILABLE_LATER_TEXT,
  SERVICE_DOWN_TEXT,
  SUCCESS_TEXT,
  canDigest,
  errorToForm,
  fetchChallenge,
  isExpired,
  makeProof,
  submitForm,
  type WebFormChallenge,
} from '../api/webForm';
import { checkEmail, checkName, checkRequestText, checkSubject, compact } from '../forms/validate';
import { runSolver } from '../workers/runSolver';
import type { SolverInput } from '../workers/solve';

/** Finds the `number` of a challenge. The default runs in a Web Worker. */
export type Solver = (input: SolverInput, signal?: AbortSignal) => Promise<number>;

interface Prepared {
  challenge: WebFormChallenge;
  solved: Promise<number>;
}

type Preparation = { ok: true; prepared: Prepared } | { ok: false; text: string; closed: boolean };

/** Ask for a challenge and start the solver (D2). */
async function prepare(api: Api, solver: Solver, signal: AbortSignal): Promise<Preparation> {
  if (!canDigest()) return { ok: false, text: SERVICE_DOWN_TEXT, closed: false };
  const result = await fetchChallenge(api);
  if (!result.ok) {
    return {
      ok: false,
      text: errorToForm(result.problem).text ?? SERVICE_DOWN_TEXT,
      closed: result.problem.status === 404,
    };
  }
  const challenge = result.data;
  if (challenge.algorithm !== ALGORITHM) {
    return { ok: false, text: NOT_AVAILABLE_LATER_TEXT, closed: false };
  }
  const solved = solver(challenge, signal);
  // The send awaits the result. This line stops an unhandled rejection before that.
  solved.catch(() => {});
  return { ok: true, prepared: { challenge, solved } };
}

/**
 * After an error with one of these statuses, the service did not use the challenge, so the page
 * keeps it. The status 422 is only for `validation_failed` (the proof check comes after it).
 */
function keepsChallenge(status: number, code: string | undefined): boolean {
  return status === 413 || status === 415 || (status === 422 && code === 'validation_failed');
}

/**
 * The public request form (D1 to D5). It needs no login. The page asks for a challenge when it
 * opens and solves it in a Web Worker while the visitor types.
 */
export function SupportFormPage({ api, solver = runSolver }: { api: Api; solver?: Solver }) {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [subject, setSubject] = useState('');
  const [text, setText] = useState('');
  const [website, setWebsite] = useState('');
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [sending, setSending] = useState(false);
  const [done, setDone] = useState(false);
  const [closed, setClosed] = useState<string | null>(null);
  const slot = useRef<Promise<Preparation> | null>(null);

  const stop = useRef<AbortController | null>(null);

  function renew(): Promise<Preparation> {
    // Stop the solver of the replaced challenge (R5).
    stop.current?.abort();
    const controller = new AbortController();
    stop.current = controller;
    const next = prepare(api, solver, controller.signal);
    slot.current = next;
    return next;
  }

  useEffect(() => {
    // Ask only once, also in StrictMode.
    if (slot.current !== null) return;
    void renew().then((result) => {
      if (result.ok) return;
      if (result.closed) setClosed(result.text);
      else setErrors({ fields: {}, text: result.text });
    });
    return () => {
      // Stop the worker when the page unmounts. Clear the slot, so StrictMode asks again.
      stop.current?.abort();
      stop.current = null;
      slot.current = null;
    };
    // The page asks one time, when it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** The current challenge. A missing, failed, or expired challenge gets a new one (D2). */
  async function current(): Promise<Preparation> {
    const first = await (slot.current ?? renew());
    if (first.ok && !isExpired(first.prepared.challenge)) return first;
    return renew();
  }

  const clientErrors = compact({
    name: checkName(name),
    email: checkEmail(email),
    subject: checkSubject(subject),
    text: checkRequestText(text),
  });

  async function send(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (Object.keys(clientErrors).length > 0) return;
    setSending(true);
    setErrors(null);
    setDone(false);
    const fields = { name, email, subject, text, website };
    let retried = false;
    for (;;) {
      const preparation = await current();
      if (!preparation.ok) {
        if (preparation.closed) setClosed(preparation.text);
        else setErrors({ fields: {}, text: preparation.text });
        break;
      }
      let number: number;
      try {
        number = await preparation.prepared.solved;
      } catch {
        void renew();
        setErrors({ fields: {}, text: CHECK_FAILED_TEXT });
        break;
      }
      const result = await submitForm(
        api,
        fields,
        makeProof(preparation.prepared.challenge, number),
      );
      if (result.ok) {
        setDone(true);
        setName('');
        setEmail('');
        setSubject('');
        setText('');
        setWebsite('');
        setShown(false);
        void renew();
        break;
      }
      const { problem } = result;
      if (problem.status === 422 && problem.code === 'invalid_proof') {
        void renew();
        if (!retried) {
          retried = true;
          continue;
        }
        setErrors({ fields: {}, text: CHECK_FAILED_TEXT });
        break;
      }
      if (problem.status === 404) setClosed(errorToForm(problem).text ?? '');
      else setErrors(errorToForm(problem));
      if (!keepsChallenge(problem.status, problem.code)) void renew();
      break;
    }
    setSending(false);
  }

  const fieldError = (field: string) =>
    (shown ? clientErrors[field] : undefined) ?? errors?.fields[field];

  return (
    <Container component="main" size="xs" py="xl">
      <Stack>
        <Title order={1}>Contact support</Title>
        {closed !== null ? (
          <Text role="alert">{closed}</Text>
        ) : (
          <form onSubmit={(e) => void send(e)} noValidate aria-label="Request form">
            <Stack>
              {done ? (
                <Text role="status" c="green">
                  {SUCCESS_TEXT}
                </Text>
              ) : null}
              <TextInput
                label="Name"
                autoComplete="name"
                value={name}
                onChange={(e) => setName(e.currentTarget.value)}
                error={fieldError('name')}
              />
              <TextInput
                label="Email"
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.currentTarget.value)}
                error={fieldError('email')}
              />
              <TextInput
                label="Subject"
                value={subject}
                onChange={(e) => setSubject(e.currentTarget.value)}
                error={fieldError('subject')}
              />
              <Textarea
                label="Request"
                value={text}
                onChange={(e) => setText(e.currentTarget.value)}
                error={fieldError('text')}
                rows={6}
              />
              {/* D3: the hidden field. A person does not see it. A bot fills it. */}
              <div
                aria-hidden="true"
                style={{
                  position: 'absolute',
                  left: '-10000px',
                  width: 1,
                  height: 1,
                  overflow: 'hidden',
                }}
              >
                <TextInput
                  label="Leave this field empty"
                  name="website"
                  tabIndex={-1}
                  autoComplete="off"
                  value={website}
                  onChange={(e) => setWebsite(e.currentTarget.value)}
                />
              </div>
              {errors?.text ? (
                <Text role="alert" c="red">
                  {errors.text}
                </Text>
              ) : null}
              {sending ? <Text role="status">Checking your request.</Text> : null}
              <Button type="submit" loading={sending}>
                Send
              </Button>
            </Stack>
          </form>
        )}
      </Stack>
    </Container>
  );
}

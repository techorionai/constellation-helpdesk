import { useEffect, useRef, useState } from 'react';
import { Box, Button, Container, Stack, Text, TextInput, Textarea, Title } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { useMutation } from '@tanstack/react-query';
import { useHelpdeskApi } from '../api/ApiContext';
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
  type PublicResult,
  type SubmitFields,
  type WebFormChallenge,
} from '../api/webForm';
import { webFormSchema, type WebFormValues } from '../forms/schemas';
import { runSolver } from '../workers/runSolver';
import type { SolverInput } from '../workers/solve';
import classes from './SupportFormPage.module.css';
import { usePageTitle } from '../lib/pageTitle';

/** Finds the `number` of a challenge. The default runs in a Web Worker. */
export type Solver = (input: SolverInput, signal?: AbortSignal) => Promise<number>;

interface Prepared {
  challenge: WebFormChallenge;
  solved: Promise<number>;
}

type Preparation = { ok: true; prepared: Prepared } | { ok: false; text: string; closed: boolean };

/** Ask for a challenge and start the solver (D2). */
async function prepare(
  ask: () => Promise<PublicResult<WebFormChallenge>>,
  solver: Solver,
  signal: AbortSignal,
): Promise<Preparation> {
  if (!canDigest()) return { ok: false, text: SERVICE_DOWN_TEXT, closed: false };
  const result = await ask();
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
export function SupportFormPage({ solver = runSolver }: { solver?: Solver }) {
  usePageTitle('Contact support');
  const api = useHelpdeskApi();
  // The two requests use `useMutation`. The page does not show a notification (D12).
  const challenge = useMutation({ mutationFn: () => fetchChallenge(api) });
  const submission = useMutation({
    mutationFn: ({ fields, proof }: { fields: SubmitFields; proof: string }) =>
      submitForm(api, fields, proof),
  });
  const form = useForm<WebFormValues>({
    mode: 'uncontrolled',
    initialValues: { name: '', email: '', subject: '', text: '', website: '' },
    validate: schemaResolver(webFormSchema, { sync: true }),
    validateInputOnBlur: true,
  });
  const [errors, setErrorState] = useState<FormErrors | null>(null);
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
    const next = prepare(challenge.mutateAsync, solver, controller.signal);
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

  /** Show the errors: the field errors on the form, the general text above the button. */
  function setErrors(next: FormErrors | null) {
    setErrorState(next);
    if (next && Object.keys(next.fields).length > 0) form.setErrors(next.fields);
  }

  async function send(fields: WebFormValues) {
    setSending(true);
    setErrors(null);
    setDone(false);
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
      const result = await submission.mutateAsync({
        fields,
        proof: makeProof(preparation.prepared.challenge, number),
      });
      if (result.ok) {
        setDone(true);
        form.reset();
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

  return (
    <Container component="main" size="xs" py="xl">
      <Stack>
        <Title order={1}>Contact support</Title>
        {closed !== null ? (
          <Text role="alert">{closed}</Text>
        ) : (
          <form
            onSubmit={form.onSubmit((values) => void send(values))}
            noValidate
            aria-label="Request form"
          >
            <Stack>
              {done ? (
                <Text role="status" c="green">
                  {SUCCESS_TEXT}
                </Text>
              ) : null}
              <TextInput
                label="Name"
                autoComplete="name"
                key={form.key('name')}
                {...form.getInputProps('name')}
              />
              <TextInput
                label="Email"
                type="email"
                autoComplete="email"
                key={form.key('email')}
                {...form.getInputProps('email')}
              />
              <TextInput
                label="Subject"
                key={form.key('subject')}
                {...form.getInputProps('subject')}
              />
              <Textarea
                label="Request"
                rows={6}
                key={form.key('text')}
                {...form.getInputProps('text')}
              />
              {/* D3 of #26: the hidden field. A person does not see it. A bot fills it. */}
              <Box aria-hidden="true" className={classes.honeypot}>
                <TextInput
                  label="Leave this field empty"
                  name="website"
                  tabIndex={-1}
                  autoComplete="off"
                  key={form.key('website')}
                  {...form.getInputProps('website')}
                />
              </Box>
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

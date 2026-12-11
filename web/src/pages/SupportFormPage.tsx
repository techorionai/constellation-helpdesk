import { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Skeleton,
  Stack,
  Text,
  TextInput,
  Textarea,
  ThemeIcon,
  Title,
} from '@mantine/core';
import { IconAlertCircle, IconCircleCheck, IconSend } from '@tabler/icons-react';
import { ICON_MD, ICON_SM, ICON_STROKE } from '@techorionai/constellation-ui-kit';
import { schemaResolver, useForm } from '@mantine/form';
import { useMutation } from '@tanstack/react-query';
import { useHelpdeskApi } from '../api/ApiContext';
import type { FormErrors } from '../api/problemToForm';
import {
  ALGORITHM,
  CHECK_FAILED_TEXT,
  NOT_AVAILABLE_LATER_TEXT,
  SERVICE_DOWN_TEXT,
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
import { BrandMark } from '../components/ui';
import hd from '../components/hd.module.css';
import classes from './SupportFormPage.module.css';
import { usePageTitle } from '../lib/pageTitle';

/** The name of the meta element that the server puts in `index.html` of this page (D8). */
const ORG_META = 'helpdesk-org-name';

/** The organization name from the meta element. No element gives no name (D23). */
function readOrgName(): string {
  const content = document.querySelector(`meta[name="${ORG_META}"]`)?.getAttribute('content');
  return content?.trim() ?? '';
}

export const NEXT_STEP_TEXT =
  'Send us your request. We reply by email to the address that you give.';
export const CLOSED_TEXT = 'The request form is not available.';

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
  // The email that the visitor gave, after a send with a 202 (D9). `null` shows the form.
  const [sentEmail, setSentEmail] = useState<string | null>(null);
  // False until the challenge request answers. The page shows a skeleton before that (D22).
  const [loaded, setLoaded] = useState(false);
  const [orgName] = useState(readOrgName);
  const sentHeading = useRef<HTMLHeadingElement>(null);
  const nameInput = useRef<HTMLInputElement>(null);
  const focusName = useRef(false);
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
      setLoaded(true);
      if (result.ok) return;
      if (result.closed) setClosed(CLOSED_TEXT);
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
    let retried = false;
    for (;;) {
      const preparation = await current();
      if (!preparation.ok) {
        if (preparation.closed) setClosed(CLOSED_TEXT);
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
        setSentEmail(fields.email);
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
      if (problem.status === 404) setClosed(CLOSED_TEXT);
      else setErrors(errorToForm(problem));
      if (!keepsChallenge(problem.status, problem.code)) void renew();
      break;
    }
    setSending(false);
  }

  // The focus moves to the new content, so a screen reader reads it (D9, D22).
  useEffect(() => {
    if (sentEmail !== null) sentHeading.current?.focus();
    else if (focusName.current) {
      focusName.current = false;
      nameInput.current?.focus();
    }
  }, [sentEmail]);

  let content;
  if (closed !== null) {
    content = <Text role="alert">{closed}</Text>;
  } else if (!loaded) {
    content = (
      <div role="status" aria-label="Loading the request form" className={hd.panel}>
        <Stack gap="md" p="lg">
          {[0, 1, 2, 3].map((i) => (
            <Stack key={i} gap={4}>
              <Skeleton h={10} w={i === 3 ? 72 : 56} />
              <Skeleton h={i === 3 ? 150 : 36} />
            </Stack>
          ))}
        </Stack>
        <div className={hd.formActions}>
          <Skeleton h={36} w={150} />
        </div>
      </div>
    );
  } else if (sentEmail !== null) {
    content = (
      <Box className={hd.panel} p="lg">
        <Stack gap="sm" align="flex-start">
          <ThemeIcon variant="light" color="green" size={40} radius="md" aria-hidden="true">
            <IconCircleCheck size={22} stroke={ICON_STROKE} />
          </ThemeIcon>
          <Title order={2} ref={sentHeading} tabIndex={-1}>
            Request sent
          </Title>
          <Text size="sm">{`We received your request. We reply by email to ${sentEmail}.`}</Text>
          <Button
            variant="default"
            mt="xs"
            onClick={() => {
              focusName.current = true;
              setSentEmail(null);
            }}
          >
            Send another request
          </Button>
        </Stack>
      </Box>
    );
  } else {
    content = (
      <form
        onSubmit={form.onSubmit((values) => void send(values))}
        noValidate
        aria-label="Request form"
        className={hd.panel}
      >
        <Stack gap="md" p="lg">
          <TextInput
            label="Name"
            withAsterisk
            ref={nameInput}
            autoComplete="name"
            key={form.key('name')}
            {...form.getInputProps('name')}
          />
          <TextInput
            label="Email"
            withAsterisk
            type="email"
            autoComplete="email"
            description="We send the reply to this address."
            key={form.key('email')}
            {...form.getInputProps('email')}
          />
          <TextInput
            label="Subject"
            withAsterisk
            key={form.key('subject')}
            {...form.getInputProps('subject')}
          />
          <Textarea
            label="Request"
            withAsterisk
            rows={6}
            description="Tell us what happened and what you expected."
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
            <Alert
              color="red"
              variant="light"
              role="alert"
              title={errors.text}
              icon={<IconAlertCircle size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />}
            >
              <Text size="sm">Your text is kept. Try again in a few minutes.</Text>
            </Alert>
          ) : null}
          {sending ? <Text role="status">Checking your request.</Text> : null}
        </Stack>
        <div className={hd.formActions}>
          <Button
            type="submit"
            loading={sending}
            leftSection={<IconSend size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
          >
            Send request
          </Button>
        </div>
      </form>
    );
  }

  // The confirmation gives the next step, so the sent state has no header description (DP22).
  const sent = sentEmail !== null && closed === null && loaded;
  return (
    <Box component="main" className={hd.public}>
      <div className={hd.publicColumn}>
        <BrandMark />
        {orgName !== '' ? (
          <Text size="sm" fw={500} c="dimmed" mb={4}>
            {orgName}
          </Text>
        ) : null}
        <Title order={1}>Contact support</Title>
        {sent || closed !== null ? (
          <Box mb="lg" />
        ) : (
          <Text c="dimmed" mt={6} mb="lg">
            {NEXT_STEP_TEXT}
          </Text>
        )}
        {content}
      </div>
    </Box>
  );
}

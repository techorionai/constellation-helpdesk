import { useRef, useState, type FormEvent } from 'react';
import { Button, Group, Stack, Textarea } from '@mantine/core';
import { settle, type Api } from '../api/client';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import { FormMessage } from '../components/messages';
import { checkReply, compact } from './validate';

const FIELDS = ['text'];

/**
 * The reply form of a ticket. A random `Idempotency-Key` goes with each send of a text (D11). The
 * form keeps the key until a 202 or a change of the text, so a retry never sends a second email.
 */
export function ReplyForm({
  api,
  ticketId,
  onSent,
}: {
  api: Api;
  ticketId: string;
  onSent: () => void;
}) {
  const [text, setText] = useState('');
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [sending, setSending] = useState(false);
  const key = useRef<string | null>(null);
  const busy = useRef(false);

  const clientErrors = compact({ text: checkReply(text) });
  const valid = Object.keys(clientErrors).length === 0;

  async function send() {
    if (busy.current) return;
    busy.current = true;
    setSending(true);
    setErrors(null);
    key.current ??= crypto.randomUUID();
    const result = await settle(
      api.POST('/v1/tickets/{ticketId}/replies', {
        params: { path: { ticketId }, header: { 'Idempotency-Key': key.current } },
        body: { text },
      }),
    );
    busy.current = false;
    setSending(false);
    if (result.ok) {
      key.current = null;
      setText('');
      setShown(false);
      onSent();
      return;
    }
    if (result.problem.code === 'idempotency_key_reused') key.current = null;
    setErrors(problemToForm(result.problem, { fields: FIELDS }));
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (!valid) return;
    void send();
  }

  return (
    <form onSubmit={submit} noValidate aria-label="Reply to the customer">
      <Stack>
        <Textarea
          label="Reply"
          description="The reply goes to the customer by email."
          value={text}
          onChange={(e) => {
            setText(e.currentTarget.value);
            key.current = null;
          }}
          error={(shown ? clientErrors['text'] : undefined) ?? errors?.fields['text']}
          rows={5}
          disabled={sending}
        />
        <FormMessage errors={errors} />
        <Group>
          <Button type="submit" disabled={text === '' || sending} loading={sending}>
            Send reply
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

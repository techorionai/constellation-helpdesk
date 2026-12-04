import { useRef, useState } from 'react';
import { Button, Group, Stack, Textarea } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { useReply } from '../api/messages';
import { applyProblem, type FormErrors } from '../api/problemToForm';
import { FormMessage } from '../components/messages';
import { notifySuccess } from '../lib/notify';
import { replySchema, type ReplyValues } from './schemas';

const FIELDS = ['text'];

/**
 * The reply form of a ticket. A random `Idempotency-Key` goes with each send of a text (D11 of
 * #18). The form keeps the key until a 202 or a change of the text, so a retry never sends a
 * second email. After `idempotency_key_reused` the next send gets a new key.
 */
export function ReplyForm({ ticketId }: { ticketId: string }) {
  const reply = useReply(ticketId);
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const [empty, setEmpty] = useState(true);
  const key = useRef<string | null>(null);
  const busy = useRef(false);
  const form = useForm<ReplyValues>({
    mode: 'uncontrolled',
    initialValues: { text: '' },
    validate: schemaResolver(replySchema, { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values, previous) => {
      if (values.text !== previous.text) key.current = null;
      setEmpty(values.text === '');
    },
  });

  function send({ text }: ReplyValues) {
    if (busy.current) return;
    busy.current = true;
    setGeneral(null);
    key.current ??= crypto.randomUUID();
    reply.mutate(
      { text, key: key.current },
      {
        onSuccess: () => {
          key.current = null;
          form.reset();
          notifySuccess('Reply sent', 'The email to the customer is in the send queue.');
        },
        onError: (problem) => {
          if (problem.code === 'idempotency_key_reused') key.current = null;
          setGeneral(applyProblem(form, problem, { fields: FIELDS }));
        },
        onSettled: () => {
          busy.current = false;
        },
      },
    );
  }

  return (
    <form
      // The handler reads the refs only when the user sends the form.
      onSubmit={(event) => form.onSubmit(send)(event)}
      noValidate
      aria-label="Reply to the customer"
    >
      <Stack>
        <Textarea
          label="Reply"
          description="The reply goes to the customer by email."
          rows={5}
          disabled={reply.isPending}
          key={form.key('text')}
          {...form.getInputProps('text')}
        />
        <FormMessage errors={general} />
        <Group>
          <Button type="submit" disabled={empty || reply.isPending} loading={reply.isPending}>
            Send reply
          </Button>
        </Group>
      </Stack>
    </form>
  );
}

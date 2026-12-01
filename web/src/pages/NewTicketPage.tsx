import { useState, type FormEvent } from 'react';
import { Button, Select, Stack, TextInput, Textarea } from '@mantine/core';
import { useNavigate, useSearchParams } from 'react-router';
import { PageHeader } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import type { components } from '../api/schema';
import { CustomerField } from '../components/CustomerField';
import { FormMessage } from '../components/messages';
import { checkDescription, checkSubject, compact, isUuid } from '../forms/validate';
import { PRIORITIES } from './TicketListPage';

const FIELDS = ['subject', 'description', 'priority', 'customerId'];

/** The new ticket form. */
export function NewTicketPage({ api }: { api: Api }) {
  const [params] = useSearchParams();
  const fromLink = params.get('customerId');
  const navigate = useNavigate();
  const [subject, setSubject] = useState('');
  const [description, setDescription] = useState('');
  const [priority, setPriority] = useState<string>('normal');
  const [customerId, setCustomerId] = useState(isUuid(fromLink) ? fromLink : '');
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [saving, setSaving] = useState(false);

  const clientErrors = compact({
    subject: checkSubject(subject),
    description: checkDescription(description, false),
    customerId: customerId === '' ? 'Choose a customer.' : undefined,
  });

  async function submit(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (Object.keys(clientErrors).length > 0) return;
    setSaving(true);
    setErrors(null);
    const result = await settle(
      api.POST('/v1/tickets', {
        body: {
          subject,
          ...(description !== '' ? { description } : {}),
          priority: priority as components['schemas']['TicketPriority'],
          customerId,
        },
      }),
    );
    setSaving(false);
    if (result.ok) navigate(`/tickets/${result.data.id}`);
    else setErrors(problemToForm(result.problem, { fields: FIELDS }));
  }

  const fieldError = (name: string) =>
    (shown ? clientErrors[name] : undefined) ?? errors?.fields[name];

  return (
    <>
      <PageHeader title="New ticket" />
      <form onSubmit={(e) => void submit(e)} noValidate aria-label="New ticket">
        <Stack>
          <TextInput
            label="Subject"
            value={subject}
            onChange={(e) => setSubject(e.currentTarget.value)}
            error={fieldError('subject')}
          />
          <Textarea
            label="Description"
            value={description}
            onChange={(e) => setDescription(e.currentTarget.value)}
            error={fieldError('description')}
            rows={4}
          />
          <Select
            label="Priority"
            data={PRIORITIES}
            value={priority}
            onChange={(value) => value && setPriority(value)}
            allowDeselect={false}
            error={errors?.fields['priority']}
          />
          <CustomerField
            api={api}
            value={customerId}
            onChange={setCustomerId}
            error={fieldError('customerId')}
          />
          <FormMessage errors={errors} />
          <Button type="submit" loading={saving}>
            Create ticket
          </Button>
        </Stack>
      </form>
    </>
  );
}

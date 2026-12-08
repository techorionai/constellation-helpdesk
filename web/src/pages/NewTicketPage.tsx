import { useState } from 'react';
import { Button, Select, Stack, TextInput, Textarea } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { useNavigate, useSearchParams } from 'react-router';
import { PageHeader } from '@techorionai/constellation-ui-kit';
import { applyProblem, type FormErrors } from '../api/problemToForm';
import { useCreateTicket } from '../api/tickets';
import { CustomerField } from '../components/CustomerField';
import { FormMessage } from '../components/messages';
import { newTicketSchema, type NewTicketValues } from '../forms/schemas';
import { isUuid } from '../lib/ids';
import { notifySuccess } from '@techorionai/constellation-ui-kit';
import { PRIORITIES } from './TicketListPage';
import { usePageTitle } from '../lib/pageTitle';

const FIELDS = ['subject', 'description', 'priority', 'customerId'];

/** The new ticket form. */
export function NewTicketPage() {
  usePageTitle('New ticket');
  const [params] = useSearchParams();
  const fromLink = params.get('customerId');
  const navigate = useNavigate();
  const create = useCreateTicket();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const form = useForm<NewTicketValues>({
    mode: 'uncontrolled',
    initialValues: {
      subject: '',
      description: '',
      priority: 'normal',
      customerId: isUuid(fromLink) ? fromLink : '',
    },
    validate: schemaResolver(newTicketSchema, { sync: true }),
    validateInputOnBlur: true,
  });

  function submit(values: NewTicketValues) {
    setGeneral(null);
    create.mutate(
      {
        subject: values.subject,
        ...(values.description !== '' ? { description: values.description } : {}),
        priority: values.priority,
        customerId: values.customerId,
      },
      {
        onSuccess: (ticket) => {
          notifySuccess('Ticket created', 'The ticket is created.');
          navigate(`/tickets/${ticket.id}`);
        },
        onError: (problem) => setGeneral(applyProblem(form, problem, { fields: FIELDS })),
      },
    );
  }

  return (
    <>
      <PageHeader title="New ticket" />
      <form onSubmit={form.onSubmit(submit)} noValidate aria-label="New ticket">
        <Stack>
          <TextInput label="Subject" key={form.key('subject')} {...form.getInputProps('subject')} />
          <Textarea
            label="Description"
            rows={4}
            key={form.key('description')}
            {...form.getInputProps('description')}
          />
          <Select
            label="Priority"
            data={PRIORITIES}
            allowDeselect={false}
            key={form.key('priority')}
            {...form.getInputProps('priority')}
          />
          <CustomerField
            inputKey={form.key('customerId')}
            {...form.getInputProps('customerId')}
            onFound={(id) => form.setFieldValue('customerId', id)}
          />
          <FormMessage errors={general} />
          <Button type="submit" loading={create.isPending}>
            Create ticket
          </Button>
        </Stack>
      </form>
    </>
  );
}

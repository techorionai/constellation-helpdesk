import { useState } from 'react';
import { TextInput } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { useNavigate } from 'react-router';
import { useCreateCustomer } from '../api/customers';
import { applyProblem, type FormErrors } from '../api/problemToForm';
import { FormPage } from '../components/FormPage';
import { FormMessage } from '../components/messages';
import { newCustomerSchema, type NewCustomerValues } from '../forms/schemas';
import { notifySuccess } from '@techorionai/constellation-ui-kit';
import { usePageTitle } from '../lib/pageTitle';

const FIELDS = ['name', 'email', 'phone'];

/** The new customer form. */
export function NewCustomerPage() {
  usePageTitle('New customer');
  const navigate = useNavigate();
  const create = useCreateCustomer();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const form = useForm<NewCustomerValues>({
    mode: 'uncontrolled',
    initialValues: { name: '', email: '', phone: '' },
    validate: schemaResolver(newCustomerSchema, { sync: true }),
    validateInputOnBlur: true,
  });

  function submit({ name, email, phone }: NewCustomerValues) {
    setGeneral(null);
    create.mutate(
      { name, email, ...(phone !== '' ? { phone } : {}) },
      {
        onSuccess: (customer) => {
          notifySuccess('Customer created', 'The customer is created.');
          navigate(`/customers/${customer.id}`);
        },
        onError: (problem) => setGeneral(applyProblem(form, problem, { fields: FIELDS })),
      },
    );
  }

  return (
    <FormPage
      parent="Customers"
      parentPath="/customers"
      title="New customer"
      description="The help desk links each new email from this address to the customer."
      submitLabel="Create customer"
      loading={create.isPending}
      dirty={() => form.isDirty()}
      onSubmit={form.onSubmit(submit)}
    >
      <TextInput label="Name" withAsterisk key={form.key('name')} {...form.getInputProps('name')} />
      <TextInput
        label="Email"
        withAsterisk
        key={form.key('email')}
        {...form.getInputProps('email')}
      />
      <TextInput
        label="Phone"
        description="Optional."
        w={{ base: '100%', sm: 320 }}
        key={form.key('phone')}
        {...form.getInputProps('phone')}
      />
      <FormMessage errors={general} />
    </FormPage>
  );
}

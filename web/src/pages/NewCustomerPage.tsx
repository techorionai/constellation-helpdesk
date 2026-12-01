import { useState, type FormEvent } from 'react';
import { Button, Stack, TextInput } from '@mantine/core';
import { useNavigate } from 'react-router';
import { PageHeader } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import { FormMessage } from '../components/messages';
import { checkEmail, checkName, checkPhone, compact } from '../forms/validate';

const FIELDS = ['name', 'email', 'phone'];

/** The new customer form. */
export function NewCustomerPage({ api }: { api: Api }) {
  const navigate = useNavigate();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [phone, setPhone] = useState('');
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [saving, setSaving] = useState(false);

  const clientErrors = compact({
    name: checkName(name),
    email: checkEmail(email),
    phone: checkPhone(phone, false),
  });
  const fieldError = (field: string) =>
    (shown ? clientErrors[field] : undefined) ?? errors?.fields[field];

  async function submit(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (Object.keys(clientErrors).length > 0) return;
    setSaving(true);
    setErrors(null);
    const result = await settle(
      api.POST('/v1/customers', { body: { name, email, ...(phone !== '' ? { phone } : {}) } }),
    );
    setSaving(false);
    if (result.ok) navigate(`/customers/${result.data.id}`);
    else setErrors(problemToForm(result.problem, { fields: FIELDS }));
  }

  return (
    <>
      <PageHeader title="New customer" />
      <form onSubmit={(e) => void submit(e)} noValidate aria-label="New customer">
        <Stack>
          <TextInput
            label="Name"
            value={name}
            onChange={(e) => setName(e.currentTarget.value)}
            error={fieldError('name')}
          />
          <TextInput
            label="Email"
            value={email}
            onChange={(e) => setEmail(e.currentTarget.value)}
            error={fieldError('email')}
          />
          <TextInput
            label="Phone"
            value={phone}
            onChange={(e) => setPhone(e.currentTarget.value)}
            error={fieldError('phone')}
          />
          <FormMessage errors={errors} />
          <Button type="submit" loading={saving}>
            Create customer
          </Button>
        </Stack>
      </form>
    </>
  );
}

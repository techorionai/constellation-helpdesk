import { useState } from 'react';
import { Button, Group, Select, Stack, Text, TextInput } from '@mantine/core';
import { settle, type Api } from '../api/client';
import { lookupCustomer, type Customer } from '../api/lookup';
import { useApi } from '../api/useApi';

interface Props {
  api: Api;
  /** The ID of the chosen customer, or an empty text. */
  value: string;
  onChange: (customerId: string) => void;
  error?: string;
}

function label(customer: Customer): string {
  return `${customer.name} (${customer.email})`;
}

/**
 * The customer field of the ticket form. The user finds a customer by exact email, or chooses one
 * from the first page of the customer list.
 */
export function CustomerField({ api, value, onChange, error }: Props) {
  const [known, setKnown] = useState<Record<string, Customer>>({});
  const [email, setEmail] = useState('');
  const [lookupError, setLookupError] = useState<string | undefined>(undefined);
  const [found, setFound] = useState<string | undefined>(undefined);

  const list = useApi('customer-field-list', (signal) =>
    settle(api.GET('/v1/customers', { params: { query: { pageSize: 200 } }, signal })),
  );
  const items = list.state.kind === 'ready' ? list.state.data.items : [];
  const inList = items.some((c) => c.id === value);
  // The chosen customer can be outside the first page, for example from a link.
  const needsLoad = value !== '' && list.state.kind !== 'loading' && !inList && !known[value];
  useApi(needsLoad ? `customer-field:${value}` : null, async (signal) => {
    const result = await settle(
      api.GET('/v1/customers/{customerId}', { params: { path: { customerId: value } }, signal }),
    );
    if (result.ok) setKnown((current) => ({ ...current, [result.data.id]: result.data }));
    return result;
  });

  const options = new Map<string, Customer>();
  for (const customer of items) options.set(customer.id, customer);
  for (const customer of Object.values(known)) options.set(customer.id, customer);

  async function find() {
    setFound(undefined);
    const result = await lookupCustomer(api, email);
    if ('error' in result) {
      setLookupError(result.error);
      return;
    }
    setLookupError(undefined);
    setKnown((current) => ({ ...current, [result.customer.id]: result.customer }));
    setFound(label(result.customer));
    onChange(result.customer.id);
  }

  return (
    <Stack gap="xs">
      <Select
        label="Customer"
        placeholder="Choose a customer"
        data={[...options.values()].map((c) => ({ value: c.id, label: label(c) }))}
        value={value === '' ? null : value}
        onChange={(next) => onChange(next ?? '')}
        error={error}
        description="The list shows the first 200 customers. To find another customer, use the email field below."
        searchable
      />
      <Group align="flex-start" gap="xs">
        <TextInput
          label="Find a customer by email"
          value={email}
          onChange={(e) => setEmail(e.currentTarget.value)}
          error={lookupError}
        />
        <Button variant="default" mt={25} onClick={() => void find()}>
          Find customer
        </Button>
      </Group>
      {found ? <Text role="status">Found: {found}</Text> : null}
    </Stack>
  );
}

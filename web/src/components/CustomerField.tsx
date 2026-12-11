import { useState, type FocusEventHandler, type ReactNode } from 'react';
import { Button, Select, Stack, Text, TextInput } from '@mantine/core';
import { IconSearch } from '@tabler/icons-react';
import { ICON_SM, ICON_STROKE } from '@techorionai/constellation-ui-kit';
import { schemaResolver, useForm } from '@mantine/form';
import { useCustomer, useCustomers, useLookupCustomer, type Customer } from '../api/customers';
import { lookupSchema, type LookupValues } from '../forms/schemas';
import { LoadError } from './messages';
import hd from './hd.module.css';

export interface CustomerFieldProps {
  /** `form.key('customerId')`. A change of the key shows a value that the form set. */
  inputKey: string;
  /** The ID of the chosen customer, or an empty text. */
  defaultValue?: string;
  onChange: (customerId: string) => void;
  onFocus?: FocusEventHandler<HTMLInputElement>;
  onBlur?: FocusEventHandler<HTMLInputElement>;
  error?: ReactNode;
  /** Called with the ID of a customer that the email lookup found. */
  onFound: (customerId: string) => void;
}

function label(customer: Customer): string {
  return `${customer.name} (${customer.email})`;
}

/**
 * The customer field of the ticket form. It takes the props of `form.getInputProps('customerId')`
 * (D6). The user finds a customer by exact email, or chooses one from the first page of the
 * customer list.
 */
export function CustomerField({
  inputKey,
  defaultValue = '',
  onChange,
  onFocus,
  onBlur,
  error,
  onFound,
}: CustomerFieldProps) {
  const [found, setFound] = useState<string | undefined>(undefined);
  const lookup = useLookupCustomer();
  const lookupForm = useForm<LookupValues>({
    mode: 'uncontrolled',
    initialValues: { email: '' },
    validate: schemaResolver(lookupSchema, { sync: true }),
  });

  const list = useCustomers({ pageSize: 200 });
  const items = list.data?.items ?? [];
  // The chosen customer can be outside the first page, for example from a link. If the list does
  // not load, the field loads the chosen customer alone, so the field still shows it.
  const outside =
    defaultValue !== '' &&
    (list.isError || (list.isSuccess && !items.some((c) => c.id === defaultValue)));
  const chosen = useCustomer(defaultValue, { enabled: outside });

  const options = new Map<string, Customer>();
  for (const customer of items) options.set(customer.id, customer);
  if (outside && chosen.data) options.set(chosen.data.id, chosen.data);

  function find() {
    setFound(undefined);
    const check = lookupForm.validate();
    if (check.hasErrors) return;
    lookup.mutate(lookupForm.getValues().email, {
      onSuccess: (result) => {
        if ('error' in result) {
          lookupForm.setFieldError('email', result.error);
          return;
        }
        setFound(label(result.customer));
        onFound(result.customer.id);
      },
    });
  }

  return (
    <Stack gap="xs">
      <Select
        key={inputKey}
        classNames={{ input: hd.keepPlaceholder ?? '' }}
        label="Customer"
        placeholder="Choose a customer"
        // The value is the name only. Each option has the email as a second line (DP9).
        data={[...options.values()].map((c) => ({ value: c.id, label: c.name }))}
        renderOption={({ option }) => (
          <div>
            <Text size="sm">{option.label}</Text>
            <Text size="xs" c="dimmed">
              {options.get(option.value)?.email}
            </Text>
          </div>
        )}
        withAsterisk
        defaultValue={defaultValue === '' ? null : defaultValue}
        onChange={(next) => onChange(next ?? '')}
        onFocus={onFocus}
        onBlur={onBlur}
        error={error}
        description="The list shows the first 200 customers. To find another customer, use the email field below."
        searchable
      />
      {list.isError ? <LoadError problem={list.error} onRetry={() => void list.refetch()} /> : null}
      <div className={hd.lookup}>
        <TextInput
          className={hd.lookupField}
          label="Find a customer by email"
          placeholder="name@example.com"
          leftSection={<IconSearch size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
          key={lookupForm.key('email')}
          {...lookupForm.getInputProps('email')}
        />
        <Button
          variant="default"
          className={hd.lookupButton}
          onClick={find}
          loading={lookup.isPending}
        >
          Find customer
        </Button>
      </div>
      {found ? <Text role="status">Found: {found}</Text> : null}
    </Stack>
  );
}

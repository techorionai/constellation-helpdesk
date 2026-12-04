import { useState } from 'react';
import { Button, Group, Paper, Stack, Text, TextInput, Title } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { PageHeader, type Problem } from '@techorionai/constellation-ui-kit';
import { applyProblem, type FormErrors } from '../api/problemToForm';
import {
  useSlaPolicies,
  useUpdateSlaPolicy,
  type SlaPolicy,
  type SlaPolicyUpdate,
} from '../api/slaPolicies';
import { FormMessage, LoadError } from '../components/messages';
import { TableSkeleton } from '../components/TableSkeleton';
import { DateTime } from '../components/Time';
import { minutes, slaPolicySchema, type SlaPolicyValues } from '../forms/schemas';
import { formatDuration } from '../lib/format';
import { notifySuccess } from '../lib/notify';

const FIELDS = ['firstResponseMinutes', 'resolutionMinutes'];

/** The text of a value in hours and days, for example "1 d 3 h". */
function readable(value: string): string {
  const text = value.trim();
  if (text === '' || minutes(text) !== undefined) return 'No target';
  return formatDuration(Number(text) * 60_000);
}

const asText = (value: number | undefined) => (value === undefined ? '' : String(value));

const DESCRIPTION =
  'The target times of each ticket priority. A change applies to new tickets and to later priority changes. An empty field means no target.';

/** The page of the SLA policies at /settings/sla. */
export function SlaPoliciesPage() {
  const query = useSlaPolicies();
  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading the SLA policies" rows={4} />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else {
    body = (
      <Stack>
        {query.data.items.map((policy) => (
          <PolicyRow key={`${policy.priority}:${policy.updatedAt}`} policy={policy} />
        ))}
      </Stack>
    );
  }
  return (
    <>
      <PageHeader title="SLA policies" description={DESCRIPTION} />
      {body}
    </>
  );
}

function PolicyRow({ policy }: { policy: SlaPolicy }) {
  const update = useUpdateSlaPolicy();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const initial: SlaPolicyValues = {
    firstResponseMinutes: asText(policy.firstResponseMinutes),
    resolutionMinutes: asText(policy.resolutionMinutes),
  };
  // The texts in hours and days and the changed state follow the values. They are not form values.
  const derive = (values: SlaPolicyValues) => ({
    first: readable(values.firstResponseMinutes),
    resolution: readable(values.resolutionMinutes),
    changed:
      values.firstResponseMinutes.trim() !== initial.firstResponseMinutes ||
      values.resolutionMinutes.trim() !== initial.resolutionMinutes,
  });
  const [derived, setDerived] = useState(() => derive(initial));
  const form = useForm<SlaPolicyValues>({
    mode: 'uncontrolled',
    initialValues: initial,
    validate: schemaResolver(slaPolicySchema, { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values) => setDerived(derive(values)),
  });
  const changed = derived.changed;

  function submit(values: SlaPolicyValues) {
    if (!changed) return;
    const body: SlaPolicyUpdate = {};
    const first = values.firstResponseMinutes.trim();
    const resolution = values.resolutionMinutes.trim();
    if (first !== '') body.firstResponseMinutes = Number(first);
    if (resolution !== '') body.resolutionMinutes = Number(resolution);
    setGeneral(null);
    // A success changes `updatedAt`, so a new row replaces this one. `mutateAsync` still resolves
    // after the unmount.
    void update.mutateAsync({ priority: policy.priority, body }).then(
      () => notifySuccess('SLA policy saved', `The ${policy.priority} policy is saved.`),
      (problem: Problem) => setGeneral(applyProblem(form, problem, { fields: FIELDS })),
    );
  }

  return (
    <Paper withBorder p="sm" component="section" aria-label={`Policy ${policy.priority}`}>
      <form
        onSubmit={form.onSubmit(submit)}
        noValidate
        aria-label={`Change the ${policy.priority} policy`}
      >
        <Stack gap="xs">
          <Title order={2} size="h4">
            {policy.priority}
          </Title>
          <Group align="flex-start">
            <TextInput
              label="First response (minutes)"
              description={derived.first}
              inputMode="numeric"
              key={form.key('firstResponseMinutes')}
              {...form.getInputProps('firstResponseMinutes')}
            />
            <TextInput
              label="Resolution (minutes)"
              description={derived.resolution}
              inputMode="numeric"
              key={form.key('resolutionMinutes')}
              {...form.getInputProps('resolutionMinutes')}
            />
          </Group>
          <FormMessage errors={general} />
          <Group>
            <Button
              type="submit"
              disabled={!changed || update.isPending}
              loading={update.isPending}
            >
              Save
            </Button>
          </Group>
          <Text size="xs">
            Changed: <DateTime value={policy.updatedAt} />
          </Text>
        </Stack>
      </form>
    </Paper>
  );
}

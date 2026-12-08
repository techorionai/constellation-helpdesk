import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Button, Group, Paper, Stack, Table, Text, TextInput, Title } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { PageHeader, ScopeGate, type Problem } from '@techorionai/constellation-ui-kit';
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
import { useRecordValues } from '../forms/useRecordValues';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { formatDuration } from '../lib/format';
import { notifySuccess } from '@techorionai/constellation-ui-kit';
import { SCOPE } from '../lib/scopes';
import { usePageTitle } from '../lib/pageTitle';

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

/** Gives the dirty check of one row to the page. It returns the function that removes it. */
type RegisterRow = (priority: string, isDirty: () => boolean) => () => void;

/** The page of the SLA policies at /settings/sla. */
export function SlaPoliciesPage() {
  usePageTitle('SLA policies');
  const query = useSlaPolicies();
  // A router has one blocker, so the page has one guard for the forms of all rows.
  const rows = useRef(new Map<string, () => boolean>());
  const register = useCallback<RegisterRow>((priority, isDirty) => {
    rows.current.set(priority, isDirty);
    return () => rows.current.delete(priority);
  }, []);
  useUnsavedChangesGuard(() => [...rows.current.values()].some((isDirty) => isDirty()));
  let body;
  if (query.isPending) {
    body = <TableSkeleton label="Loading the SLA policies" rows={4} />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else {
    body = (
      <ScopeGate
        scope={SCOPE.slaPolicyWrite}
        fallback={<PolicyTable policies={query.data.items} />}
      >
        <Stack>
          {query.data.items.map((policy) => (
            // The row stays for one priority. New data of the policy does not remove a change.
            <PolicyRow key={policy.priority} policy={policy} register={register} />
          ))}
        </Stack>
      </ScopeGate>
    );
  }
  return (
    <>
      <PageHeader title="SLA policies" description={DESCRIPTION} />
      {body}
    </>
  );
}

/** The text of a target in minutes, for example "1 d 3 h". No value is "No target". */
function target(value: number | undefined): string {
  return value === undefined ? 'No target' : formatDuration(value * 60_000);
}

/** The policies for a user without `helpdesk:sla_policy:write` (D7). */
function PolicyTable({ policies }: { policies: SlaPolicy[] }) {
  return (
    <Table.ScrollContainer minWidth={500}>
      <Table withTableBorder>
        <Table.Caption>The SLA policies. Your role can only read them.</Table.Caption>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Priority</Table.Th>
            <Table.Th>First response</Table.Th>
            <Table.Th>Resolution</Table.Th>
            <Table.Th>Changed</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {policies.map((policy) => (
            <Table.Tr key={policy.priority}>
              <Table.Td>{policy.priority}</Table.Td>
              <Table.Td>{target(policy.firstResponseMinutes)}</Table.Td>
              <Table.Td>{target(policy.resolutionMinutes)}</Table.Td>
              <Table.Td>
                <DateTime value={policy.updatedAt} />
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

function PolicyRow({ policy, register }: { policy: SlaPolicy; register: RegisterRow }) {
  const update = useUpdateSlaPolicy();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const record = useMemo<SlaPolicyValues>(
    () => ({
      firstResponseMinutes: asText(policy.firstResponseMinutes),
      resolutionMinutes: asText(policy.resolutionMinutes),
    }),
    [policy],
  );
  // The texts in hours and days and the changed state follow the values. They are not form values.
  // The changed state compares the values with the initial values of the form. They are the values
  // of the policy, also after new data of the policy comes (`useRecordValues`).
  const derive = (values: SlaPolicyValues, initial: SlaPolicyValues) => ({
    first: readable(values.firstResponseMinutes),
    resolution: readable(values.resolutionMinutes),
    changed:
      values.firstResponseMinutes.trim() !== initial.firstResponseMinutes ||
      values.resolutionMinutes.trim() !== initial.resolutionMinutes,
  });
  const [derived, setDerived] = useState(() => derive(record, record));
  const form = useForm<SlaPolicyValues>({
    mode: 'uncontrolled',
    initialValues: record,
    validate: schemaResolver(slaPolicySchema, { sync: true }),
    validateInputOnBlur: true,
    onValuesChange: (values) => setDerived(derive(values, form.getInitialValues())),
  });
  useRecordValues(form, record, () =>
    setDerived(derive(form.getValues(), form.getInitialValues())),
  );
  const isDirty = form.isDirty;
  useEffect(() => register(policy.priority, isDirty), [register, policy.priority, isDirty]);
  const changed = derived.changed;

  function submit(values: SlaPolicyValues) {
    if (!changed) return;
    const body: SlaPolicyUpdate = {};
    const first = values.firstResponseMinutes.trim();
    const resolution = values.resolutionMinutes.trim();
    if (first !== '') body.firstResponseMinutes = Number(first);
    if (resolution !== '') body.resolutionMinutes = Number(resolution);
    setGeneral(null);
    void update.mutateAsync({ priority: policy.priority, body }).then(
      () => {
        // The values are saved. The new data of the policy becomes the initial values.
        form.resetDirty();
        notifySuccess('SLA policy saved', `The ${policy.priority} policy is saved.`);
      },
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

import { useState, type FormEvent } from 'react';
import { Button, Group, Paper, Stack, TextInput, Title } from '@mantine/core';
import { LoadingState, PageHeader } from '@techorionai/constellation-ui-kit';
import { settle, type Api } from '../api/client';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import { useApi } from '../api/useApi';
import type { components } from '../api/schema';
import { formatDuration } from '../components/sla';
import { FormMessage, LoadError, formatTime } from '../components/messages';

type SlaPolicy = components['schemas']['SlaPolicy'];
type SlaPolicyUpdate = components['schemas']['SlaPolicyUpdate'];

export const MIN_MINUTES = 1;
export const MAX_MINUTES = 525600;
const FIELDS = ['firstResponseMinutes', 'resolutionMinutes'];

/** Check one target input. An empty value means "no target". It gives an error text or nothing. */
export function checkMinutes(value: string): string | undefined {
  const text = value.trim();
  if (text === '') return undefined;
  if (!/^\d+$/.test(text) || Number(text) < MIN_MINUTES || Number(text) > MAX_MINUTES) {
    return `Enter a whole number from ${MIN_MINUTES} to ${MAX_MINUTES}, or leave the field empty.`;
  }
  return undefined;
}

/** The text of a value in hours and days, for example "1 d 3 h". */
function readable(value: string): string {
  const text = value.trim();
  if (text === '' || checkMinutes(text) !== undefined) return 'No target';
  return formatDuration(Number(text) * 60_000);
}

const asText = (minutes: number | undefined) => (minutes === undefined ? '' : String(minutes));

/** The page of the SLA policies at /settings/sla. */
export function SlaPoliciesPage({ api }: { api: Api }) {
  const list = useApi('sla-policies', (signal) => settle(api.GET('/v1/sla-policies', { signal })));
  if (list.state.kind === 'loading' || list.state.kind === 'idle') {
    return <LoadingState text="Loading the SLA policies" />;
  }
  if (list.state.kind === 'error') return <LoadError problem={list.state.problem} />;
  const items = list.state.data.items;
  const replace = (policy: SlaPolicy) =>
    list.setData({ items: items.map((i) => (i.priority === policy.priority ? policy : i)) });
  return (
    <>
      <PageHeader
        title="SLA policies"
        description="The target times of each ticket priority. A change applies to new tickets and to later priority changes. An empty field means no target."
      />
      <Stack>
        {items.map((policy) => (
          <PolicyRow
            key={`${policy.priority}:${policy.updatedAt}`}
            api={api}
            policy={policy}
            onSaved={replace}
          />
        ))}
      </Stack>
    </>
  );
}

function PolicyRow({
  api,
  policy,
  onSaved,
}: {
  api: Api;
  policy: SlaPolicy;
  onSaved: (policy: SlaPolicy) => void;
}) {
  const [first, setFirst] = useState(asText(policy.firstResponseMinutes));
  const [resolution, setResolution] = useState(asText(policy.resolutionMinutes));
  const [shown, setShown] = useState(false);
  const [errors, setErrors] = useState<FormErrors | null>(null);
  const [saving, setSaving] = useState(false);

  const changed =
    first.trim() !== asText(policy.firstResponseMinutes) ||
    resolution.trim() !== asText(policy.resolutionMinutes);
  const clientErrors = {
    firstResponseMinutes: checkMinutes(first),
    resolutionMinutes: checkMinutes(resolution),
  };
  const valid = Object.values(clientErrors).every((e) => e === undefined);

  async function save() {
    const body: SlaPolicyUpdate = {};
    if (first.trim() !== '') body.firstResponseMinutes = Number(first.trim());
    if (resolution.trim() !== '') body.resolutionMinutes = Number(resolution.trim());
    setSaving(true);
    setErrors(null);
    const result = await settle(
      api.PUT('/v1/sla-policies/{priority}', {
        params: { path: { priority: policy.priority } },
        body,
      }),
    );
    setSaving(false);
    if (result.ok) onSaved(result.data);
    else setErrors(problemToForm(result.problem, { fields: FIELDS }));
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    setShown(true);
    if (!changed || !valid) return;
    void save();
  }

  const fieldError = (name: 'firstResponseMinutes' | 'resolutionMinutes') =>
    (shown ? clientErrors[name] : undefined) ?? errors?.fields[name];

  return (
    <Paper withBorder p="sm" component="section" aria-label={`Policy ${policy.priority}`}>
      <form onSubmit={submit} noValidate aria-label={`Change the ${policy.priority} policy`}>
        <Stack gap="xs">
          <Title order={2} size="h4">
            {policy.priority}
          </Title>
          <Group align="flex-start">
            <TextInput
              label="First response (minutes)"
              description={readable(first)}
              inputMode="numeric"
              value={first}
              onChange={(e) => setFirst(e.currentTarget.value)}
              error={fieldError('firstResponseMinutes')}
            />
            <TextInput
              label="Resolution (minutes)"
              description={readable(resolution)}
              inputMode="numeric"
              value={resolution}
              onChange={(e) => setResolution(e.currentTarget.value)}
              error={fieldError('resolutionMinutes')}
            />
          </Group>
          <FormMessage errors={errors} />
          <Group>
            <Button type="submit" disabled={!changed || saving} loading={saving}>
              Save
            </Button>
          </Group>
          <span style={{ fontSize: 'var(--mantine-font-size-xs)' }}>
            Changed: {formatTime(policy.updatedAt)}
          </span>
        </Stack>
      </form>
    </Paper>
  );
}

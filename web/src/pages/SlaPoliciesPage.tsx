import { useCallback, useEffect, useRef, useState } from 'react';
import { Button, Group, Paper, SimpleGrid, Skeleton, Stack, Text, Title } from '@mantine/core';
import {
  DurationInput,
  PageHeader,
  notifySuccess,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import {
  useSlaPolicies,
  useUpdateSlaPolicy,
  type SlaPolicy,
  type SlaPolicyUpdate,
} from '../api/slaPolicies';
import { DurationReadView } from '../components/DurationReadView';
import { FormMessage, LoadError } from '../components/messages';
import { DateTime } from '../components/Time';
import { MAX_MINUTES, MIN_MINUTES } from '../forms/schemas';
import { useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { usePageTitle } from '../lib/pageTitle';
import { SCOPE } from '../lib/scopes';
import { priorityBadgeLabel } from '../lib/status';
import classes from './SlaPoliciesPage.module.css';

const FIELDS = ['firstResponseMinutes', 'resolutionMinutes'];

const DESCRIPTION =
  'The target times of each ticket priority. A change applies to new tickets and to later priority changes. An empty field means no target.';
export const READ_ONLY_TEXT = 'Your role can only read the SLA policies.';

/** Gives the dirty check of one section to the page. It returns the function that removes it. */
type RegisterSection = (priority: string, isDirty: () => boolean) => () => void;

/** The page of the SLA policies at /settings/sla. */
export function SlaPoliciesPage() {
  usePageTitle('SLA policies');
  const query = useSlaPolicies();
  const canWrite = useAuth().hasScope(SCOPE.slaPolicyWrite);
  // A router has one blocker, so the page has one guard for the sections.
  const sections = useRef(new Map<string, () => boolean>());
  const register = useCallback<RegisterSection>((priority, isDirty) => {
    sections.current.set(priority, isDirty);
    return () => sections.current.delete(priority);
  }, []);
  useUnsavedChangesGuard(() => [...sections.current.values()].some((isDirty) => isDirty()));

  let body;
  if (query.isPending) {
    body = <PoliciesSkeleton />;
  } else if (query.isError) {
    body = <LoadError problem={query.error} onRetry={() => void query.refetch()} />;
  } else {
    body = (
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        {query.data.items.map((policy) =>
          canWrite ? (
            // The section stays for one priority. New data of the policy does not remove a change.
            <PolicySection key={policy.priority} policy={policy} register={register} />
          ) : (
            <PolicyReadSection key={policy.priority} policy={policy} />
          ),
        )}
      </SimpleGrid>
    );
  }
  return (
    <>
      <PageHeader title="SLA policies" description={DESCRIPTION} />
      {canWrite ? null : <Text mb="sm">{READ_ONLY_TEXT}</Text>}
      {body}
    </>
  );
}

function PoliciesSkeleton() {
  return (
    <SimpleGrid cols={{ base: 1, md: 2 }} role="status" aria-label="Loading the SLA policies">
      {Array.from({ length: 4 }, (_, index) => (
        <Skeleton key={index} h="9rem" />
      ))}
    </SimpleGrid>
  );
}

/** The heading and the changed time of a section. */
function SectionShell({ policy, children }: { policy: SlaPolicy; children: React.ReactNode }) {
  const title = priorityBadgeLabel(policy.priority);
  const id = `sla-${policy.priority}`;
  return (
    <Paper withBorder p="sm" component="section" aria-labelledby={id} className={classes.section}>
      <Stack gap="xs">
        <Title order={2} size="h4" id={id}>
          {title}
        </Title>
        {children}
        <Text size="xs" c="dimmed">
          Changed <DateTime value={policy.updatedAt} />.
        </Text>
      </Stack>
    </Paper>
  );
}

/** The section of a user without `helpdesk:sla_policy:write` (D20). */
function PolicyReadSection({ policy }: { policy: SlaPolicy }) {
  return (
    <SectionShell policy={policy}>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <DurationReadView label="First response" minutes={policy.firstResponseMinutes} />
        <DurationReadView label="Resolution" minutes={policy.resolutionMinutes} />
      </SimpleGrid>
    </SectionShell>
  );
}

function PolicySection({ policy, register }: { policy: SlaPolicy; register: RegisterSection }) {
  const update = useUpdateSlaPolicy();
  const savedFirst = policy.firstResponseMinutes ?? null;
  const savedResolution = policy.resolutionMinutes ?? null;
  const [first, setFirst] = useState<number | null>(savedFirst);
  const [resolution, setResolution] = useState<number | null>(savedResolution);
  // The kit does not send a value out of range, so the state keeps the last valid value (D21).
  const [invalid, setInvalid] = useState({ first: false, resolution: false });
  // A new key mounts the inputs again, so they show the saved values after "Cancel" (D21).
  const [generation, setGeneration] = useState(0);
  const [errors, setErrors] = useState<FormErrors | null>(null);

  const changed =
    first !== savedFirst || resolution !== savedResolution || invalid.first || invalid.resolution;
  useEffect(() => register(policy.priority, () => changed), [register, policy.priority, changed]);

  function cancel() {
    setFirst(savedFirst);
    setResolution(savedResolution);
    setInvalid({ first: false, resolution: false });
    setErrors(null);
    setGeneration((n) => n + 1);
  }

  function save() {
    if (invalid.first || invalid.resolution) return;
    const body: SlaPolicyUpdate = {};
    if (first !== null) body.firstResponseMinutes = first;
    if (resolution !== null) body.resolutionMinutes = resolution;
    setErrors(null);
    void update.mutateAsync({ priority: policy.priority, body }).then(
      () =>
        notifySuccess(
          'SLA policy saved',
          `The targets of the ${priorityBadgeLabel(policy.priority)} are saved.`,
        ),
      (problem: Problem) => setErrors(problemToForm(problem, { fields: FIELDS })),
    );
  }

  const fieldError = (name: string) => errors?.fields[name];
  const firstError = fieldError('firstResponseMinutes');
  const resolutionError = fieldError('resolutionMinutes');
  return (
    <SectionShell policy={policy}>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <Stack gap={4}>
          <DurationInput
            key={`first-${generation}`}
            label="First response"
            value={first}
            min={MIN_MINUTES}
            max={MAX_MINUTES}
            pending={update.isPending}
            onChange={setFirst}
            onValidityChange={(valid) => setInvalid((state) => ({ ...state, first: !valid }))}
            {...(firstError ? { error: firstError } : {})}
          />
          {first === null && !invalid.first ? <NoTarget /> : null}
        </Stack>
        <Stack gap={4}>
          <DurationInput
            key={`resolution-${generation}`}
            label="Resolution"
            value={resolution}
            min={MIN_MINUTES}
            max={MAX_MINUTES}
            pending={update.isPending}
            onChange={setResolution}
            onValidityChange={(valid) => setInvalid((state) => ({ ...state, resolution: !valid }))}
            {...(resolutionError ? { error: resolutionError } : {})}
          />
          {resolution === null && !invalid.resolution ? <NoTarget /> : null}
        </Stack>
      </SimpleGrid>
      <FormMessage errors={errors} />
      {changed ? (
        <Group justify="flex-end">
          <Button variant="default" onClick={cancel}>
            Cancel
          </Button>
          <Button onClick={save} loading={update.isPending}>
            Save
          </Button>
        </Group>
      ) : null}
    </SectionShell>
  );
}

function NoTarget() {
  return (
    <Text size="sm" c="dimmed">
      No target
    </Text>
  );
}

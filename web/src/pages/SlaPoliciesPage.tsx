import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActionIcon,
  Box,
  Button,
  Group,
  Skeleton,
  Stack,
  Text,
  VisuallyHidden,
} from '@mantine/core';
import { DataTable } from 'mantine-datatable';
import { IconPencil } from '@tabler/icons-react';
import {
  DurationInput,
  ICON_SM,
  ICON_STROKE,
  PageHeader,
  PriorityLabel,
  dataTableDefaults,
  formatDurationLong,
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
import { LoadError } from '../components/messages';
import { SettingsDrawer } from '../components/SettingsDrawer';
import { RelativeTime } from '../components/Time';
import { Bar, TicketPriorityLabel, skeletonRows } from '../components/ui';
import { ProblemAlert } from '@techorionai/constellation-ui-kit';
import { MAX_MINUTES, MIN_MINUTES } from '../forms/schemas';
import { askLeave, useUnsavedChangesGuard } from '../forms/useUnsavedChangesGuard';
import { usePageTitle } from '../lib/pageTitle';
import { SCOPE } from '../lib/scopes';
import { priorityLabel } from '../lib/status';
import classes from '../components/hd.module.css';

const FIELDS = ['firstResponseMinutes', 'resolutionMinutes'];

const DESCRIPTION =
  'The target times of each ticket priority. A change applies to new tickets and to later priority changes.';
export const READ_ONLY_TEXT = 'Your role can only read the SLA policies.';
const NO_TARGET_TEXT = 'No target';

/** The column widths of the table and of its skeleton (UD21). */
const WIDTH = { priority: '24%', first: '24%', resolution: '24%', changed: '18%' };

const fromSm = (theme: { breakpoints: { sm: string } }) => `(min-width: ${theme.breakpoints.sm})`;

/** The long text of a target, for example "1 hour", or "No target" (D12). */
function targetText(minutes: number | undefined): string {
  return minutes === undefined ? NO_TARGET_TEXT : formatDurationLong(minutes * 60_000);
}

/** Gives the dirty check of the open drawer to the page. It returns the function that removes it. */
type RegisterDirty = (isDirty: () => boolean) => () => void;

/** The page of the SLA policies at /settings/sla. */
export function SlaPoliciesPage() {
  usePageTitle('SLA policies');
  const query = useSlaPolicies();
  const canWrite = useAuth().hasScope(SCOPE.slaPolicyWrite);
  const [editing, setEditing] = useState<SlaPolicy | null>(null);
  // A router has one blocker, so the page has one guard for the open drawer.
  const dirty = useRef<(() => boolean) | null>(null);
  const register = useCallback<RegisterDirty>((isDirty) => {
    dirty.current = isDirty;
    return () => {
      dirty.current = null;
    };
  }, []);
  useUnsavedChangesGuard(() => dirty.current?.() ?? false);

  let body;
  if (query.isPending) {
    body = <PoliciesSkeleton canWrite={canWrite} />;
  } else if (query.isError) {
    body = (
      <Box p="md">
        <LoadError problem={query.error} onRetry={() => void query.refetch()} />
      </Box>
    );
  } else {
    body = (
      <DataTable<SlaPolicy>
        {...dataTableDefaults}
        withTableBorder={false}
        borderRadius={0}
        minHeight={0}
        aria-label="SLA policies"
        idAccessor="priority"
        records={query.data.items}
        columns={[
          {
            accessor: 'priority',
            title: 'Priority',
            width: WIDTH.priority,
            noWrap: true,
            render: (policy) => <TicketPriorityLabel priority={policy.priority} />,
          },
          {
            accessor: 'firstResponseMinutes',
            title: 'First response',
            width: WIDTH.first,
            noWrap: true,
            render: (policy) => (
              <Text size="sm" c={policy.firstResponseMinutes === undefined ? 'dimmed' : undefined}>
                {targetText(policy.firstResponseMinutes)}
              </Text>
            ),
          },
          {
            accessor: 'resolutionMinutes',
            title: 'Resolution',
            width: WIDTH.resolution,
            noWrap: true,
            render: (policy) => (
              <Text size="sm" c={policy.resolutionMinutes === undefined ? 'dimmed' : undefined}>
                {targetText(policy.resolutionMinutes)}
              </Text>
            ),
          },
          {
            accessor: 'updatedAt',
            title: 'Changed',
            width: WIDTH.changed,
            noWrap: true,
            visibleMediaQuery: fromSm,
            render: (policy) => (
              <Text size="sm" c="dimmed" component="span">
                <RelativeTime value={policy.updatedAt} />
              </Text>
            ),
          },
          ...(canWrite
            ? [
                {
                  accessor: 'edit',
                  title: <VisuallyHidden>Actions</VisuallyHidden>,
                  textAlign: 'right' as const,
                  width: 56,
                  render: (policy: SlaPolicy) => (
                    <ActionIcon
                      variant="subtle"
                      color="gray"
                      aria-label={`Edit the ${priorityLabel(policy.priority)} policy`}
                      onClick={() => setEditing(policy)}
                    >
                      <IconPencil size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                    </ActionIcon>
                  ),
                },
              ]
            : []),
        ]}
      />
    );
  }
  return (
    <>
      <PageHeader title="SLA policies" description={DESCRIPTION} />
      {canWrite ? null : <Text mb="sm">{READ_ONLY_TEXT}</Text>}
      <div className={classes.listCard}>{body}</div>
      {editing ? (
        <PolicyDrawer
          // The drawer stays for one priority. New data of the policy does not remove a change.
          key={editing.priority}
          policy={query.data?.items.find((item) => item.priority === editing.priority) ?? editing}
          register={register}
          onClose={() => setEditing(null)}
        />
      ) : null}
    </>
  );
}

/** The first load: the real column header row, 4 skeleton rows, and the edit icon (UD21). */
function PoliciesSkeleton({ canWrite }: { canWrite: boolean }) {
  return (
    <div role="status" aria-label="Loading the SLA policies">
      <DataTable
        {...dataTableDefaults}
        withTableBorder={false}
        borderRadius={0}
        minHeight={0}
        highlightOnHover={false}
        aria-hidden="true"
        records={skeletonRows(4)}
        columns={[
          {
            accessor: 'priority',
            title: 'Priority',
            width: WIDTH.priority,
            render: (r) => (
              <Group gap={6} wrap="nowrap">
                <Skeleton h={14} w={14} />
                <Bar w={r.i % 2 ? 44 : 52} />
              </Group>
            ),
          },
          {
            accessor: 'first',
            title: 'First response',
            width: WIDTH.first,
            render: (r) => <Bar w={r.i % 2 ? 56 : 72} />,
          },
          {
            accessor: 'resolution',
            title: 'Resolution',
            width: WIDTH.resolution,
            render: (r) => <Bar w={r.i % 2 ? 64 : 52} />,
          },
          {
            accessor: 'changed',
            title: 'Changed',
            width: WIDTH.changed,
            visibleMediaQuery: fromSm,
            render: () => <Bar w={84} />,
          },
          ...(canWrite
            ? [
                {
                  accessor: 'edit',
                  title: <VisuallyHidden>Actions</VisuallyHidden>,
                  width: 56,
                  render: () => (
                    <Group justify="flex-end">
                      <Skeleton h={28} w={28} />
                    </Group>
                  ),
                },
              ]
            : []),
        ]}
      />
    </div>
  );
}

/** The edit drawer of one policy (D12, UD14). A changed value asks before the drawer closes (D18). */
function PolicyDrawer({
  policy,
  register,
  onClose,
}: {
  policy: SlaPolicy;
  register: RegisterDirty;
  onClose: () => void;
}) {
  const update = useUpdateSlaPolicy();
  const savedFirst = policy.firstResponseMinutes ?? null;
  const savedResolution = policy.resolutionMinutes ?? null;
  const [first, setFirst] = useState<number | null>(savedFirst);
  const [resolution, setResolution] = useState<number | null>(savedResolution);
  // The kit does not send a value out of range, so the state keeps the last valid value (D21).
  const [invalid, setInvalid] = useState({ first: false, resolution: false });
  const [errors, setErrors] = useState<FormErrors | null>(null);

  const changed =
    first !== savedFirst || resolution !== savedResolution || invalid.first || invalid.resolution;
  useEffect(() => register(() => changed), [register, changed]);

  /** Close the drawer. A changed value asks first. */
  function close() {
    if (changed) askLeave(onClose);
    else onClose();
  }

  function save() {
    if (invalid.first || invalid.resolution) return;
    const body: SlaPolicyUpdate = {};
    if (first !== null) body.firstResponseMinutes = first;
    if (resolution !== null) body.resolutionMinutes = resolution;
    setErrors(null);
    void update.mutateAsync({ priority: policy.priority, body }).then(
      () => {
        notifySuccess(
          'SLA policy saved',
          `The targets of the ${priorityLabel(policy.priority)} priority are saved.`,
        );
        onClose();
      },
      (problem: Problem) => setErrors(problemToForm(problem, { fields: FIELDS })),
    );
  }

  const firstError = errors?.fields['firstResponseMinutes'];
  const resolutionError = errors?.fields['resolutionMinutes'];
  return (
    <SettingsDrawer
      title={`Edit the ${priorityLabel(policy.priority)} policy`}
      onClose={close}
      footer={
        <>
          <Button variant="default" onClick={close}>
            Cancel
          </Button>
          <Button onClick={save} loading={update.isPending}>
            Save policy
          </Button>
        </>
      }
    >
      <Stack gap="lg">
        <Group gap="sm">
          <Text size="sm" c="dimmed" w={64}>
            Priority
          </Text>
          <PriorityLabel level={policy.priority} label={priorityLabel(policy.priority)} />
        </Group>
        <DurationInput
          label="First response"
          value={first}
          min={MIN_MINUTES}
          max={MAX_MINUTES}
          pending={update.isPending}
          onChange={setFirst}
          onValidityChange={(valid) => setInvalid((state) => ({ ...state, first: !valid }))}
          {...(firstError ? { error: firstError } : {})}
        />
        <DurationInput
          label="Resolution"
          value={resolution}
          min={MIN_MINUTES}
          max={MAX_MINUTES}
          pending={update.isPending}
          onChange={setResolution}
          onValidityChange={(valid) => setInvalid((state) => ({ ...state, resolution: !valid }))}
          {...(resolutionError ? { error: resolutionError } : {})}
        />
        <Text size="xs" c="dimmed">
          An empty field means no target.
        </Text>
        {errors?.text ? (
          <Text role="alert" c="red" size="sm">
            {errors.text}
          </Text>
        ) : null}
        {errors?.problem ? <ProblemAlert problem={errors.problem} /> : null}
      </Stack>
    </SettingsDrawer>
  );
}

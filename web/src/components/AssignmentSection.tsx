import { useEffect, useMemo, useState } from 'react';
import { Anchor, Button, Group, Paper, Select, Stack, Text, Title, Tooltip } from '@mantine/core';
import { useForm } from '@mantine/form';
import { useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router';
import { useAuth, type Problem } from '@techorionai/constellation-ui-kit';
import { applyProblem, problemNotice, type FormErrors } from '../api/problemToForm';
import { teamKeys, useTeam, useTeamMembers, useTeams } from '../api/teams';
import {
  ticketKeys,
  useAssignTicket,
  type Ticket,
  type TicketAssignmentUpdate,
} from '../api/tickets';
import type { AssignmentValues } from '../forms/schemas';
import { useRecordValues } from '../forms/useRecordValues';
import { isUuid } from '../lib/ids';
import { notifyError, notifySuccess, notifyUndo } from '../lib/notify';
import { SCOPE } from '../lib/scopes';
import { FormMessage, LoadError } from './messages';
import { PrincipalBadge, principalType } from './PrincipalBadge';
import { TableSkeleton } from './TableSkeleton';
import { RelativeTime } from './Time';

export const CLOSED_ASSIGN_TEXT = 'A closed ticket cannot be assigned';
const FIELDS = ['teamId', 'assigneeId'];
const ASSIGN_OPTIONS = { fields: FIELDS, assign: true };
const TEAM_PAGE = { pageSize: 200 };
/** A `Select` is searchable when it has more options than this number (guideline 7). */
const SEARCHABLE_FROM = 10;

/** Gives the dirty check of the form to the page. It returns the function that removes it. */
export type RegisterGuard = (name: string, isDirty: () => boolean) => () => void;

const shortId = (id: string) => id.slice(0, 8);

function valuesOf(ticket: Ticket): AssignmentValues {
  return {
    teamId: ticket.assignment?.teamId ?? '',
    assigneeId: ticket.assignment?.assigneeId ?? '',
  };
}

/** The first line of the section: the assignee and the time of the assignment (D3). */
function Summary({ ticket }: { ticket: Ticket }) {
  const assignment = ticket.assignment;
  return (
    <Group gap="xs" aria-label="Current assignment" role="group">
      {assignment?.assigneeId ? (
        <PrincipalBadge id={assignment.assigneeId} type={assignment.assigneeType} />
      ) : (
        <Text size="sm" c="dimmed">
          Unassigned
        </Text>
      )}
      {assignment ? (
        <Text size="sm">
          Assigned <RelativeTime value={assignment.assignedAt} />
        </Text>
      ) : null}
    </Group>
  );
}

/** The assignment section of the ticket page (D3, D4). It is separate from the ticket form. */
export function AssignmentSection({
  ticket,
  register,
}: {
  ticket: Ticket;
  register: RegisterGuard;
}) {
  const canWrite = useAuth().hasScope(SCOPE.ticketWrite);
  return (
    <Paper withBorder p="md" mt="lg" component="section" aria-labelledby="assignment-title">
      <Stack gap="sm">
        <Title order={2} size="h4" id="assignment-title">
          Assignment
        </Title>
        <Summary ticket={ticket} />
        {canWrite ? (
          <AssignmentEditor ticket={ticket} register={register} />
        ) : (
          <ReadOnlyTeam ticket={ticket} />
        )}
      </Stack>
    </Paper>
  );
}

/** The team for a user without the write scope: text with no controls (D4). */
function ReadOnlyTeam({ ticket }: { ticket: Ticket }) {
  const teamId = ticket.assignment?.teamId ?? '';
  const team = useTeam(teamId, { enabled: teamId !== '' });
  if (teamId === '') return <Text size="sm">Team: No team</Text>;
  return <Text size="sm">Team: {team.data ? team.data.name : `Team ${shortId(teamId)}`}</Text>;
}

function AssignmentEditor({ ticket, register }: { ticket: Ticket; register: RegisterGuard }) {
  const { user } = useAuth();
  const client = useQueryClient();
  const assign = useAssignTicket();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const closed = ticket.status === 'closed';
  const assignment = ticket.assignment;
  const currentTeamId = assignment?.teamId ?? '';

  const teams = useTeams(TEAM_PAGE);
  const teamItems = teams.data?.items ?? [];
  // A current team outside the first page is loaded alone (D3a).
  const outside =
    currentTeamId !== '' && teams.isFetched && !teamItems.some((t) => t.id === currentTeamId);
  const currentTeam = useTeam(currentTeamId, { enabled: outside });

  // The form values follow the assignment, not the other fields of the ticket.
  const recordTeam = assignment?.teamId ?? '';
  const recordAssignee = assignment?.assigneeId ?? '';
  const record = useMemo<AssignmentValues>(
    () => ({ teamId: recordTeam, assigneeId: recordAssignee }),
    [recordTeam, recordAssignee],
  );
  const form = useForm<AssignmentValues>({ initialValues: record });
  useRecordValues(form, record);
  const { teamId, assigneeId } = form.values;
  const dirty = teamId !== record.teamId || assigneeId !== record.assigneeId;
  const isDirtyNow = () => {
    const values = form.getValues();
    const initial = form.getInitialValues();
    return values.teamId !== initial.teamId || values.assigneeId !== initial.assigneeId;
  };
  // The guard function reads the form at the time of the call, so it is registered once per `register`.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => register('assignment', isDirtyNow), [register]);

  const members = useTeamMembers(teamId, { enabled: teamId !== '' });
  const memberItems = members.data?.items ?? [];

  const teamOptions = new Map<string, string>();
  for (const team of teamItems) teamOptions.set(team.id, team.name);
  if (outside && currentTeam.data) teamOptions.set(currentTeam.data.id, currentTeam.data.name);

  const label = (id: string, type: string | undefined) =>
    user && user.sub === id
      ? `${user.name ?? 'You'} (you)`
      : `${principalType(type)} ${shortId(id)}`;
  const assigneeOptions = new Map<string, string>();
  for (const member of memberItems) {
    assigneeOptions.set(member.principalId, label(member.principalId, member.principalType));
  }
  if (assigneeId !== '' && members.isSuccess && !assigneeOptions.has(assigneeId)) {
    const type = assignment?.assigneeId === assigneeId ? assignment.assigneeType : undefined;
    assigneeOptions.set(assigneeId, `${label(assigneeId, type)} (not a member)`);
  }

  const canAssignToMe =
    teamId !== '' &&
    user !== null &&
    isUuid(user.sub) &&
    memberItems.some((member) => member.principalId === user.sub);

  /** The side effects of a failed request. They are the same for a form and for a notification. */
  function afterFailure(problem: Problem) {
    if (problem.code === 'ticket_closed') {
      void client.invalidateQueries({ queryKey: ticketKeys.detail(ticket.id) });
    } else if (problem.code === 'team_unknown' || problem.code === 'team_not_found') {
      void client.invalidateQueries({ queryKey: teamKeys.all });
    }
  }

  const saved = () => notifySuccess('Ticket assigned', 'The ticket is assigned.');

  function send(body: TicketAssignmentUpdate, done: () => void, inForm = false) {
    setGeneral(null);
    // `mutateAsync` settles after the section unmounts, so an "Undo" after the close still reports.
    assign.mutateAsync({ id: ticket.id, body }).then(
      (updated) => {
        form.setValues(valuesOf(updated));
        done();
      },
      (problem: Problem) => {
        afterFailure(problem);
        // A field of the form shows its own error. An action with no form uses a notification.
        if (inForm) setGeneral(applyProblem(form, problem, ASSIGN_OPTIONS));
        else {
          const notice = problemNotice(problem, ASSIGN_OPTIONS);
          notifyError(notice.title, notice.message);
        }
      },
    );
  }

  function save() {
    if (!dirty) return;
    send(
      { ...(teamId !== '' ? { teamId } : {}), ...(assigneeId !== '' ? { assigneeId } : {}) },
      saved,
      true,
    );
  }

  function assignToMe() {
    send({ teamId, assigneeId: 'me' }, saved);
  }

  function unassign() {
    const previous: TicketAssignmentUpdate = {
      ...(currentTeamId !== '' ? { teamId: currentTeamId } : {}),
      ...(assignment?.assigneeId ? { assigneeId: assignment.assigneeId } : {}),
    };
    const kept: TicketAssignmentUpdate = currentTeamId !== '' ? { teamId: currentTeamId } : {};
    send(kept, () =>
      notifyUndo('Ticket unassigned', 'The ticket has no assignee now.', () =>
        send(previous, saved),
      ),
    );
  }

  if (teams.isPending) return <TableSkeleton label="Loading the assignment" rows={2} />;
  if (teams.isError)
    return <LoadError problem={teams.error} onRetry={() => void teams.refetch()} />;
  if (teamItems.length === 0 && currentTeamId === '') {
    return (
      <Text size="sm">
        No teams. An admin creates teams on the{' '}
        <Anchor component={Link} to="/teams" underline="always">
          Teams page
        </Anchor>
        .
      </Text>
    );
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
      noValidate
      aria-label="Assign the ticket"
    >
      <Tooltip label={CLOSED_ASSIGN_TEXT} disabled={!closed}>
        <Stack>
          <Group align="flex-start">
            <Select
              label="Team"
              placeholder="No team"
              data={[...teamOptions].map(([value, name]) => ({ value, label: name }))}
              value={teamId === '' ? null : teamId}
              onChange={(next) => {
                const value = next ?? '';
                if (value === teamId) return;
                form.setFieldValue('teamId', value);
                form.setFieldValue('assigneeId', '');
              }}
              error={form.errors['teamId']}
              disabled={closed}
              searchable={teamOptions.size > SEARCHABLE_FROM}
              clearable
            />
            <Select
              label="Assignee"
              placeholder="No assignee"
              description={teamId === '' ? 'Select a team first' : undefined}
              data={[...assigneeOptions].map(([value, name]) => ({ value, label: name }))}
              value={assigneeId === '' ? null : assigneeId}
              onChange={(next) => form.setFieldValue('assigneeId', next ?? '')}
              error={form.errors['assigneeId']}
              disabled={closed || teamId === ''}
              clearable
            />
          </Group>
          {members.isError ? (
            <LoadError problem={members.error} onRetry={() => void members.refetch()} />
          ) : null}
          {currentTeam.isError ? (
            <LoadError problem={currentTeam.error} onRetry={() => void currentTeam.refetch()} />
          ) : null}
          <FormMessage errors={general} />
          <Group>
            <Button type="submit" disabled={closed || !dirty || assign.isPending}>
              Save assignment
            </Button>
            {canAssignToMe ? (
              <Button variant="default" onClick={assignToMe} disabled={closed || assign.isPending}>
                Assign to me
              </Button>
            ) : null}
            {assignment?.assigneeId ? (
              <Button variant="default" onClick={unassign} disabled={closed || assign.isPending}>
                Unassign
              </Button>
            ) : null}
          </Group>
        </Stack>
      </Tooltip>
    </form>
  );
}

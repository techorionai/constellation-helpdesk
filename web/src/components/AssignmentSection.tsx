import { useState } from 'react';
import type { ReactNode } from 'react';
import { Anchor, Button, Stack, Text } from '@mantine/core';
import { IconUser, IconUserCheck } from '@tabler/icons-react';
import { useIsMutating, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router';
import {
  ICON_SM,
  ICON_STROKE,
  ICON_XS,
  InlineSelect,
  PersonAvatar,
  notifyError,
  notifySuccess,
  notifyUndo,
  useAuth,
  type Problem,
  type PropertyListItem,
} from '@techorionai/constellation-ui-kit';
import { problemNotice, problemToForm } from '../api/problemToForm';
import { teamKeys, useTeam, useTeamMembers, useTeams } from '../api/teams';
import {
  ASSIGN_MUTATION_KEY,
  ticketKeys,
  useAssignTicket,
  type Ticket,
  type TicketAssignmentUpdate,
} from '../api/tickets';
import { isUuid } from '../lib/ids';
import { SCOPE } from '../lib/scopes';
import { LoadError } from './messages';
import { Person, principalName, principalType } from './Person';
import hd from './hd.module.css';
import { SAVE_FAILED_TEXT } from './TextFieldEdit';

export const CLOSED_ASSIGN_TEXT =
  'A closed ticket cannot be assigned. Change the status to assign it.';
export const SELECT_TEAM_FIRST_TEXT = 'Select a team first.';
const ASSIGN_OPTIONS = { fields: ['teamId', 'assigneeId'], assign: true };
const TEAM_PAGE = { pageSize: 200 };
/** A `Select` is searchable when it has more options than this number (guideline 7). */
const SEARCHABLE_FROM = 10;

/** The assignment of a ticket as the body of a request: the full assignment (D29). */
function bodyOf(ticket: Ticket): TicketAssignmentUpdate {
  const assignment = ticket.assignment;
  return {
    ...(assignment?.teamId ? { teamId: assignment.teamId } : {}),
    ...(assignment?.assigneeId ? { assigneeId: assignment.assigneeId } : {}),
  };
}

/** The assign action of the ticket page. The header and the side panel use it. */
function useAssign(ticket: Ticket) {
  const client = useQueryClient();
  const assign = useAssignTicket();
  // The header and the side panel each use this hook. They share one in-flight check, so two
  // assignment requests never run at the same time.
  const running = useIsMutating({ mutationKey: ASSIGN_MUTATION_KEY });

  /** The side effects of a failed request. */
  function afterFailure(problem: Problem) {
    if (problem.code === 'ticket_closed') {
      void client.invalidateQueries({ queryKey: ticketKeys.detail(ticket.id) });
    } else if (problem.code === 'team_unknown' || problem.code === 'team_not_found') {
      void client.invalidateQueries({ queryKey: teamKeys.all });
    }
  }

  /** The text of a field error for a Problem. */
  function errorText(problem: Problem): string {
    const errors = problemToForm(problem, ASSIGN_OPTIONS);
    return (
      Object.values(errors.fields)[0] ?? errors.text ?? errors.problem?.title ?? SAVE_FAILED_TEXT
    );
  }

  /**
   * Send the new assignment. On success it shows `notifyUndo` with the old assignment as the
   * undo (D6). A failure of the undo shows a red notification.
   */
  function change(
    body: TicketAssignmentUpdate,
    title: string,
    message: string,
    onFailure?: (text: string) => void,
  ): Promise<void> {
    if (client.isMutating({ mutationKey: ASSIGN_MUTATION_KEY }) > 0) return Promise.resolve();
    const previous = bodyOf(ticket);
    return assign.mutateAsync({ id: ticket.id, body }).then(
      () => {
        notifyUndo(title, message, () => {
          if (client.isMutating({ mutationKey: ASSIGN_MUTATION_KEY }) > 0) return;
          assign.mutateAsync({ id: ticket.id, body: previous }).then(
            () => notifySuccess('Change undone', 'The old assignment is back.'),
            (problem: Problem) => {
              afterFailure(problem);
              const notice = problemNotice(problem, ASSIGN_OPTIONS);
              notifyError(notice.title, notice.message);
            },
          );
        });
      },
      (problem: Problem) => {
        afterFailure(problem);
        if (onFailure) onFailure(errorText(problem));
        else {
          const notice = problemNotice(problem, ASSIGN_OPTIONS);
          notifyError(notice.title, notice.message);
        }
      },
    );
  }

  return { change, pending: running > 0 };
}

/**
 * The action "Assign to me" of the header (D33). It is available only when the user has the write
 * scope, the ticket is open and has a team, the user is a member of the team, and the user is not
 * the assignee. In all other cases `run` is `null`.
 */
export function useAssignToMe(ticket: Ticket): { run: (() => void) | null; pending: boolean } {
  const { user, hasScope } = useAuth();
  const teamId = ticket.assignment?.teamId ?? '';
  const eligible = hasScope(SCOPE.ticketWrite) && ticket.status !== 'closed' && teamId !== '';
  const members = useTeamMembers(teamId, { enabled: eligible });
  const { change, pending } = useAssign(ticket);
  if (
    !eligible ||
    user === null ||
    !isUuid(user.sub) ||
    ticket.assignment?.assigneeId === user.sub ||
    !(members.data?.items ?? []).some((member) => member.principalId === user.sub)
  ) {
    return { run: null, pending };
  }
  return {
    pending,
    run: () => {
      if (pending) return;
      void change(
        { teamId, assigneeId: 'me' },
        'Assignee changed',
        'The ticket is assigned to you.',
      );
    },
  };
}

/** The button "Assign to me" of the header. It shows from `sm`. Below `sm` the menu has the item. */
export function AssignToMeButton({ ticket }: { ticket: Ticket }) {
  const { run, pending } = useAssignToMe(ticket);
  if (!run) return null;
  return (
    <Button
      variant="default"
      visibleFrom="sm"
      loading={pending}
      leftSection={<IconUserCheck size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />}
      onClick={run}
    >
      Assign to me
    </Button>
  );
}

/** The team of a ticket as text: the read view of the team field (D32). */
function TeamRead({ ticket }: { ticket: Ticket }) {
  const teamId = ticket.assignment?.teamId ?? '';
  const team = useTeam(teamId, { enabled: teamId !== '' });
  return teamId === '' ? (
    <Text size="sm" c="dimmed">
      No team
    </Text>
  ) : (
    <Text size="sm">{team.data ? team.data.name : `Team ${teamId.slice(0, 8)}`}</Text>
  );
}

/** The ring and the text of an empty assignee (UD3). */
function UnassignedValue() {
  return (
    <span className={hd.ringText}>
      <span className={hd.emptyAvatar} aria-hidden="true">
        <IconUser size={ICON_XS} stroke={ICON_STROKE} />
      </span>
      <Text size="sm" c="dimmed" span>
        Unassigned
      </Text>
    </span>
  );
}

/**
 * The assignee and the team of a ticket as rows of a `PropertyList` (D6, D29, D32). Each change
 * saves at once and shows `notifyUndo`. A user with no write scope, or a closed ticket, sees the
 * read views. `notes` has the error texts and the hints that go below the list.
 */
export function useAssignmentItems(ticket: Ticket): {
  items: PropertyListItem[];
  notes: ReactNode;
} {
  const { user, hasScope } = useAuth();
  const canWrite = hasScope(SCOPE.ticketWrite);
  const closed = ticket.status === 'closed';
  const editable = canWrite && !closed;
  const assignment = ticket.assignment;
  const teamId = assignment?.teamId ?? '';
  const assigneeId = assignment?.assigneeId ?? '';
  const { change, pending: busy } = useAssign(ticket);
  const [pending, setPending] = useState<'team' | 'assignee' | null>(null);
  const [errors, setErrors] = useState<{ team?: string; assignee?: string }>({});

  const teams = useTeams(TEAM_PAGE, { enabled: editable });
  const teamItems = teams.data?.items ?? [];
  // A current team outside the first page is loaded alone (D29).
  const outside = teamId !== '' && teams.isFetched && !teamItems.some((team) => team.id === teamId);
  const currentTeam = useTeam(teamId, { enabled: editable && outside });
  const members = useTeamMembers(teamId, { enabled: editable && teamId !== '' });
  const memberItems = members.data?.items ?? [];

  const assigneeRead = assigneeId ? (
    <Person id={assigneeId} type={assignment?.assigneeType} size="sm" />
  ) : (
    <UnassignedValue />
  );

  if (!editable) {
    return {
      items: [
        { label: 'Assignee', value: assigneeRead },
        { label: 'Team', value: <TeamRead ticket={ticket} /> },
      ],
      notes:
        canWrite && closed ? (
          <Text size="xs" c="dimmed">
            {CLOSED_ASSIGN_TEXT}
          </Text>
        ) : null,
    };
  }

  if (teams.isPending) {
    return {
      items: [],
      notes: (
        <Text size="sm" c="dimmed" role="status">
          Loading the team
        </Text>
      ),
    };
  }
  if (teams.isError) {
    return {
      items: [],
      notes: <LoadError problem={teams.error} onRetry={() => void teams.refetch()} />,
    };
  }
  if (teamItems.length === 0 && teamId === '') {
    return {
      items: [{ label: 'Assignee', value: <UnassignedValue /> }],
      notes: (
        <Text size="sm">
          No teams. An admin creates teams on the{' '}
          <Anchor component={Link} to="/teams" underline="always">
            Teams page
          </Anchor>
          .
        </Text>
      ),
    };
  }

  const teamOptions = new Map<string, string>();
  for (const team of teamItems) teamOptions.set(team.id, team.name);
  if (outside && currentTeam.data) teamOptions.set(currentTeam.data.id, currentTeam.data.name);

  const notMember =
    assigneeId !== '' &&
    members.isSuccess &&
    !memberItems.some((m) => m.principalId === assigneeId);
  const assigneeTypes = new Map<string, string | undefined>();
  for (const member of memberItems) assigneeTypes.set(member.principalId, member.principalType);
  if (assigneeId !== '') {
    if (!assigneeTypes.has(assigneeId)) assigneeTypes.set(assigneeId, assignment?.assigneeType);
  }
  const assigneeOptions = [...assigneeTypes].map(([id, type]) => ({
    value: id,
    label: `${principalName(id, type, user)}${notMember && id === assigneeId ? ' (not a member)' : ''}`,
  }));

  function save(
    field: 'team' | 'assignee',
    body: TicketAssignmentUpdate,
    title: string,
    message: string,
  ) {
    setErrors({});
    setPending(field);
    void change(body, title, message, (text) => setErrors({ [field]: text })).finally(() =>
      setPending(null),
    );
  }

  const teamPending = pending === 'team';
  const teamBusy = teamPending || busy;
  const teamRow = (
    <InlineSelect
      variant="property"
      label="Team"
      canEdit
      clearable
      emptyText="No team"
      searchable={teamOptions.size > SEARCHABLE_FROM}
      data={[...teamOptions].map(([value, name]) => ({ value, label: name }))}
      value={teamId === '' ? null : teamId}
      pending={teamPending}
      {...(errors.team ? { error: errors.team } : {})}
      onChange={(next) => {
        if (teamBusy) return;
        if (next === null) {
          if (teamId !== '') save('team', {}, 'Team changed', 'The ticket has no team now.');
        } else if (next !== teamId) {
          save(
            'team',
            { teamId: next },
            'Team changed',
            assigneeId === '' ? 'The ticket has a new team.' : 'The ticket has no assignee now.',
          );
        }
      }}
    />
  );
  const assigneeRow =
    teamId === '' ? (
      <Stack gap={2}>
        <UnassignedValue />
        <Text size="xs" c="dimmed">
          {SELECT_TEAM_FIRST_TEXT}
        </Text>
      </Stack>
    ) : (
      <InlineSelect
        variant="property"
        label="Assignee"
        canEdit
        clearable
        searchable
        searchPlaceholder="Search people"
        emptyText="Unassigned"
        data={assigneeOptions}
        value={assigneeId === '' ? null : assigneeId}
        pending={pending === 'assignee'}
        {...(errors.assignee ? { error: errors.assignee } : {})}
        renderLeft={(id) => (
          <PersonAvatar
            type={principalType(assigneeTypes.get(id))}
            size="sm"
            {...(user && user.sub === id && user.name ? { name: user.name } : {})}
          />
        )}
        onChange={(next) => {
          if (next === null) {
            save(
              'assignee',
              teamId !== '' ? { teamId } : {},
              'Assignee changed',
              'The ticket has no assignee now.',
            );
          } else {
            save(
              'assignee',
              { teamId, assigneeId: next },
              'Assignee changed',
              'The ticket has a new assignee.',
            );
          }
        }}
      />
    );
  return {
    items: [
      { label: 'Assignee', value: assigneeRow },
      { label: 'Team', value: teamRow },
    ],
    notes: (
      <>
        {members.isError ? (
          <LoadError problem={members.error} onRetry={() => void members.refetch()} />
        ) : null}
        {currentTeam.isError ? (
          <LoadError problem={currentTeam.error} onRetry={() => void currentTeam.refetch()} />
        ) : null}
      </>
    ),
  };
}

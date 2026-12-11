import { useEffect, useRef, useState } from 'react';
import {
  ActionIcon,
  Box,
  Button,
  Group,
  Skeleton,
  Stack,
  Text,
  Title,
  VisuallyHidden,
} from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { DataTable } from 'mantine-datatable';
import { IconUserMinus, IconUserPlus } from '@tabler/icons-react';
import {
  ICON_SM,
  ICON_STROKE,
  PersonAvatar,
  ScopeGate,
  dataTableDefaults,
  useAuth,
  type Problem,
} from '@techorionai/constellation-ui-kit';
import { problemNotice } from '../api/problemToForm';
import {
  teamKeys,
  useAddMember,
  useRemoveMember,
  useTeam,
  useTeamMembers,
  type PrincipalType,
  type Team,
  type TeamMember,
} from '../api/teams';
import { isUuid } from '../lib/ids';
import { notifyError, notifySuccess, notifyUndo } from '@techorionai/constellation-ui-kit';
import { SCOPE } from '../lib/scopes';
import { AddMemberModal } from './AddMemberModal';
import { LoadError } from './messages';
import { personText, principalType } from './Person';
import { SettingsDrawer } from './SettingsDrawer';
import { RelativeTime } from './Time';
import classes from './hd.module.css';
import { useRestoreFocus } from '../lib/useRestoreFocus';

/** The drawer of one team: its members, "Add member", "Add me", and `Remove` (D5, D6). */
export function TeamDrawer({ team: listed, onClose }: { team: Team; onClose: () => void }) {
  useRestoreFocus();
  const { user, hasScope } = useAuth();
  const canWrite = hasScope(SCOPE.teamWrite);
  const client = useQueryClient();
  const detail = useTeam(listed.id);
  const team = detail.data ?? listed;
  const members = useTeamMembers(listed.id);
  const add = useAddMember();
  const remove = useRemoveMember();
  const [adding, setAdding] = useState(false);
  // The principal that the open "Remove" request removes. A second select sends nothing (D19).
  const [removing, setRemoving] = useState<string | null>(null);
  const isMember = (members.data?.items ?? []).some((member) => member.principalId === user?.sub);

  /** A red notification for a failed action. A team that is gone closes the drawer. */
  function fail(problem: Problem) {
    const notice = problemNotice(problem, { fields: [] });
    notifyError(notice.title, notice.message);
    if (problem.code === 'team_not_found') {
      void client.invalidateQueries({ queryKey: teamKeys.all });
      onClose();
    } else if (problem.code === 'team_member_not_found') {
      void client.invalidateQueries({ queryKey: teamKeys.members(listed.id) });
    }
  }

  // A team that is gone gives `team_not_found` for the members too. The drawer closes (D19).
  const membersError = members.isError ? members.error : null;
  const closedForError = useRef(false);
  useEffect(() => {
    if (membersError?.code === 'team_not_found' && !closedForError.current) {
      closedForError.current = true;
      fail(membersError);
    }
  });

  function addMember(principalId: string, type: PrincipalType, done: () => void) {
    // `mutateAsync` settles after the drawer closes, so an "Undo" after the close still reports.
    add
      .mutateAsync({ teamId: listed.id, principalId, principalType: type })
      .then(done, (problem: Problem) => fail(problem));
  }

  function addMe() {
    if (user && isUuid(user.sub)) {
      addMember(user.sub, 'user', () =>
        notifySuccess('Member added', 'The member is added to the team.'),
      );
    }
  }

  function removeMember(member: TeamMember) {
    if (removing !== null) return;
    const label = personText(member.principalId, member.principalType, user);
    setRemoving(member.principalId);
    remove
      .mutateAsync({ teamId: listed.id, principalId: member.principalId })
      .then(
        () =>
          notifyUndo('Member removed', `${label} is not a member of the team now.`, () =>
            addMember(member.principalId, member.principalType, () =>
              notifySuccess('Member added', 'The member is added to the team.'),
            ),
          ),
        (problem: Problem) => fail(problem),
      )
      .finally(() => setRemoving(null));
  }

  let body;
  if (members.isPending) {
    body = (
      <Stack gap="xs" role="status" aria-label="Loading the members">
        {Array.from({ length: 3 }, (_, index) => (
          <Skeleton key={index} h="xl" />
        ))}
      </Stack>
    );
  } else if (members.isError) {
    body = <LoadError problem={members.error} onRetry={() => void members.refetch()} />;
  } else if (members.data.items.length === 0) {
    body = <Text c="dimmed">This team has no members.</Text>;
  } else {
    body = (
      <DataTable<TeamMember>
        {...dataTableDefaults}
        minHeight={0}
        aria-label={`Members of ${team.name}`}
        idAccessor="principalId"
        records={members.data.items}
        columns={[
          {
            accessor: 'member',
            title: 'Member',
            render: (member) => (
              <Group gap={8} wrap="nowrap" align="center">
                <PersonAvatar
                  type={principalType(member.principalType)}
                  size="sm"
                  {...(user && user.sub === member.principalId && user.name
                    ? { name: user.name }
                    : {})}
                />
                <Box miw={0}>
                  <Text size="sm" className={classes.wrapAnywhere}>
                    {personText(member.principalId, member.principalType, user)}
                  </Text>
                  {/* Below sm, "Added" is a meta line below the name, not a column (DP8). */}
                  <Box className={classes.meta} hiddenFrom="sm">
                    Added <RelativeTime value={member.addedAt} />
                  </Box>
                </Box>
              </Group>
            ),
          },
          {
            accessor: 'addedAt',
            title: 'Added',
            noWrap: true,
            visibleMediaQuery: (theme) => `(min-width: ${theme.breakpoints.sm})`,
            render: (member) => (
              <Text size="sm" c="dimmed" component="span">
                <RelativeTime value={member.addedAt} />
              </Text>
            ),
          },
          ...(canWrite
            ? [
                {
                  accessor: 'remove',
                  title: <VisuallyHidden>Actions</VisuallyHidden>,
                  textAlign: 'right' as const,
                  width: 52,
                  render: (member: TeamMember) => (
                    <ActionIcon
                      variant="subtle"
                      color="gray"
                      loading={removing === member.principalId}
                      aria-label={`Remove ${personText(member.principalId, member.principalType, user)}`}
                      onClick={() => removeMember(member)}
                    >
                      <IconUserMinus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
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
    <SettingsDrawer title={team.name} onClose={onClose}>
      <Stack gap="lg">
        <Text size="sm" c="dimmed">
          {team.description ?? 'No description'}
        </Text>
        <Group justify="space-between" align="center">
          <Title order={3}>Members</Title>
          <ScopeGate scope={SCOPE.teamWrite}>
            <Group gap="xs">
              {user && isUuid(user.sub) && members.data && !isMember ? (
                <Button variant="default" size="sm" onClick={addMe} loading={add.isPending}>
                  Add me
                </Button>
              ) : null}
              <Button
                size="sm"
                leftSection={
                  <IconUserPlus size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
                }
                onClick={() => setAdding(true)}
              >
                Add member
              </Button>
            </Group>
          </ScopeGate>
        </Group>
        {body}
      </Stack>
      {adding ? <AddMemberModal teamId={listed.id} onClose={() => setAdding(false)} /> : null}
    </SettingsDrawer>
  );
}

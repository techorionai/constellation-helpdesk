import { useEffect, useRef, useState } from 'react';
import { Button, Drawer, Group, Skeleton, Stack, Table, Text } from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { ScopeGate, useAuth, type Problem } from '@techorionai/constellation-ui-kit';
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
import { Person, personText } from './Person';
import { RelativeTime } from './Time';
import { useRestoreFocus } from '../lib/useRestoreFocus';

/** The drawer of one team: its members, "Add member", "Add me", and `Remove` (D5, D6). */
export function TeamDrawer({ team: listed, onClose }: { team: Team; onClose: () => void }) {
  useRestoreFocus();
  const { user } = useAuth();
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
      <Table.ScrollContainer minWidth={0}>
        <Table withTableBorder aria-label={`Members of ${team.name}`}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Member</Table.Th>
              <Table.Th>Added</Table.Th>
              <ScopeGate scope={SCOPE.teamWrite}>
                <Table.Th>Actions</Table.Th>
              </ScopeGate>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {members.data.items.map((member) => (
              <Table.Tr key={member.principalId}>
                <Table.Td>
                  <Person id={member.principalId} type={member.principalType} />
                </Table.Td>
                <Table.Td>
                  <RelativeTime value={member.addedAt} />
                </Table.Td>
                <ScopeGate scope={SCOPE.teamWrite}>
                  <Table.Td>
                    <Button
                      variant="default"
                      size="compact-sm"
                      aria-label={`Remove ${personText(member.principalId, member.principalType, user)}`}
                      onClick={() => removeMember(member)}
                      loading={removing === member.principalId}
                    >
                      Remove
                    </Button>
                  </Table.Td>
                </ScopeGate>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    );
  }

  return (
    <Drawer
      opened
      onClose={onClose}
      closeButtonProps={{ 'aria-label': 'Close' }}
      attributes={{ header: { role: 'presentation' } }}
      title={`Team ${team.name}`}
      position="right"
      size="lg"
    >
      <Stack>
        {team.description ? <Text>{team.description}</Text> : null}
        <ScopeGate scope={SCOPE.teamWrite}>
          <Group>
            <Button onClick={() => setAdding(true)}>Add member</Button>
            {user && isUuid(user.sub) && members.data && !isMember ? (
              <Button variant="default" onClick={addMe} loading={add.isPending}>
                Add me
              </Button>
            ) : null}
          </Group>
        </ScopeGate>
        {body}
      </Stack>
      {adding ? <AddMemberModal teamId={listed.id} onClose={() => setAdding(false)} /> : null}
    </Drawer>
  );
}

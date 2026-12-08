import { useState } from 'react';
import { Button, Group, Modal, Stack, Text } from '@mantine/core';
import { problemToForm, type FormErrors } from '../api/problemToForm';
import { useDeleteTeam, type Team } from '../api/teams';
import { notifyError, notifySuccess } from '@techorionai/constellation-ui-kit';
import { FormMessage } from './messages';
import { useRestoreFocus } from '../lib/useRestoreFocus';

/**
 * The confirmation of "Delete team" (guideline 10.4). The kit `ConfirmAction` opens only from its
 * own button, and this action starts in a row menu. So this modal has the same texts and a red
 * button that repeats the verb. A refusal shows in the modal.
 */
export function DeleteTeamModal({ team, onClose }: { team: Team; onClose: () => void }) {
  useRestoreFocus();
  const remove = useDeleteTeam();
  const [error, setError] = useState<FormErrors | null>(null);

  function confirm() {
    setError(null);
    remove.mutate(team.id, {
      onSuccess: () => {
        notifySuccess('Team deleted', 'The team is deleted.');
        onClose();
      },
      onError: (problem) => {
        if (problem.code === 'team_not_found') {
          notifyError('Team not found', 'The team does not exist now.');
          onClose();
          return;
        }
        setError(problemToForm(problem, { fields: [] }));
      },
    });
  }

  return (
    <Modal
      opened
      onClose={onClose}
      closeButtonProps={{ 'aria-label': 'Close' }}
      attributes={{ header: { role: 'presentation' } }}
      title="Delete team"
    >
      <Stack>
        <Text>
          The team {team.name} is deleted. Its members lose their membership. You cannot undo this.
        </Text>
        <FormMessage errors={error} />
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            Cancel
          </Button>
          <Button color="red" onClick={confirm} loading={remove.isPending}>
            Delete team
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}

import { useState } from 'react';
import { Button, Group, Modal, SegmentedControl, Stack, Text, TextInput } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { applyProblem, type FormErrors } from '../api/problemToForm';
import { useAddMember } from '../api/teams';
import { memberSchema, type MemberValues } from '../forms/schemas';
import { notifyError, notifySuccess } from '@techorionai/constellation-ui-kit';
import { FormMessage } from './messages';
import { useRestoreFocus } from '../lib/useRestoreFocus';

const FIELDS = ['principalType', 'principalId'];

/**
 * The modal of "Add member". The admin chooses the type and types the ID of the principal,
 * because no identity search exists (D6). The parent mounts it only when it is open.
 */
export function AddMemberModal({ teamId, onClose }: { teamId: string; onClose: () => void }) {
  useRestoreFocus();
  const add = useAddMember();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const form = useForm<MemberValues>({
    initialValues: { principalType: 'user', principalId: '' },
    validate: schemaResolver(memberSchema, { sync: true }),
  });

  function submit(values: MemberValues) {
    setGeneral(null);
    add.mutate(
      {
        teamId,
        principalType: values.principalType,
        principalId: values.principalId.trim().toLowerCase(),
      },
      {
        onSuccess: () => {
          notifySuccess('Member added', 'The member is added to the team.');
          onClose();
        },
        onError: (problem) => {
          if (problem.code === 'team_not_found') {
            notifyError('Team not found', 'The team does not exist now.');
            onClose();
            return;
          }
          setGeneral(applyProblem(form, problem, { fields: FIELDS }));
        },
      },
    );
  }

  return (
    <Modal
      opened
      onClose={onClose}
      closeButtonProps={{ 'aria-label': 'Close' }}
      attributes={{ header: { role: 'presentation' } }}
      title="Add member"
    >
      <form onSubmit={form.onSubmit(submit)} noValidate aria-label="Add member">
        <Stack>
          <Stack gap={4}>
            <Text size="sm" fw={500} id="member-type-label">
              Type
            </Text>
            <SegmentedControl
              aria-labelledby="member-type-label"
              data={[
                { value: 'user', label: 'User' },
                { value: 'agent', label: 'Agent' },
              ]}
              {...form.getInputProps('principalType')}
            />
          </Stack>
          <TextInput
            label="ID"
            description="The user ID or the agent ID."
            {...form.getInputProps('principalId')}
          />
          <FormMessage errors={general} />
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={add.isPending}>
              Add member
            </Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
}

import { useState } from 'react';
import { Button, Group, Modal, Stack, TextInput, Textarea } from '@mantine/core';
import { schemaResolver, useForm } from '@mantine/form';
import { applyProblem, type FormErrors } from '../api/problemToForm';
import { useCreateTeam, useUpdateTeam, type Team, type TeamUpdate } from '../api/teams';
import { teamSchema, teamUpdateSchema, type TeamValues } from '../forms/schemas';
import { notifyError, notifySuccess } from '@techorionai/constellation-ui-kit';
import { FormMessage } from './messages';
import { useRestoreFocus } from '../lib/useRestoreFocus';

const FIELDS = ['name', 'description'];

/**
 * The request body of a rename. It has only the fields that changed. An empty description is never
 * sent, because the API cannot clear it (D6).
 */
export function teamChanges(values: TeamValues, initial: TeamValues): TeamUpdate {
  const body: TeamUpdate = {};
  if (values.name !== initial.name) body.name = values.name;
  if (values.description !== initial.description && values.description !== '') {
    body.description = values.description;
  }
  return body;
}

/**
 * The modal of "New team" (no `team`) and of "Rename" (with `team`). The parent mounts it only
 * when it is open, so the form starts new each time.
 */
export function TeamFormModal({ team, onClose }: { team?: Team; onClose: () => void }) {
  useRestoreFocus();
  const create = useCreateTeam();
  const update = useUpdateTeam();
  const [general, setGeneral] = useState<FormErrors | null>(null);
  const initial: TeamValues = { name: team?.name ?? '', description: team?.description ?? '' };
  const form = useForm<TeamValues>({
    mode: 'uncontrolled',
    initialValues: initial,
    validate: schemaResolver(team ? teamUpdateSchema(team.description !== undefined) : teamSchema, {
      sync: true,
    }),
    validateInputOnBlur: true,
    onValuesChange: () =>
      setChanged(Object.keys(teamChanges(form.getValues(), initial)).length > 0),
  });
  const [changed, setChanged] = useState(team === undefined);

  function fail(problem: Parameters<typeof applyProblem>[1]) {
    if (problem.code === 'team_not_found') {
      notifyError('Team not found', 'The team does not exist now.');
      onClose();
      return;
    }
    setGeneral(applyProblem(form, problem, { fields: FIELDS }));
  }

  function submit(values: TeamValues) {
    setGeneral(null);
    if (team) {
      const body = teamChanges(values, initial);
      if (Object.keys(body).length === 0) return;
      update.mutate(
        { id: team.id, body },
        {
          onSuccess: () => {
            notifySuccess('Team saved', 'The changes to the team are saved.');
            onClose();
          },
          onError: fail,
        },
      );
      return;
    }
    create.mutate(
      {
        name: values.name,
        ...(values.description !== '' ? { description: values.description } : {}),
      },
      {
        onSuccess: () => {
          notifySuccess('Team created', 'The team is created.');
          onClose();
        },
        onError: fail,
      },
    );
  }

  const pending = create.isPending || update.isPending;
  const title = team ? 'Rename team' : 'New team';
  return (
    <Modal
      opened
      onClose={onClose}
      closeButtonProps={{ 'aria-label': 'Close' }}
      attributes={{ header: { role: 'presentation' } }}
      title={title}
    >
      <form onSubmit={form.onSubmit(submit)} noValidate aria-label={title}>
        <Stack>
          <TextInput label="Name" key={form.key('name')} {...form.getInputProps('name')} />
          <Textarea
            label="Description"
            rows={3}
            key={form.key('description')}
            {...form.getInputProps('description')}
          />
          <FormMessage errors={general} />
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!changed || pending} loading={pending}>
              {team ? 'Save' : 'Create team'}
            </Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  );
}

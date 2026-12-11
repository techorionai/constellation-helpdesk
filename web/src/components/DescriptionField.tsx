import { useEffect, useRef } from 'react';
import { ActionIcon, Group, Paper, Spoiler, Text, Title } from '@mantine/core';
import { IconPencil } from '@tabler/icons-react';
import { ICON_SM, ICON_STROKE } from '@techorionai/constellation-ui-kit';
import classes from './DescriptionField.module.css';
import { TextFieldEdit } from './TextFieldEdit';

/** The height of 3 lines of text with the size `sm` (line height 1.55). */
const THREE_LINES = 65;

/**
 * The description of a ticket (UD8). The panel has the h2 "Description", the "Edit description"
 * button, and the text in a `Spoiler` with a maximum of 3 lines. The edit view is
 * `TextFieldEdit`. An empty text of a ticket that has a description gives an error, because the
 * API cannot remove it. An empty text of a ticket with no description closes the edit view with
 * no request.
 */
export function DescriptionField({
  value,
  canEdit,
  editing,
  onEditingChange,
  onSave,
  validate,
}: {
  /** The description. An empty text means that the ticket has none. */
  value: string;
  canEdit: boolean;
  /** The page owns the state, so the guard for unsaved changes can read it. */
  editing: boolean;
  onEditingChange: (editing: boolean) => void;
  onSave: (value: string) => Promise<void>;
  validate: (value: string) => string | null;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const restoreFocus = useRef(false);

  useEffect(() => {
    if (!editing && restoreFocus.current) {
      restoreFocus.current = false;
      button.current?.focus();
    }
  });

  if (editing) {
    return (
      <Paper p={{ base: 'md', sm: 'lg' }}>
        <TextFieldEdit
          label="Description"
          value={value}
          multiline
          onSave={onSave}
          validate={validate}
          onClose={() => {
            restoreFocus.current = true;
            onEditingChange(false);
          }}
        />
      </Paper>
    );
  }
  return (
    <Paper
      p={{ base: 'md', sm: 'lg' }}
      component="section"
      aria-labelledby="ticket-description-label"
    >
      <Group justify="space-between" mb={6} wrap="nowrap">
        <Title order={2} id="ticket-description-label">
          Description
        </Title>
        {canEdit ? (
          <ActionIcon
            ref={button}
            variant="subtle"
            color="gray"
            aria-label="Edit description"
            onClick={() => onEditingChange(true)}
          >
            <IconPencil size={ICON_SM} stroke={ICON_STROKE} aria-hidden="true" />
          </ActionIcon>
        ) : null}
      </Group>
      {value === '' ? (
        <Text size="sm" c="dimmed">
          No description
        </Text>
      ) : (
        <Spoiler maxHeight={THREE_LINES} showLabel="Show all" hideLabel="Show less">
          <Text size="sm" className={classes.text}>
            {value}
          </Text>
        </Spoiler>
      )}
    </Paper>
  );
}

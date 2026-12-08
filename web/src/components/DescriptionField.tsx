import { useEffect, useRef } from 'react';
import { ActionIcon, Group, Spoiler, Text } from '@mantine/core';
import { IconPencil } from '@tabler/icons-react';
import { ICON_SM, ICON_STROKE_SM } from '@techorionai/constellation-ui-kit';
import classes from './DescriptionField.module.css';
import { TextFieldEdit } from './TextFieldEdit';

/** The height of 3 lines of text. The text of the page has a line height of 1.55 (D28). */
const THREE_LINES = 72;

/**
 * The description of a ticket (D28 of plan 024). The read view has the label "Description", the
 * text in a `Spoiler` with a maximum of 3 lines, and the "Edit description" button next to the
 * label, outside the `Spoiler`. The edit view is `TextFieldEdit`. An empty text of a ticket that
 * has a description gives an error, because the API cannot remove it. An empty text of a ticket
 * with no description closes the edit view with no request.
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
    );
  }
  return (
    <section aria-labelledby="ticket-description-label">
      <Group gap="xs" align="center">
        <Text size="sm" c="dimmed" id="ticket-description-label">
          Description
        </Text>
        {canEdit ? (
          <ActionIcon
            ref={button}
            variant="subtle"
            color="gray"
            aria-label="Edit description"
            onClick={() => onEditingChange(true)}
          >
            <IconPencil size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
          </ActionIcon>
        ) : null}
      </Group>
      {value === '' ? (
        <Text c="dimmed">No description</Text>
      ) : (
        <Spoiler maxHeight={THREE_LINES} showLabel="Show all" hideLabel="Show less">
          <Text className={classes.text}>{value}</Text>
        </Spoiler>
      )}
    </section>
  );
}

import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { Box, Button, Group, Textarea, TextInput } from '@mantine/core';
import type { Problem } from '@techorionai/constellation-ui-kit';
import { problemToForm } from '../api/problemToForm';

/** The text of the error when a save rejects with no message. */
export const SAVE_FAILED_TEXT = 'The change was not saved. Try again.';

/** The error text of a Problem for one field of an in-place edit. */
export function problemText(problem: Problem, field: string): string {
  const errors = problemToForm(problem, { fields: [field] });
  return errors.fields[field] ?? errors.text ?? errors.problem?.title ?? SAVE_FAILED_TEXT;
}

/**
 * The edit view of a text field (D8 of plan 024). It follows the `InlineText` rules of the kit
 * (D13, D22 of the kit plan): "Save" is never disabled and shows `loading` while the save runs.
 * `Escape` and "Cancel" call `onClose`. A save that rejects keeps the text and shows the error
 * below the input with `aria-invalid`. The page owns the read view, so the page can open the
 * edit view from a button outside this component, for example the "Edit subject" button of the
 * header. The page returns the focus to its button in `onClose`.
 */
export function TextFieldEdit({
  label,
  value,
  onSave,
  onClose,
  validate,
  multiline = false,
}: {
  label: string;
  value: string;
  /** Saves the new value. A rejection keeps the edit view open and shows the error message. */
  onSave: (value: string) => Promise<void>;
  onClose: () => void;
  /** Returns the error text for a value that is not valid, or `null`. */
  validate?: (value: string) => string | null;
  multiline?: boolean;
}) {
  const [draft, setDraft] = useState(value);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const input = useRef<HTMLInputElement & HTMLTextAreaElement>(null);
  const focusInput = useRef(true);

  useEffect(() => {
    if (focusInput.current) {
      focusInput.current = false;
      input.current?.focus();
    }
  });

  async function submit(event?: FormEvent) {
    event?.preventDefault();
    if (saving) return;
    const problem = validate?.(draft) ?? null;
    if (problem) {
      setError(problem);
      focusInput.current = true;
      return;
    }
    if (draft === value) {
      onClose();
      return;
    }
    setSaving(true);
    try {
      await onSave(draft);
      setSaving(false);
      onClose();
    } catch (caught) {
      setSaving(false);
      const message = caught instanceof Error && caught.message ? caught.message : '';
      setError(message || SAVE_FAILED_TEXT);
      focusInput.current = true;
    }
  }

  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === 'Escape' && !saving) {
      event.preventDefault();
      event.stopPropagation();
      onClose();
    }
  };

  const common = {
    label,
    value: draft,
    error,
    readOnly: saving,
    onKeyDown,
    onChange: (event: { currentTarget: { value: string } }) => setDraft(event.currentTarget.value),
  };
  return (
    <Box
      component="form"
      // An input is 640px wide or less (guideline 7).
      maw="40rem"
      onSubmit={(event: FormEvent) => void submit(event)}
      noValidate
      aria-label={`Edit ${label.toLowerCase()}`}
    >
      {multiline ? (
        <Textarea ref={input} minRows={3} rows={3} resize="vertical" {...common} />
      ) : (
        <TextInput ref={input} {...common} />
      )}
      <Group mt="xs" mb="md" gap="xs">
        <Button type="submit" size="compact-md" loading={saving}>
          Save
        </Button>
        <Button
          type="button"
          size="compact-md"
          variant="default"
          onClick={() => {
            if (!saving) onClose();
          }}
        >
          Cancel
        </Button>
      </Group>
    </Box>
  );
}

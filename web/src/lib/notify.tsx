import { Button, Group, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';

/**
 * Show the notification of a successful change (guideline section 10.2). The message is one
 * sentence with no personal data.
 */
export function notifySuccess(title: string, message: string): void {
  notifications.show({ color: 'green', title, message, autoClose: 4000 });
}

/**
 * Show a successful change that the user can undo (guideline section 10.4). The notification has an
 * "Undo" button. It stays for 8 seconds. The button closes it and runs `onUndo`.
 */
export function notifyUndo(title: string, message: string, onUndo: () => void): void {
  const id = `undo-${Date.now()}-${Math.random().toString(36).slice(2)}`;
  notifications.show({
    id,
    color: 'green',
    title,
    message: (
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Text size="sm">{message}</Text>
        <Button
          size="compact-sm"
          variant="default"
          onClick={() => {
            notifications.hide(id);
            onUndo();
          }}
        >
          Undo
        </Button>
      </Group>
    ),
    autoClose: 8000,
  });
}

/** Show a red notification for an error that has no form (guideline section 10.1). */
export function notifyError(title: string, message: string): void {
  notifications.show({ color: 'red', title, message, autoClose: false, withCloseButton: true });
}

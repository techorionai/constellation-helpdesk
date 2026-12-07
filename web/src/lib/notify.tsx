import { notifications } from '@mantine/notifications';

/**
 * Show the notification of a successful change (guideline section 10.2). The message is one
 * sentence with no personal data.
 */
export function notifySuccess(title: string, message: string): void {
  notifications.show({ color: 'green', title, message, autoClose: 4000 });
}

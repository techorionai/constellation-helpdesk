import { useEffect } from 'react';
import { Text } from '@mantine/core';
import { modals } from '@mantine/modals';
import { useBlocker } from 'react-router';

export const UNSAVED_TITLE = 'Unsaved changes';
export const UNSAVED_TEXT =
  'The form has changes that are not saved. If you leave the page, the changes are lost. You cannot undo this.';

/**
 * Ask before the user leaves a page with a changed form (guideline section 7.4). `isDirty` runs at
 * the time of the navigation, so it reads the state of an uncontrolled form. A change of the query
 * text only is not a new page. Use one guard for each page, because a router has one blocker.
 */
export function useUnsavedChangesGuard(isDirty: () => boolean) {
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      currentLocation.pathname !== nextLocation.pathname && isDirty(),
  );

  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    let leave = false;
    modals.openConfirmModal({
      title: UNSAVED_TITLE,
      children: <Text size="sm">{UNSAVED_TEXT}</Text>,
      labels: { confirm: 'Leave page', cancel: 'Stay on page' },
      confirmProps: { color: 'red' },
      onConfirm: () => {
        leave = true;
        blocker.proceed();
      },
      // The modal closes also with Escape and with a click outside it. Then the user stays.
      onClose: () => {
        if (!leave) blocker.reset();
      },
    });
  }, [blocker]);
}
/**
 * Ask before a changed form closes, with the question modal of guideline section 7.4 (D18).
 * "Leave page" calls `onLeave`. "Stay on page" and the close of the modal change nothing.
 */
export function askLeave(onLeave: () => void) {
  modals.openConfirmModal({
    title: UNSAVED_TITLE,
    children: <Text size="sm">{UNSAVED_TEXT}</Text>,
    labels: { confirm: 'Leave page', cancel: 'Stay on page' },
    confirmProps: { color: 'red' },
    onConfirm: onLeave,
  });
}

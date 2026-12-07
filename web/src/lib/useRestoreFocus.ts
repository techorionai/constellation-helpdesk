import { useEffect, useState } from 'react';

/** The element that has the focus now, or the target of its menu when it is an item of a menu. */
function openerId(element: Element | null): { element: HTMLElement | null; menuTarget: string } {
  const html = element instanceof HTMLElement && element !== document.body ? element : null;
  const menuTarget = html?.closest('[role="menu"]')?.getAttribute('aria-labelledby') ?? '';
  return { element: html, menuTarget };
}

/**
 * Returns the focus to the control that opened an overlay. A page that mounts an overlay only while
 * it is open removes it at once, so Mantine cannot return the focus. Call this hook in the overlay.
 * The focus returns only if it is lost, that is on `body`. An item of a menu returns the focus to
 * the button of the menu.
 */
export function useRestoreFocus() {
  const [opener] = useState(() => openerId(document.activeElement));
  useEffect(() => {
    return () => {
      const { element, menuTarget } = opener;
      window.setTimeout(() => {
        if (document.activeElement && document.activeElement !== document.body) return;
        const target =
          element && element.isConnected
            ? element
            : menuTarget
              ? document.getElementById(menuTarget)
              : null;
        target?.focus();
      }, 0);
    };
  }, [opener]);
}

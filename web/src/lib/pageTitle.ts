import { useDocumentTitle } from '@mantine/hooks';

/** The app name. It ends each document title (guideline 5.2). */
export const APP_NAME = 'Helpdesk';

/**
 * Sets the document title to "<page> - Helpdesk". A `null` page does not change the title, so a
 * component that renders a child with its own title can leave the title to the child (D15).
 */
export function usePageTitle(page: string | null): void {
  useDocumentTitle(page === null ? '' : `${page} - ${APP_NAME}`);
}

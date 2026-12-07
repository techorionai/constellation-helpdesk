import { NotFoundPage } from '@techorionai/constellation-ui-kit';
import { usePageTitle } from '../lib/pageTitle';

/** The page for a path that the app does not have. It sets its own title (D4, D15). */
export function NotFound() {
  usePageTitle('Page not found');
  return <NotFoundPage homePath="/tickets" homeLabel="Go to the tickets" />;
}

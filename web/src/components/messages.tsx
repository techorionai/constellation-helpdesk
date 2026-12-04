import { Text } from '@mantine/core';
import { ProblemAlert, type Problem } from '@techorionai/constellation-ui-kit';
import type { FormErrors } from '../api/problemToForm';

/** The text of a page load with the status 403 (guideline section 8.3). */
export const NO_PERMISSION_TEXT = 'You do not have permission to see this page.';

/**
 * The error of a data load. A 403 shows the permission text. Another Problem shows in
 * `ProblemAlert` with a "Try again" button that calls `onRetry`.
 */
export function LoadError({ problem, onRetry }: { problem: Problem; onRetry?: () => void }) {
  if (problem.status === 403) return <Text role="alert">{NO_PERMISSION_TEXT}</Text>;
  return <ProblemAlert problem={problem} {...(onRetry ? { onRetry } : {})} />;
}

/** The general error of a form: a text or a Problem. */
export function FormMessage({ errors }: { errors: FormErrors | null }) {
  if (!errors) return null;
  return (
    <>
      {errors.text ? (
        <Text role="alert" c="red">
          {errors.text}
        </Text>
      ) : null}
      {errors.problem ? <ProblemAlert problem={errors.problem} /> : null}
    </>
  );
}

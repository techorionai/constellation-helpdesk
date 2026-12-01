import { Text } from '@mantine/core';
import { ProblemAlert, type Problem } from '@techorionai/constellation-ui-kit';
import { FORBIDDEN_TEXT, type FormErrors } from '../api/problemToForm';

export function formatTime(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

/** The error of a page load. A 403 shows the role text. */
export function LoadError({ problem }: { problem: Problem }) {
  if (problem.status === 403 && problem.code === 'insufficient_scope') {
    return <Text role="alert">{FORBIDDEN_TEXT}</Text>;
  }
  return <ProblemAlert problem={problem} />;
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

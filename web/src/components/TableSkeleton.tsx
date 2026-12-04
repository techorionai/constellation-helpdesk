import { Skeleton, Stack } from '@mantine/core';

/** The first load of a table or a list (guideline section 8.3). */
export function TableSkeleton({ label, rows = 5 }: { label: string; rows?: number }) {
  return (
    <Stack gap="xs" role="status" aria-label={label}>
      {Array.from({ length: rows }, (_, index) => (
        <Skeleton key={index} h="xl" />
      ))}
    </Stack>
  );
}

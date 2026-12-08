import { useEffect, useId, useRef } from 'react';
import { Button, Group, Loader, Select, Text } from '@mantine/core';
import { ProblemAlert, formatListRange, type Problem } from '@techorionai/constellation-ui-kit';
import { PAGE_SIZES, type ListParams } from '../lib/paging';

export const INVALID_PAGE_TEXT = 'This page link is not valid.';

const SIZE_OPTIONS = PAGE_SIZES.map((size) => String(size));

/**
 * The pager of a list with a cursor (D2). The API gives no total count and no previous-page token,
 * so the pager has "First page", "Next page", the range text, and the text "Page N". The back
 * button of the browser goes to the previous page (D27 of plan 024):
 *
 * - With one page, the pager is not in the DOM. All items show, so the page size has no effect.
 * - "First page" shows only after the first page. "Next page" shows only with a next page token.
 *   No pager button is disabled.
 * - While the next page loads, the list shows the old rows and their token. "Next page" stays,
 *   shows a loader, sends nothing, and keeps the focus. When the loaded page is the last page,
 *   "Next page" goes away and the focus goes to "First page".
 */
export function ListPager({
  list,
  nextPageToken,
  loading = false,
  label,
  count,
}: {
  list: ListParams;
  nextPageToken: string | undefined;
  /** True while the list shows the old rows and the next rows load (`isPlaceholderData`). */
  loading?: boolean;
  /** The name of the list for the accessible name of the pager, for example "tickets". */
  label: string;
  /** The number of items on this page, for the range text, for example "1 to 25" (D4). */
  count?: number;
}) {
  const { paging } = list;
  const sizeId = useId();
  const firstButton = useRef<HTMLButtonElement>(null);
  const movedNext = useRef(false);
  const token = loading ? undefined : nextPageToken;
  const settledNoNext = !loading && nextPageToken === undefined;

  useEffect(() => {
    if (!movedNext.current || loading) return;
    movedNext.current = false;
    if (settledNoNext) firstButton.current?.focus();
  }, [loading, settledNoNext]);

  const first = paging.pageToken !== undefined;
  const hasNext = loading || nextPageToken !== undefined;
  if (!first && !hasNext) return null;
  const range =
    count !== undefined && paging.page !== undefined
      ? formatListRange((paging.page - 1) * paging.pageSize + 1, count)
      : '';
  return (
    <Group
      mt="md"
      justify="space-between"
      align="center"
      component="nav"
      aria-label={`Pages of ${label}`}
    >
      <Group gap="xs">
        {range ? <Text>{range}</Text> : null}
        {first ? (
          <Button ref={firstButton} variant="default" onClick={() => list.firstPage()}>
            First page
          </Button>
        ) : null}
        {paging.page !== undefined ? <Text>Page {paging.page}</Text> : null}
        {hasNext ? (
          // Not `disabled`: a disabled button loses the focus. The loader is the visible reason.
          <Button
            variant="default"
            aria-busy={loading || undefined}
            leftSection={loading ? <Loader size={14} color="currentColor" /> : undefined}
            onClick={() => {
              if (!token) return;
              movedNext.current = true;
              list.nextPage(token);
            }}
          >
            Next page
          </Button>
        ) : null}
      </Group>
      <Group gap="xs" wrap="nowrap" component="div">
        <Text component="label" htmlFor={sizeId}>
          Rows per page
        </Text>
        <Select
          id={sizeId}
          w={80}
          data={SIZE_OPTIONS}
          value={String(paging.pageSize)}
          allowDeselect={false}
          onChange={(value) => value && list.setPageSize(Number(value))}
        />
      </Group>
    </Group>
  );
}

/** True for the error of a page token that the API does not accept. */
export function isInvalidPageToken(problem: Problem): boolean {
  return problem.status === 400 && problem.code === 'invalid_page_token';
}

/**
 * The error of a page link that is not valid (D2). A retry gives the same error, so the action
 * goes to the first page. The filters stay.
 */
export function InvalidPageAlert({ problem, list }: { problem: Problem; list: ListParams }) {
  return (
    <>
      <ProblemAlert problem={{ ...problem, title: INVALID_PAGE_TEXT, detail: undefined }} />
      <Group mt="md">
        <Button variant="default" onClick={() => list.firstPage()}>
          First page
        </Button>
      </Group>
    </>
  );
}

import { Button, Group, Select, Text } from '@mantine/core';
import { ProblemAlert, type Problem } from '@techorionai/constellation-ui-kit';
import { PAGE_SIZES, type ListParams } from '../lib/paging';

export const INVALID_PAGE_TEXT = 'This page link is not valid.';

const SIZE_OPTIONS = PAGE_SIZES.map((size) => String(size));

/**
 * The pager of a list with a cursor (D2). The API gives no total count and no previous-page token,
 * so the pager has "First page", "Next page", and the text "Page N". The back button of the browser
 * goes to the previous page.
 */
export function ListPager({
  list,
  nextPageToken,
  label,
}: {
  list: ListParams;
  nextPageToken: string | undefined;
  /** The name of the list for the accessible name of the pager, for example "tickets". */
  label: string;
}) {
  const { paging } = list;
  return (
    <Group mt="md" justify="space-between" component="nav" aria-label={`Pages of ${label}`}>
      <Group gap="xs">
        <Button
          variant="default"
          disabled={paging.pageToken === undefined}
          onClick={() => list.firstPage()}
        >
          First page
        </Button>
        {paging.page !== undefined ? <Text>Page {paging.page}</Text> : null}
        <Button
          variant="default"
          disabled={!nextPageToken}
          onClick={() => nextPageToken && list.nextPage(nextPageToken)}
        >
          Next page
        </Button>
      </Group>
      <Select
        label="Rows per page"
        data={SIZE_OPTIONS}
        value={String(paging.pageSize)}
        allowDeselect={false}
        onChange={(value) => value && list.setPageSize(Number(value))}
      />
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

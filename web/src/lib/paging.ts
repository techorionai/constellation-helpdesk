import { useSearchParams } from 'react-router';

/** The page sizes of a list (guideline section 9.4, D3). */
export const PAGE_SIZES = [25, 50, 100] as const;
export const DEFAULT_PAGE_SIZE = 25;

/** The API gives the newest records of a list first and has no sort parameter (D2). */
export const NEWEST_FIRST = 'Newest first.';

/** The names of the paging values in the URL. */
const PAGING_KEYS = ['pageToken', 'page'];

export interface Paging {
  /** The page size of the URL. A value that is not in `PAGE_SIZES` gives 25. */
  pageSize: number;
  /** The page token of the URL. No token is the first page. */
  pageToken: string | undefined;
  /**
   * The page number for the text "Page N". It is 1 without a page token. It is undefined when the
   * URL has a page token and `page` is not an integer of 2 or more (D2).
   */
  page: number | undefined;
}

/** Read the paging values of a list from the URL (D2, D3). */
export function readPaging(params: URLSearchParams): Paging {
  const size = Number(params.get('pageSize'));
  const pageSize = (PAGE_SIZES as readonly number[]).includes(size) ? size : DEFAULT_PAGE_SIZE;
  const pageToken = params.get('pageToken') || undefined;
  if (pageToken === undefined) return { pageSize, pageToken, page: 1 };
  const raw = params.get('page') ?? '';
  const page = /^[0-9]+$/.test(raw) && Number(raw) >= 2 ? Number(raw) : undefined;
  return { pageSize, pageToken, page };
}

/**
 * The URL state of a list: the filters, the page size, and the page (D2). Each change is a new
 * history entry, so the back button of the browser goes to the previous page.
 */
export function useListParams() {
  const [params, setParams] = useSearchParams();
  const paging = readPaging(params);

  /** Change the URL. A change of a filter or of the page size clears the page. */
  function change(update: (next: URLSearchParams) => void) {
    const next = new URLSearchParams(params);
    update(next);
    for (const key of PAGING_KEYS) next.delete(key);
    setParams(next);
  }

  return {
    params,
    paging,
    /** Set or clear one filter. The page goes back to the first page. */
    setFilter(name: string, value: string | null) {
      change((next) => {
        if (value) next.set(name, value);
        else next.delete(name);
      });
    },
    /** Clear the filters of `names`. The page goes back to the first page. */
    clearFilters(names: readonly string[]) {
      change((next) => {
        for (const name of names) next.delete(name);
      });
    },
    /** Set the page size. The page goes back to the first page. */
    setPageSize(size: number) {
      change((next) => next.set('pageSize', String(size)));
    },
    /** Go to the first page. The filters and the page size stay. */
    firstPage() {
      change(() => undefined);
    },
    /** Go to the next page with the token of the API. */
    nextPage(token: string) {
      const next = new URLSearchParams(params);
      next.set('pageToken', token);
      if (paging.page !== undefined) next.set('page', String(paging.page + 1));
      else next.delete('page');
      setParams(next);
    },
  };
}

export type ListParams = ReturnType<typeof useListParams>;

import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { act, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { focusManager, keepPreviousData, useQuery } from '@tanstack/react-query';
import { renderApp, testQueryClient } from '../test/render';
import { useFetchProgress } from './progress';

const bar = vi.hoisted(() => ({ start: vi.fn(), complete: vi.fn() }));
vi.mock('@mantine/nprogress', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@mantine/nprogress')>();
  return {
    ...actual,
    nprogress: { ...actual.nprogress, start: bar.start, complete: bar.complete },
  };
});

/** A deferred answer, so the test decides when a query gets its data. */
function deferred() {
  let resolve: (value: string) => void = () => {};
  const promise = new Promise<string>((r) => (resolve = r));
  return { promise, resolve };
}

function Page({ load }: { load: () => Promise<string> }) {
  const query = useQuery({ queryKey: ['page'], queryFn: load });
  return <p>{query.data ?? 'loading'}</p>;
}

function Search({ load }: { load: () => Promise<string> }) {
  const query = useQuery({ queryKey: ['search'], queryFn: load, meta: { progress: false } });
  return <p>{query.data ?? 'searching'}</p>;
}

function List({ load }: { load: (page: number) => Promise<string> }) {
  const [page, setPage] = useState(1);
  const query = useQuery({
    queryKey: ['list', page],
    queryFn: () => load(page),
    placeholderData: keepPreviousData,
  });
  return (
    <>
      <p>{query.data ?? 'loading'}</p>
      <button onClick={() => setPage(page + 1)}>Next page</button>
    </>
  );
}

describe('useFetchProgress', () => {
  // U21
  it('U21 starts the bar for the first load only, not for a refetch or a search', async () => {
    const first = deferred();
    const refetch = deferred();
    const search = deferred();
    const page = vi.fn().mockReturnValueOnce(first.promise).mockReturnValue(refetch.promise);
    function Shell() {
      useFetchProgress();
      const [route, setRoute] = useState('home');
      return (
        <>
          <button onClick={() => setRoute('page')}>Open page</button>
          <button onClick={() => setRoute('search')}>Open search</button>
          {route === 'page' || route === 'search' ? <Page load={page} /> : null}
          {route === 'search' ? <Search load={() => search.promise} /> : null}
        </>
      );
    }
    const queryClient = testQueryClient();
    queryClient.setDefaultOptions({ queries: { retry: false, refetchOnWindowFocus: true } });
    renderApp(<Shell />, { queryClient });
    expect(bar.start).not.toHaveBeenCalled();

    // The route change to a page with a pending query.
    await userEvent.click(screen.getByRole('button', { name: 'Open page' }));
    await waitFor(() => expect(bar.start).toHaveBeenCalledTimes(1));
    await act(async () => first.resolve('first data'));
    expect(await screen.findByText('first data')).toBeInTheDocument();
    await waitFor(() => expect(bar.complete).toHaveBeenCalledTimes(1));

    // A window focus refetch has data, so it does not start the bar.
    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });
    await waitFor(() => expect(page).toHaveBeenCalledTimes(2));
    await act(async () => refetch.resolve('second data'));
    expect(await screen.findByText('second data')).toBeInTheDocument();

    // A Spotlight search query has `meta: { progress: false }`.
    await userEvent.click(screen.getByRole('button', { name: 'Open search' }));
    expect(await screen.findByText('searching')).toBeInTheDocument();
    await act(async () => search.resolve('found'));
    expect(await screen.findByText('found')).toBeInTheDocument();

    expect(bar.start).toHaveBeenCalledTimes(1);
    expect(bar.complete).toHaveBeenCalledTimes(1);
    focusManager.setFocused(undefined);
  });

  // U21
  it('U21 does not start the bar for a list page change with keepPreviousData', async () => {
    const first = deferred();
    const second = deferred();
    const load = vi.fn().mockReturnValueOnce(first.promise).mockReturnValue(second.promise);
    function Shell() {
      useFetchProgress();
      return <List load={load} />;
    }
    bar.start.mockClear();
    bar.complete.mockClear();
    const queryClient = testQueryClient();
    renderApp(<Shell />, { queryClient });

    // The first load of the list starts the bar.
    await waitFor(() => expect(bar.start).toHaveBeenCalledTimes(1));
    await act(async () => first.resolve('page 1'));
    expect(await screen.findByText('page 1')).toBeInTheDocument();
    await waitFor(() => expect(bar.complete).toHaveBeenCalledTimes(1));

    // "Next page" shows the old rows while the next page loads, so the bar does not start.
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(load).toHaveBeenCalledTimes(2));
    expect(screen.getByText('page 1')).toBeInTheDocument();
    await act(async () => second.resolve('page 2'));
    expect(await screen.findByText('page 2')).toBeInTheDocument();

    expect(bar.start).toHaveBeenCalledTimes(1);
    expect(bar.complete).toHaveBeenCalledTimes(1);
  });
});

import { useState } from 'react';
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useLocation } from 'react-router';
import { useListParams } from '../lib/paging';
import { renderApp } from '../test/render';
import { ListPager } from './ListPager';

function Pager({
  token,
  loading = false,
  count = 25,
}: {
  token: string | undefined;
  loading?: boolean;
  count?: number;
}) {
  const list = useListParams();
  const location = useLocation();
  return (
    <>
      <ListPager
        list={list}
        nextPageToken={token}
        loading={loading}
        label="tickets"
        count={count}
      />
      <p data-testid="search">{location.search}</p>
    </>
  );
}

const noButtonIsDisabled = () =>
  screen.getAllByRole('button').forEach((button) => expect(button).not.toBeDisabled());

describe('ListPager', () => {
  // 47-U16
  it('47-U16 is not in the DOM for one page', () => {
    renderApp(<Pager token={undefined} count={3} />, { path: '/' });
    expect(screen.queryByRole('navigation', { name: 'Pages of tickets' })).toBeNull();
    expect(screen.queryByText('Rows per page')).toBeNull();
  });

  // 47-U16
  it('47-U16 shows the range, "Next page", and no "First page" on the first page', () => {
    renderApp(<Pager token="t2" />, { path: '/' });
    expect(screen.getByText('1 to 25')).toBeInTheDocument();
    expect(screen.getByText('1 to 25')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next page' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'First page' })).toBeNull();
    noButtonIsDisabled();
  });

  // 47-U16
  it('47-U16 shows "First page" and no "Next page" on the last page, with the range of the page', () => {
    renderApp(<Pager token={undefined} count={7} />, { path: '/?pageToken=t3&page=3' });
    expect(screen.getByText('51 to 57')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'First page' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Next page' })).toBeNull();
    noButtonIsDisabled();
  });

  it('U5 shows no range text with a page token and no page number (D4)', () => {
    renderApp(<Pager token="t3" />, { path: '/?pageToken=t2' });
    expect(screen.queryByText(/ to /)).toBeNull();
  });

  // 47-U16
  it('47-U16 keeps "Next page" with a loader, not disabled, and sends nothing while the next page loads', async () => {
    renderApp(<Pager token="old-token" loading />, { path: '/?pageToken=t2&page=2' });
    const next = screen.getByRole('button', { name: 'Next page' });
    expect(next).not.toBeDisabled();
    expect(next).toHaveAttribute('aria-busy', 'true');
    expect(next.querySelector('.mantine-Loader-root')).not.toBeNull();
    await userEvent.click(next);
    expect(screen.getByTestId('search')).toHaveTextContent('?pageToken=t2&page=2');
  });

  it('U5 goes to the next page with the token when the page is loaded', async () => {
    renderApp(<Pager token="t3" />, { path: '/?pageToken=t2&page=2' });
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(screen.getByTestId('search')).toHaveTextContent('?pageToken=t3&page=3');
  });

  // 47-U16
  it('47-U16 moves the focus to "First page" when the loaded page is the last page', async () => {
    function Flow() {
      const [loaded, setLoaded] = useState(false);
      return (
        <>
          <Pager token={loaded ? undefined : 't3'} loading={false} count={4} />
          <button type="button" onClick={() => setLoaded(true)}>
            Arrive
          </button>
        </>
      );
    }
    renderApp(<Flow />, { path: '/?pageToken=t2&page=2' });
    const next = screen.getByRole('button', { name: 'Next page' });
    await userEvent.click(next);
    expect(next).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'Arrive' }));
    expect(screen.queryByRole('button', { name: 'Next page' })).toBeNull();
    expect(screen.getByRole('button', { name: 'First page' })).toHaveFocus();
  });
});

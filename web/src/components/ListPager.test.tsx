import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useLocation } from 'react-router';
import { useListParams } from '../lib/paging';
import { renderApp } from '../test/render';
import { ListPager } from './ListPager';

function Pager({ token, loading }: { token: string | undefined; loading: boolean }) {
  const list = useListParams();
  const location = useLocation();
  return (
    <>
      <ListPager list={list} nextPageToken={token} loading={loading} label="tickets" />
      <p data-testid="search">{location.search}</p>
    </>
  );
}

describe('ListPager', () => {
  it('disables "Next page" while the next page loads', async () => {
    renderApp(<Pager token="old-token" loading />, { path: '/?pageToken=t2&page=2' });
    const next = screen.getByRole('button', { name: 'Next page' });
    expect(next).toBeDisabled();
    await userEvent.click(next);
    expect(screen.getByTestId('search')).toHaveTextContent('?pageToken=t2&page=2');
  });

  it('goes to the next page with the token when the page is loaded', async () => {
    renderApp(<Pager token="t3" loading={false} />, { path: '/?pageToken=t2&page=2' });
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(screen.getByTestId('search')).toHaveTextContent('?pageToken=t3&page=3');
  });
});

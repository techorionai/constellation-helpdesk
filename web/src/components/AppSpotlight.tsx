import { useState, type ReactNode } from 'react';
import { Group, Loader, Text } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { Spotlight } from '@mantine/spotlight';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import { IconPlus, IconSearch, IconTicket, IconUser } from '@tabler/icons-react';
import { ICON_SM, ICON_STROKE_SM, useAuth, type Problem } from '@techorionai/constellation-ui-kit';
import { useHelpdeskApi } from '../api/ApiContext';
import { customerLookupQuery, customerQuery } from '../api/customers';
import { ticketQuery } from '../api/tickets';
import { isPlainEmail, isUuid } from '../lib/ids';
import { SCOPE } from '../lib/scopes';
import { NEW_TEAM_PARAM } from '../pages/TeamsPage';
import { NAV_ITEMS } from './navItems';

export const SEARCH_HELP_TEXT = 'Type a ticket ID or a customer email address.';
export const SEARCH_EMPTY_TEXT = 'No ticket or customer found.';
export const SEARCH_FAILED_TEXT = 'The search failed. Try again.';
export const SEARCH_NO_SCOPE_TEXT = 'You do not have the permission to search for this value.';

/** The debounce of the search (guideline section 5.6). */
export const SEARCH_DEBOUNCE_MS = 300;
const MAX_RESULTS = 10;

/** A search query does not start the progress bar (D14). */
const SEARCH_META = { progress: false };

/** A status that a retry can fix: the search shows the failure text (D12). */
export function isSearchFailure(problem: Problem): boolean {
  const { status } = problem;
  return status === 0 || status === 408 || status === 429 || (status >= 500 && status <= 599);
}

interface SpotlightItem {
  id: string;
  label: string;
  description: string;
  icon: ReactNode;
  path: string;
}

const icon = (Icon: typeof IconPlus) => (
  <Icon size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />
);

/**
 * The Spotlight of the app (D11, D12). It has the nav pages and the create actions that the user
 * has the scopes for, and a search of a ticket by ID or a customer by email address.
 */
export function AppSpotlight() {
  const auth = useAuth();
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const text = query.trim();

  const actions: SpotlightItem[] = [
    ...NAV_ITEMS.filter((item) => auth.hasScope(item.scope)).map((item) => ({
      id: `nav-${item.path}`,
      label: item.label,
      description: item.description,
      icon: item.icon,
      path: item.path,
    })),
    ...(auth.hasScope(SCOPE.ticketWrite)
      ? [
          {
            id: 'new-ticket',
            label: 'New ticket',
            description: 'Make a ticket for a customer.',
            icon: icon(IconPlus),
            path: '/tickets/new',
          },
        ]
      : []),
    ...(auth.hasScope(SCOPE.teamWrite)
      ? [
          {
            id: 'new-team',
            label: 'New team',
            description: 'Create a team.',
            icon: icon(IconPlus),
            path: `/teams?${NEW_TEAM_PARAM}=true`,
          },
        ]
      : []),
    ...(auth.hasScope(SCOPE.customerWrite)
      ? [
          {
            id: 'new-customer',
            label: 'New customer',
            description: 'Add a customer.',
            icon: icon(IconPlus),
            path: '/customers/new',
          },
        ]
      : []),
  ];
  const needle = text.toLowerCase();
  const shown = actions.filter((action) => action.label.toLowerCase().includes(needle));

  return (
    <Spotlight.Root
      query={query}
      onQueryChange={setQuery}
      shortcut="mod + K"
      scrollable
      // The dialog has no visible title, so the content gets an accessible name.
      attributes={{ content: { 'aria-label': 'Search the helpdesk' } }}
    >
      <Spotlight.Search
        placeholder="Search"
        aria-label="Search"
        leftSection={<IconSearch size={ICON_SM} stroke={ICON_STROKE_SM} aria-hidden="true" />}
      />
      <Spotlight.ActionsList>
        {shown.map((action) => (
          <Spotlight.Action
            key={action.id}
            label={action.label}
            description={action.description}
            leftSection={action.icon}
            onClick={() => navigate(action.path)}
          />
        ))}
        {text === '' ? null : <SpotlightSearch text={text} onOpen={(path) => navigate(path)} />}
      </Spotlight.ActionsList>
    </Spotlight.Root>
  );
}

/** The search part of the Spotlight (D12). The text is debounced by 300 ms. */
function SpotlightSearch({ text, onOpen }: { text: string; onOpen: (path: string) => void }) {
  const api = useHelpdeskApi();
  const auth = useAuth();
  const [debounced] = useDebouncedValue(text, SEARCH_DEBOUNCE_MS);
  const waiting = debounced !== text;
  const id = isUuid(debounced) ? debounced.toLowerCase() : null;
  const email = id === null && isPlainEmail(debounced) ? debounced : null;
  const canTickets = auth.hasScope(SCOPE.ticketRead);
  const canCustomers = auth.hasScope(SCOPE.customerRead);

  const ticket = useQuery({
    ...ticketQuery(api, id ?? ''),
    enabled: id !== null && canTickets,
    meta: SEARCH_META,
  });
  const customer = useQuery({
    ...customerQuery(api, id ?? ''),
    enabled: id !== null && canCustomers,
    meta: SEARCH_META,
  });
  const lookup = useQuery({
    ...customerLookupQuery(api, email ?? '', isSearchFailure),
    enabled: email !== null && canCustomers,
    meta: SEARCH_META,
  });

  if (!isUuid(text) && !isPlainEmail(text)) {
    return <Spotlight.Empty>{SEARCH_HELP_TEXT}</Spotlight.Empty>;
  }
  const calls = [
    { query: ticket, used: id !== null && canTickets },
    { query: customer, used: id !== null && canCustomers },
    { query: lookup, used: email !== null && canCustomers },
  ].filter((call) => call.used);
  if (waiting || calls.some((call) => call.query.isPending)) {
    return (
      <Spotlight.Empty>
        <Group justify="center" gap="xs" role="status">
          <Loader size="xs" />
          <Text size="sm">Searching</Text>
        </Group>
      </Spotlight.Empty>
    );
  }
  // No call is permitted for this value, so no search occurred (guideline 8.3).
  if (calls.length === 0) return <Spotlight.Empty>{SEARCH_NO_SCOPE_TEXT}</Spotlight.Empty>;
  const failed = calls.some((call) => call.query.isError && isSearchFailure(call.query.error));

  const results: SpotlightItem[] = [];
  if (ticket.data && calls.some((call) => call.query === ticket)) {
    results.push({
      id: `ticket-${ticket.data.id}`,
      label: `Ticket #${ticket.data.number}`,
      description: ticket.data.subject,
      icon: icon(IconTicket),
      path: `/tickets/${ticket.data.id}`,
    });
  }
  const found = [
    calls.some((call) => call.query === customer) ? customer.data : undefined,
    lookup.data && 'customer' in lookup.data ? lookup.data.customer : undefined,
  ];
  for (const item of found) {
    if (item === undefined) continue;
    results.push({
      id: `customer-${item.id}`,
      label: item.name,
      description: item.email,
      icon: icon(IconUser),
      path: `/customers/${item.id}`,
    });
  }
  if (results.length === 0) {
    return <Spotlight.Empty>{failed ? SEARCH_FAILED_TEXT : SEARCH_EMPTY_TEXT}</Spotlight.Empty>;
  }
  // A failed call does not hide the records that the other calls found (D12).
  return (
    <>
      {results.slice(0, MAX_RESULTS).map((result) => (
        <Spotlight.Action
          key={result.id}
          label={result.label}
          description={result.description}
          leftSection={result.icon}
          onClick={() => onOpen(result.path)}
        />
      ))}
      {failed ? <Spotlight.Empty>{SEARCH_FAILED_TEXT}</Spotlight.Empty> : null}
    </>
  );
}

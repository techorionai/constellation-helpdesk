import type { ReactNode } from 'react';
import { IconAddressBook, IconClock, IconTicket, IconUsersGroup } from '@tabler/icons-react';
import { ICON_MD, ICON_STROKE } from '@techorionai/constellation-ui-kit';
import { SCOPE } from '../lib/scopes';

export interface AppNavItem {
  label: string;
  path: string;
  /** The read scope of the page. Without it, the nav item is not shown (D9). */
  scope: string;
  /** The description of the Spotlight action. */
  description: string;
  icon: ReactNode;
  /** The section label of the navbar (D4). */
  section?: string;
}

/** The nav items of the app (D9, D13). */
export const NAV_ITEMS: AppNavItem[] = [
  {
    label: 'Tickets',
    path: '/tickets',
    scope: SCOPE.ticketRead,
    description: 'Go to the ticket list.',
    icon: <IconTicket size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />,
  },
  {
    label: 'Customers',
    section: 'Directory',
    path: '/customers',
    scope: SCOPE.customerRead,
    description: 'Go to the customer list.',
    icon: <IconAddressBook size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />,
  },
  {
    label: 'Teams',
    path: '/teams',
    scope: SCOPE.ticketRead,
    description: 'Go to the teams.',
    icon: <IconUsersGroup size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />,
  },
  {
    label: 'SLA policies',
    section: 'Settings',
    path: '/settings/sla',
    scope: SCOPE.ticketRead,
    description: 'Go to the SLA policies.',
    icon: <IconClock size={ICON_MD} stroke={ICON_STROKE} aria-hidden="true" />,
  },
];

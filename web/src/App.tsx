import { useMemo, useState, type ReactNode } from 'react';
import { NavLink } from '@mantine/core';
import { DatesProvider } from '@mantine/dates';
import { ModalsProvider } from '@mantine/modals';
import { QueryClientProvider } from '@tanstack/react-query';
import {
  Link,
  Navigate,
  Outlet,
  RouterProvider,
  createBrowserRouter,
  useMatch,
  useNavigate,
  useRouteError,
  type RouteObject,
} from 'react-router';
import { IconHeadset } from '@tabler/icons-react';
import {
  AppLayout,
  AuthCallback,
  AuthProvider,
  ConstellationProvider,
  ErrorBoundary,
  ICON_MD,
  ICON_STROKE_SM,
  RequireAuth,
  UserMenu,
  constellationDatesSettings,
  createAuthFetch,
  useAuth,
  type NavItem,
} from '@techorionai/constellation-ui-kit';
import { ApiProvider } from './api/ApiContext';
import { createApi } from './api/client';
import { createQueryClient } from './api/queryClient';
import { SCOPES, type AppConfig } from './config';
import { NotFound } from './pages/NotFound';
import { CustomerListPage } from './pages/CustomerListPage';
import { CustomerPage } from './pages/CustomerPage';
import { NewCustomerPage } from './pages/NewCustomerPage';
import { SlaPoliciesPage } from './pages/SlaPoliciesPage';
import { NewTicketPage } from './pages/NewTicketPage';
import { TicketListPage } from './pages/TicketListPage';
import { TicketPage } from './pages/TicketPage';

const NAV_ITEMS: NavItem[] = [
  { label: 'Tickets', path: '/tickets' },
  { label: 'Customers', path: '/customers' },
  { label: 'SLA policies', path: '/settings/sla' },
];

/** One link of the navigation. It is active on its path and on the paths below it. */
function AppNavLink({ item }: { item: NavItem }) {
  const match = useMatch({ path: item.path, end: false });
  return <NavLink component={Link} to={item.path} label={item.label} active={match !== null} />;
}

/** A page that needs a login. */
function authed(path: string, page: ReactNode): RouteObject {
  return { path, element: <RequireAuth>{page}</RequireAuth> };
}

/** The routes of the app. They are the children of the root layout route (D2). */
export const APP_ROUTES: RouteObject[] = [
  { path: '/auth/callback', element: <AuthCallback /> },
  { path: '/', element: <Navigate to="/tickets" replace /> },
  authed('/tickets', <TicketListPage />),
  authed('/tickets/new', <NewTicketPage />),
  authed('/tickets/:ticketId', <TicketPage />),
  authed('/customers', <CustomerListPage />),
  authed('/customers/new', <NewCustomerPage />),
  authed('/customers/:customerId', <CustomerPage />),
  authed('/settings/sla', <SlaPoliciesPage />),
  authed('*', <NotFound />),
];

/**
 * The error element of the root route. It gives the error to the `ErrorBoundary` outside the
 * router, so a render error shows the same page as before the change to the data router.
 */
function RethrowRouteError(): never {
  throw useRouteError();
}

/**
 * The route tree of the app. The root layout route renders `AuthShell`, so the login and the
 * layout stay inside the router, in the order of D2. The pages render in its `Outlet`.
 */
export function appRouteTree(config: AppConfig): RouteObject[] {
  return [
    {
      element: <AuthShell config={config} />,
      errorElement: <RethrowRouteError />,
      children: APP_ROUTES,
    },
  ];
}

/** The shell of a logged-in user: the API client, the layout, and the page of the route. */
export function AuthedApp() {
  const auth = useAuth();
  const api = useMemo(() => createApi(createAuthFetch(auth)), [auth]);
  return (
    <ApiProvider api={api}>
      <AppLayout
        appName="Helpdesk"
        appIcon={<IconHeadset size={ICON_MD} stroke={ICON_STROKE_SM} aria-hidden="true" />}
        navItems={NAV_ITEMS}
        renderLink={(item) => <AppNavLink item={item} />}
        userMenu={<UserMenu />}
      >
        <ErrorBoundary>
          <Outlet />
        </ErrorBoundary>
      </AppLayout>
    </ApiProvider>
  );
}

/**
 * The login of the app. It is inside the router, so the kit goes to the return path of the login
 * with the router and with no page load (D2).
 */
export function AuthShell({ config }: { config: AppConfig }) {
  const navigate = useNavigate();
  return (
    <AuthProvider
      issuer={config.issuer}
      clientId={config.clientId}
      scopes={SCOPES}
      appName="Helpdesk"
      navigate={(path) => navigate(path, { replace: true })}
    >
      <AuthedApp />
    </AuthProvider>
  );
}

/**
 * The app. The config comes from /config.json. The provider order is the order of guideline
 * section 2.4, but the router is outside `AuthProvider` (D2). The router is a data router, because
 * the `useBlocker` hook of the unsaved changes guard works only in a data router (guideline 7.4).
 */
export function App({ config }: { config: AppConfig }) {
  const [queryClient] = useState(createQueryClient);
  const [router] = useState(() => createBrowserRouter(appRouteTree(config)));
  return (
    <ConstellationProvider>
      <QueryClientProvider client={queryClient}>
        <DatesProvider settings={constellationDatesSettings}>
          <ModalsProvider>
            <ErrorBoundary>
              <RouterProvider router={router} />
            </ErrorBoundary>
          </ModalsProvider>
        </DatesProvider>
      </QueryClientProvider>
    </ConstellationProvider>
  );
}

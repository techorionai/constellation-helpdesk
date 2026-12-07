import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { NavLink, Text } from '@mantine/core';
import { DatesProvider } from '@mantine/dates';
import { ModalsProvider } from '@mantine/modals';
import { QueryClientProvider } from '@tanstack/react-query';
import {
  Link,
  Navigate,
  Outlet,
  RouterProvider,
  createBrowserRouter,
  useLocation,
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
  ScopeGate,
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
import { AppSpotlight } from './components/AppSpotlight';
import { NO_PERMISSION_TEXT } from './components/messages';
import { NAV_ITEMS } from './components/navItems';
import { APP_NAME, usePageTitle } from './lib/pageTitle';
import { useFetchProgress } from './lib/progress';
import { SCOPE } from './lib/scopes';
import { NoRolePage } from './pages/NoRolePage';
import { NotFound } from './pages/NotFound';
import { CustomerListPage } from './pages/CustomerListPage';
import { CustomerPage } from './pages/CustomerPage';
import { NewCustomerPage } from './pages/NewCustomerPage';
import { SlaPoliciesPage } from './pages/SlaPoliciesPage';
import { TeamsPage } from './pages/TeamsPage';
import { NewTicketPage } from './pages/NewTicketPage';
import { TicketListPage } from './pages/TicketListPage';
import { TicketPage } from './pages/TicketPage';

/** One link of the navigation. It is active on its path and on the paths below it. */
function AppNavLink({ item }: { item: NavItem }) {
  const match = useMatch({ path: item.path, end: false });
  return (
    <NavLink
      component={Link}
      to={item.path}
      label={item.label}
      leftSection={item.icon}
      active={match !== null}
    />
  );
}

/**
 * The text for a user with no scope. The page does not mount, so the fallback sets the title of
 * the page (D5).
 */
function PermissionDenied({ title }: { title: string }) {
  usePageTitle(title);
  return <Text role="alert">{NO_PERMISSION_TEXT}</Text>;
}

/**
 * A page that needs a login. A page with a `scope` shows the permission text, with no API call,
 * when the user does not have the scope (D9).
 */
function authed(path: string, page: ReactNode, scope: string, title: string): RouteObject {
  const gated = (
    <ScopeGate scope={scope} fallback={<PermissionDenied title={title} />}>
      {page}
    </ScopeGate>
  );
  return { path, element: <RequireAuth>{gated}</RequireAuth> };
}

/** The routes of the app. They are the children of the root layout route (D2). */
export const APP_ROUTES: RouteObject[] = [
  { path: '/auth/callback', element: <AuthCallback /> },
  { path: '/', element: <Navigate to="/tickets" replace /> },
  authed('/tickets', <TicketListPage />, SCOPE.ticketRead, 'Tickets'),
  authed('/tickets/new', <NewTicketPage />, SCOPE.ticketWrite, 'New ticket'),
  authed('/tickets/:ticketId', <TicketPage />, SCOPE.ticketRead, 'Ticket'),
  authed('/customers', <CustomerListPage />, SCOPE.customerRead, 'Customers'),
  authed('/customers/new', <NewCustomerPage />, SCOPE.customerWrite, 'New customer'),
  authed('/customers/:customerId', <CustomerPage />, SCOPE.customerRead, 'Customer'),
  authed('/teams', <TeamsPage />, SCOPE.ticketRead, 'Teams'),
  authed('/settings/sla', <SlaPoliciesPage />, SCOPE.ticketRead, 'SLA policies'),
  // `NotFound` sets its own title (D15).
  {
    path: '*',
    element: (
      <RequireAuth>
        <NotFound />
      </RequireAuth>
    ),
  },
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
export function AuthedApp({ issuer }: { issuer: string }) {
  const auth = useAuth();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const noRole = auth.status === 'error' && auth.error?.code === 'invalid_scope';
  // The callback address has a used `state`. A reload of it gives `invalid_state` (decision 7).
  useEffect(() => {
    if (noRole && pathname === '/auth/callback') navigate('/tickets', { replace: true });
  }, [noRole, pathname, navigate]);
  const api = useMemo(() => createApi(createAuthFetch(auth)), [auth]);
  useFetchProgress();
  if (noRole) return <NoRolePage issuer={issuer} description={auth.error?.description} />;
  // The nav shows only the pages that the user can read (D9).
  const navItems: NavItem[] = NAV_ITEMS.filter((item) => auth.hasScope(item.scope));
  return (
    <ApiProvider api={api}>
      <AppSpotlight />
      <AppLayout
        appName={APP_NAME}
        appIcon={<IconHeadset size={ICON_MD} stroke={ICON_STROKE_SM} aria-hidden="true" />}
        withSpotlight
        navItems={navItems}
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
      appName={APP_NAME}
      navigate={(path) => navigate(path, { replace: true })}
    >
      <AuthedApp issuer={config.issuer} />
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

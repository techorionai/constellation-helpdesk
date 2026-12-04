import { useMemo, useState } from 'react';
import { NavLink } from '@mantine/core';
import { DatesProvider } from '@mantine/dates';
import { ModalsProvider } from '@mantine/modals';
import { QueryClientProvider } from '@tanstack/react-query';
import { BrowserRouter, Link, Navigate, Route, Routes, useMatch, useNavigate } from 'react-router';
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

/** The routes of the app. */
export function AppRoutes() {
  return (
    <Routes>
      <Route path="/auth/callback" element={<AuthCallback />} />
      <Route path="/" element={<Navigate to="/tickets" replace />} />
      <Route
        path="/tickets"
        element={
          <RequireAuth>
            <TicketListPage />
          </RequireAuth>
        }
      />
      <Route
        path="/tickets/new"
        element={
          <RequireAuth>
            <NewTicketPage />
          </RequireAuth>
        }
      />
      <Route
        path="/tickets/:ticketId"
        element={
          <RequireAuth>
            <TicketPage />
          </RequireAuth>
        }
      />
      <Route
        path="/customers"
        element={
          <RequireAuth>
            <CustomerListPage />
          </RequireAuth>
        }
      />
      <Route
        path="/customers/new"
        element={
          <RequireAuth>
            <NewCustomerPage />
          </RequireAuth>
        }
      />
      <Route
        path="/customers/:customerId"
        element={
          <RequireAuth>
            <CustomerPage />
          </RequireAuth>
        }
      />
      <Route
        path="/settings/sla"
        element={
          <RequireAuth>
            <SlaPoliciesPage />
          </RequireAuth>
        }
      />
      <Route
        path="*"
        element={
          <RequireAuth>
            <NotFound />
          </RequireAuth>
        }
      />
    </Routes>
  );
}

/** The shell of a logged-in user: the API client, the layout, and the routes. */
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
          <AppRoutes />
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
 * section 2.4, but `BrowserRouter` is outside `AuthProvider` (D2).
 */
export function App({ config }: { config: AppConfig }) {
  const [queryClient] = useState(createQueryClient);
  return (
    <ConstellationProvider>
      <QueryClientProvider client={queryClient}>
        <DatesProvider settings={constellationDatesSettings}>
          <ModalsProvider>
            <ErrorBoundary>
              <BrowserRouter>
                <AuthShell config={config} />
              </BrowserRouter>
            </ErrorBoundary>
          </ModalsProvider>
        </DatesProvider>
      </QueryClientProvider>
    </ConstellationProvider>
  );
}

import { useMemo } from 'react';
import { BrowserRouter, Navigate, NavLink, Route, Routes, useNavigate } from 'react-router';
import {
  AppLayout,
  AuthCallback,
  AuthProvider,
  ConstellationProvider,
  ErrorBoundary,
  RequireAuth,
  UserMenu,
  createAuthFetch,
  useAuth,
} from '@techorionai/constellation-ui-kit';
import { createApi, type Api } from './api/client';
import { SCOPES, type AppConfig } from './config';
import { NotFound } from './pages/NotFound';
import { CustomerListPage } from './pages/CustomerListPage';
import { CustomerPage } from './pages/CustomerPage';
import { NewCustomerPage } from './pages/NewCustomerPage';
import { SlaPoliciesPage } from './pages/SlaPoliciesPage';
import { NewTicketPage } from './pages/NewTicketPage';
import { TicketListPage } from './pages/TicketListPage';
import { TicketPage } from './pages/TicketPage';

const NAV_ITEMS = [
  { label: 'Tickets', path: '/tickets' },
  { label: 'Customers', path: '/customers' },
  { label: 'SLA policies', path: '/settings/sla' },
];

/** The routes of the app. */
export function AppRoutes({ api }: { api: Api }) {
  return (
    <Routes>
      <Route path="/auth/callback" element={<AuthCallback />} />
      <Route path="/" element={<Navigate to="/tickets" replace />} />
      <Route
        path="/tickets"
        element={
          <RequireAuth>
            <TicketListPage api={api} />
          </RequireAuth>
        }
      />
      <Route
        path="/tickets/new"
        element={
          <RequireAuth>
            <NewTicketPage api={api} />
          </RequireAuth>
        }
      />
      <Route
        path="/tickets/:ticketId"
        element={
          <RequireAuth>
            <TicketPage api={api} />
          </RequireAuth>
        }
      />
      <Route
        path="/customers"
        element={
          <RequireAuth>
            <CustomerListPage api={api} />
          </RequireAuth>
        }
      />
      <Route
        path="/customers/new"
        element={
          <RequireAuth>
            <NewCustomerPage api={api} />
          </RequireAuth>
        }
      />
      <Route
        path="/customers/:customerId"
        element={
          <RequireAuth>
            <CustomerPage api={api} />
          </RequireAuth>
        }
      />
      <Route
        path="/settings/sla"
        element={
          <RequireAuth>
            <SlaPoliciesPage api={api} />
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

function AuthedApp() {
  const auth = useAuth();
  const api = useMemo(() => createApi(createAuthFetch(auth)), [auth]);
  return (
    <AppLayout
      appName="Helpdesk"
      navItems={NAV_ITEMS}
      renderLink={(item) => (
        <NavLink to={item.path} style={{ display: 'block', padding: '8px 12px' }}>
          {item.label}
        </NavLink>
      )}
      headerRight={<UserMenu />}
    >
      <ErrorBoundary>
        <AppRoutes api={api} />
      </ErrorBoundary>
    </AppLayout>
  );
}

function Shell({ config }: { config: AppConfig }) {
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

/** The app. The config comes from /config.json. */
export function App({ config }: { config: AppConfig }) {
  return (
    <ConstellationProvider>
      <ErrorBoundary>
        <BrowserRouter>
          <Shell config={config} />
        </BrowserRouter>
      </ErrorBoundary>
    </ConstellationProvider>
  );
}

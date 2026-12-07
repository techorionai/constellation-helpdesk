import { useEffect, useState } from 'react';
import { Button, Center, Stack, Text, Title } from '@mantine/core';
import { useDocumentTitle } from '@mantine/hooks';
import { QueryClientProvider } from '@tanstack/react-query';
import { ConstellationProvider, LoadingState } from '@techorionai/constellation-ui-kit';
import { App } from './App';
import { ApiProvider } from './api/ApiContext';
import { createApi } from './api/client';
import { createQueryClient } from './api/queryClient';
import { APP_NAME, usePageTitle } from './lib/pageTitle';
import { SupportFormPage } from './pages/SupportFormPage';
import { loadConfig, type AppConfig } from './config';

type State = { kind: 'loading' } | { kind: 'error' } | { kind: 'ready'; config: AppConfig };

/** True for the public request form. It has no login and no /config.json (D1). */
function isSupportPath(pathname: string): boolean {
  return pathname === '/support' || pathname === '/support/';
}

// The public page sends no `Authorization` header. The wrapper reads `fetch` at call time.
const publicFetch: typeof fetch = (input, init) => fetch(input, init);

/** The public page has its own query client and no `AuthProvider` (D2). */
function PublicSupport() {
  const [api] = useState(() => createApi(publicFetch));
  const [queryClient] = useState(createQueryClient);
  return (
    <ConstellationProvider>
      <QueryClientProvider client={queryClient}>
        <ApiProvider api={api}>
          <SupportFormPage />
        </ApiProvider>
      </QueryClientProvider>
    </ConstellationProvider>
  );
}

/** Shows the public form at /support. Each other path loads /config.json and shows the app. */
export function Root({ load = loadConfig }: { load?: () => Promise<AppConfig> }) {
  if (isSupportPath(window.location.pathname)) return <PublicSupport />;
  return <ConfigRoot load={load} />;
}

/** Loads /config.json, then renders the app. On a failure it shows an error page with a retry. */
function ConfigRoot({ load }: { load: () => Promise<AppConfig> }) {
  // The attempt number is part of the state, so a retry shows "loading" and loads again.
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{ attempt: number; state: State } | null>(null);

  useEffect(() => {
    let cancelled = false;
    load().then(
      (config) => {
        if (!cancelled) setResult({ attempt, state: { kind: 'ready', config } });
      },
      () => {
        if (!cancelled) setResult({ attempt, state: { kind: 'error' } });
      },
    );
    return () => {
      cancelled = true;
    };
  }, [load, attempt]);

  const state: State = result && result.attempt === attempt ? result.state : { kind: 'loading' };
  if (state.kind === 'ready') return <App config={state.config} />;
  return (
    <ConstellationProvider>
      {state.kind === 'loading' ? (
        <LoadingTitle />
      ) : (
        <Center py="xl">
          <ErrorTitle />
          <Stack align="center" gap="xs">
            <Title order={1}>The app cannot start</Title>
            <Text c="dimmed">The app could not load its config.</Text>
            <Button onClick={() => setAttempt((n) => n + 1)}>Try again</Button>
          </Stack>
        </Center>
      )}
    </ConstellationProvider>
  );
}

/** The loading state keeps the app title, because the kit login page sets no title (D13). */
function LoadingTitle() {
  useDocumentTitle(APP_NAME);
  return <LoadingState text="Loading" />;
}

/** The error page of the config load (D4). */
function ErrorTitle(): null {
  usePageTitle('The app cannot start');
  return null;
}

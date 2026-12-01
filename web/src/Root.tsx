import { useEffect, useState } from 'react';
import { Button, Center, Stack, Text, Title } from '@mantine/core';
import { ConstellationProvider, LoadingState } from '@techorionai/constellation-ui-kit';
import { App } from './App';
import { loadConfig, type AppConfig } from './config';

type State = { kind: 'loading' } | { kind: 'error' } | { kind: 'ready'; config: AppConfig };

/** Loads /config.json, then renders the app. On a failure it shows an error page with a retry. */
export function Root({ load = loadConfig }: { load?: () => Promise<AppConfig> }) {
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
        <LoadingState text="Loading" />
      ) : (
        <Center py="xl">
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

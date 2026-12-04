import { createContext, useContext, type ReactNode } from 'react';
import type { Api } from './client';

const ApiContext = createContext<Api | null>(null);

/** Gives the API client to the query hooks. */
export function ApiProvider({ api, children }: { api: Api; children?: ReactNode }) {
  return <ApiContext.Provider value={api}>{children}</ApiContext.Provider>;
}

/** The API client of the app. Only the hooks in `src/api` use it. */
export function useHelpdeskApi(): Api {
  const api = useContext(ApiContext);
  if (!api) throw new Error('Use this hook inside ApiProvider.');
  return api;
}

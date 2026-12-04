import {
  keepPreviousData,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import type { Problem } from '@techorionai/constellation-ui-kit';
import { useHelpdeskApi } from './ApiContext';
import { unwrap, type Api } from './client';
import { lookupCustomer } from './lookup';
import type { components, operations } from './schema';

export type Customer = components['schemas']['Customer'];
export type CustomerCreate = components['schemas']['CustomerCreate'];
export type CustomerUpdate = components['schemas']['CustomerUpdate'];
export type CustomerListParams = NonNullable<operations['Customers_list']['parameters']['query']>;

/** The query keys of the customers. Pages do not write keys. */
export const customerKeys = {
  all: ['customers'] as const,
  lists: () => [...customerKeys.all, 'list'] as const,
  list: (params: CustomerListParams) => [...customerKeys.lists(), params] as const,
  details: () => [...customerKeys.all, 'detail'] as const,
  detail: (id: string) => [...customerKeys.details(), id] as const,
  /** The result of a lookup by exact email (the Spotlight search). */
  lookup: (email: string) => [...customerKeys.all, 'lookup', email] as const,
};

/** A page of customers. The old page stays on screen while the next page loads. */
export function useCustomers(params: CustomerListParams) {
  const api = useHelpdeskApi();
  return useQuery({
    queryKey: customerKeys.list(params),
    queryFn: ({ signal }) =>
      unwrap(api.GET('/v1/customers', { params: { query: params }, signal })),
    placeholderData: keepPreviousData,
  });
}

/** The query of one customer. The customer page, the ticket page, and the Spotlight use it. */
export function customerQuery(api: Api, id: string) {
  return queryOptions({
    queryKey: customerKeys.detail(id),
    queryFn: ({ signal }) =>
      unwrap(
        api.GET('/v1/customers/{customerId}', { params: { path: { customerId: id } }, signal }),
      ),
  });
}

/**
 * The query of a lookup by exact email (the Spotlight search). A Problem for which `rethrow` gives
 * true is an error of the query. Each other Problem gives an error text as data. The result is
 * stale at once, so a new search after a new customer does not show an old "not found".
 */
export function customerLookupQuery(
  api: Api,
  email: string,
  rethrow: (problem: Problem) => boolean,
) {
  return queryOptions({
    queryKey: customerKeys.lookup(email),
    queryFn: ({ signal }) => lookupCustomer(api, email, rethrow, signal),
    staleTime: 0,
  });
}

/** One customer. `enabled: false` sends no request. */
export function useCustomer(id: string, { enabled = true }: { enabled?: boolean } = {}) {
  const api = useHelpdeskApi();
  return useQuery({ ...customerQuery(api, id), enabled });
}

/** Create a customer. The lists load again (D8). */
export function useCreateCustomer() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: CustomerCreate) => unwrap(api.POST('/v1/customers', { body })),
    onSuccess: () => void client.invalidateQueries({ queryKey: customerKeys.lists() }),
  });
}

/** Change a customer. The response holds the full customer, so it goes into the cache (D8). */
export function useUpdateCustomer() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: CustomerUpdate }) =>
      unwrap(
        api.PATCH('/v1/customers/{customerId}', { params: { path: { customerId: id } }, body }),
      ),
    onSuccess: (customer) => {
      client.setQueryData(customerKeys.detail(customer.id), customer);
      void client.invalidateQueries({ queryKey: customerKeys.lists() });
    },
  });
}

/**
 * Find a customer by exact email. The result is the customer or an error text for the email field.
 * A found customer goes into the cache.
 */
export function useLookupCustomer() {
  const api = useHelpdeskApi();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (email: string) => lookupCustomer(api, email),
    onSuccess: (result) => {
      if ('customer' in result) {
        client.setQueryData(customerKeys.detail(result.customer.id), result.customer);
      }
    },
  });
}

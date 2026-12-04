import { useEffect, useEffectEvent, useRef } from 'react';
import type { UseFormReturnType } from '@mantine/form';

function sameValues<T extends object>(a: T, b: T): boolean {
  const keys = Object.keys(a) as (keyof T)[];
  return keys.length === Object.keys(b).length && keys.every((key) => a[key] === b[key]);
}

/**
 * Keep the initial values of a form equal to the values of its record. The form stays mounted for
 * one record ID. When new data of the record comes, for example after a refetch, the new values
 * become the initial values. A field that the user did not change shows the new value. A field
 * that the user changed keeps the value of the user, so a refetch never removes a change that is
 * not saved, and a save does not send an old value of another field. `values` must change only
 * when the record changes, for example with `useMemo`. `onSync` runs after each change.
 */
export function useRecordValues<T extends Record<string, unknown>>(
  form: UseFormReturnType<T>,
  values: T,
  onSync?: () => void,
) {
  const last = useRef(values);
  // `form` is a new object on each render. Only a new record must run the effect.
  const apply = useEffectEvent((next: T) => {
    const initial = form.getInitialValues();
    const current = form.getValues();
    const merged = { ...next };
    for (const key of Object.keys(next) as (keyof T)[]) {
      if (current[key] !== initial[key]) merged[key] = current[key];
    }
    form.setInitialValues(next);
    if (sameValues(merged, next)) form.reset();
    else form.setValues(merged);
    onSync?.();
  });
  useEffect(() => {
    if (values === last.current) return;
    last.current = values;
    apply(values);
  }, [values]);
}

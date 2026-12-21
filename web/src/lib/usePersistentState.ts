import { useCallback, useSyncExternalStore } from 'react';
import { getPreference, setPreference, subscribePreferences } from './preferences';

/**
 * useState for UI choices (grouping, collapsed sections, periods; never data or secrets).
 * Backed by the per-user preference document, so choices follow the user across devices.
 */
export function usePersistentState<T>(key: string, fallback: T): [T, (next: T | ((prev: T) => T)) => void] {
  const raw = useSyncExternalStore(subscribePreferences, () => getPreference<T>(key));
  const value = raw === undefined ? fallback : raw;
  const set = useCallback(
    (next: T | ((prev: T) => T)) => {
      const prevRaw = getPreference<T>(key);
      const prev = prevRaw === undefined ? fallback : prevRaw;
      const v = typeof next === 'function' ? (next as (p: T) => T)(prev) : next;
      setPreference(key, v);
    },
    // fallback is a literal at call sites; key identifies the preference
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [key]
  );
  return [value, set];
}

import { api } from './api';

/**
 * Per-user UI preferences (sidebar, dashboard layout, analytics period, person filter,
 * folded groups). Values live in memory, mirror to localStorage for instant start-up and,
 * for real accounts, sync to the server so the web UI and the app share them.
 * The shared demo account keeps them in this browser only.
 */
export const PREFIX = 'omerta.ui.';

type Prefs = Record<string, unknown>;
let prefs: Prefs = {};
let remote = false;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

function emit() {
  for (const l of listeners) l();
}

export function subscribePreferences(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

function readLocal(key: string): unknown {
  try {
    const raw = window.localStorage.getItem(PREFIX + key);
    return raw === null ? undefined : JSON.parse(raw);
  } catch {
    return undefined;
  }
}

function localSnapshot(): Prefs {
  const out: Prefs = {};
  try {
    for (let i = 0; i < window.localStorage.length; i++) {
      const k = window.localStorage.key(i);
      if (k && k.startsWith(PREFIX)) {
        const v = readLocal(k.slice(PREFIX.length));
        if (v !== undefined) out[k.slice(PREFIX.length)] = v;
      }
    }
  } catch {
    /* storage disabled */
  }
  return out;
}

// Snapshots handed to useSyncExternalStore must be referentially stable, so values read
// from localStorage are cached in memory instead of being parsed on every render.
const localCache = new Map<string, unknown>();

export function getPreference<T>(key: string): T | undefined {
  if (key in prefs) return prefs[key] as T;
  if (!localCache.has(key)) localCache.set(key, readLocal(key));
  return localCache.get(key) as T | undefined;
}

function schedulePush() {
  if (!remote) return;
  if (timer) clearTimeout(timer);
  timer = setTimeout(() => {
    void api.putPreferences(prefs).catch(() => undefined);
  }, 500);
}

export function setPreference(key: string, value: unknown) {
  prefs = { ...prefs, [key]: value };
  try {
    window.localStorage.setItem(PREFIX + key, JSON.stringify(value));
  } catch {
    /* storage full or disabled: keep the in-memory value */
  }
  emit();
  schedulePush();
}

/**
 * Loads the server document after sign-in. Local values the server does not know yet
 * (from before preferences were synced) are uploaded once.
 */
export async function loadPreferences(opts: { remote: boolean }) {
  const local = localSnapshot();
  remote = opts.remote;
  if (!remote) {
    prefs = local;
    emit();
    return;
  }
  try {
    const server = await api.getPreferences();
    const merged: Prefs = { ...local, ...server };
    const missing = Object.keys(local).some((k) => !(k in server));
    prefs = merged;
    for (const [k, v] of Object.entries(server)) {
      try {
        window.localStorage.setItem(PREFIX + k, JSON.stringify(v));
      } catch {
        /* ignore */
      }
    }
    emit();
    if (missing) schedulePush();
  } catch {
    prefs = local;
    emit();
  }
}

export function resetPreferences() {
  remote = false;
  localCache.clear();
  if (timer) clearTimeout(timer);
  prefs = {};
  emit();
}

import { useSyncExternalStore } from 'react';
import type { Transaction } from './api';
import { getPreference, setPreference, subscribePreferences } from './preferences';

export interface TxSeenState {
  before: string;
  ids: string[];
}

const MAX_IDS = 200;

export function txSeenPrefKey(workspaceId: string): string {
  return `tx_seen.${workspaceId}`;
}

export function parseTxSeen(raw: unknown): TxSeenState | null {
  if (!raw || typeof raw !== 'object') return null;
  const obj = raw as Record<string, unknown>;
  if (typeof obj.before !== 'string' || !obj.before || Number.isNaN(Date.parse(obj.before))) return null;
  const ids = Array.isArray(obj.ids) ? obj.ids.filter((v): v is string => typeof v === 'string') : [];
  return { before: obj.before, ids };
}

export function isTransactionUnread(
  tx: Pick<Transaction, 'id' | 'created_at' | 'booking_date'>,
  state: TxSeenState | null
): boolean {
  if (!state) return false;
  const beforeMs = Date.parse(state.before);
  const createdMs = Date.parse(tx.created_at || tx.booking_date);
  if (Number.isNaN(beforeMs) || Number.isNaN(createdMs)) return false;
  return createdMs > beforeMs && !state.ids.includes(tx.id);
}

function newestTimestamp(txs: Array<Pick<Transaction, 'created_at' | 'booking_date'>>, now = new Date()): string {
  let maxMs = now.getTime();
  for (const tx of txs) {
    const ms = Date.parse(tx.created_at || tx.booking_date);
    if (!Number.isNaN(ms) && ms > maxMs) maxMs = ms;
  }
  return new Date(maxMs).toISOString();
}

export function ensureTxSeenInitialized(
  workspaceId: string,
  loaded: Array<Pick<Transaction, 'created_at' | 'booking_date'>>
) {
  if (!workspaceId) return;
  const key = txSeenPrefKey(workspaceId);
  if (parseTxSeen(getPreference(key))) return;
  setPreference(key, { before: newestTimestamp(loaded), ids: [] });
}

export function markTransactionRead(workspaceId: string, tx: Pick<Transaction, 'id' | 'created_at' | 'booking_date'>) {
  if (!workspaceId) return;
  const key = txSeenPrefKey(workspaceId);
  const current = parseTxSeen(getPreference(key));
  if (!isTransactionUnread(tx, current) || !current) return;
  const nextIds = [...current.ids, tx.id];
  const trimmed = nextIds.length > MAX_IDS ? nextIds.slice(nextIds.length - MAX_IDS) : nextIds;
  setPreference(key, { before: current.before, ids: trimmed });
}

export function markAllTransactionsRead(
  workspaceId: string,
  loaded: Array<Pick<Transaction, 'created_at' | 'booking_date'>>
) {
  if (!workspaceId) return;
  const key = txSeenPrefKey(workspaceId);
  setPreference(key, { before: newestTimestamp(loaded), ids: [] });
}

export function useTxSeen(workspaceId: string | undefined): TxSeenState | null {
  const key = workspaceId ? txSeenPrefKey(workspaceId) : '';
  const raw = useSyncExternalStore(
    subscribePreferences,
    () => (key ? getPreference(key) : undefined),
    () => undefined
  );
  return parseTxSeen(raw);
}

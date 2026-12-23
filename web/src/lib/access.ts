import type { SharedEntry, Workspace, WorkspaceRole } from './api';
import { useAuth } from './auth';

/**
 * What the signed-in user may do in a workspace (ADR-0012). It only decides what the UI
 * offers; the server checks every request itself.
 */
export interface Access {
  role: WorkspaceRole;
  /** Set while the active entry is a set of accounts someone else shares. */
  share?: SharedEntry;
  /** Owner: connections, imports, members, exports, tokens. */
  manage: boolean;
  /** Owner or editor: the daily work (categories, rules, budgets, contracts, account names). */
  edit: boolean;
  /** Nothing can be changed here. */
  readOnly: boolean;
  /** Category, note and transfer flag of a booking on this account. */
  editBooking: (accountId: string) => boolean;
}

export function accessOf(ws: Workspace | null | undefined): Access {
  const share = ws?.share;
  const role = ws?.role ?? (share ? 'viewer' : 'owner');
  const manage = !share && role === 'owner';
  const edit = manage || (!share && role === 'editor');
  return {
    role,
    share,
    manage,
    edit,
    readOnly: !edit && share?.access !== 'edit',
    editBooking: (accountId) => edit || Boolean(share?.edit_account_ids.includes(accountId)),
  };
}

export function useAccess(): Access {
  return accessOf(useAuth().activeWorkspace);
}

/** The workspace to start in: the remembered one, else the first the user owns. */
export function pickWorkspace(list: Workspace[], remembered: string): Workspace | null {
  return list.find((w) => w.id === remembered) ?? list.find((w) => accessOf(w).manage) ?? list[0] ?? null;
}

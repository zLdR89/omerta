import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import {
  api,
  type AuthStatus,
  type CombinedView,
  type Person,
  type Principal,
  type SharedEntry,
  type SystemStatus,
  type Workspace,
} from './api';
import { useI18n } from '../i18n/context';
import { pickWorkspace } from './access';
import { loadPreferences, resetPreferences } from './preferences';
import { pickView } from './views';
import { usePersistentState } from './usePersistentState';

interface AuthContextValue {
  loading: boolean;
  authStatus: AuthStatus | null;
  principal: Principal | null;
  systemStatus: SystemStatus | null;
  /** Workspaces the user is a member of. */
  workspaces: Workspace[];
  /** Accounts other people share, one entry per person's workspace (`share` is set). */
  sharedWorkspaces: Workspace[];
  activeWorkspace: Workspace | null;
  /** Saved combined views, and the one shown instead of a workspace. */
  views: CombinedView[];
  activeView: CombinedView | null;
  /** '' goes back to the workspace. */
  setActiveViewId: (id: string) => void;
  refreshViews: () => Promise<void>;
  persons: Person[];
  /** Global person filter for the active workspace ('' = everyone). */
  personFilter: string;
  setPersonFilter: (id: string) => void;
  setActiveWorkspaceId: (id: string) => void;
  refreshSession: () => Promise<void>;
  refreshWorkspaces: () => Promise<void>;
  refreshPersons: () => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [authStatus, setAuthStatus] = useState<AuthStatus | null>(null);
  const [principal, setPrincipal] = useState<Principal | null>(null);
  const [systemStatus, setSystemStatus] = useState<SystemStatus | null>(null);
  const { t } = useI18n();
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [shared, setShared] = useState<SharedEntry[]>([]);
  const [activeWorkspaceId, setActiveWorkspaceIdState] = useState<string>(() => {
    try {
      return localStorage.getItem('omerta.workspace') || '';
    } catch {
      return '';
    }
  });
  const [persons, setPersons] = useState<Person[]>([]);
  const [views, setViews] = useState<CombinedView[]>([]);
  // Chosen in this tab; null means nothing yet, so a start view may open.
  const [chosenView, setChosenView] = useState<string | null>(() => {
    try {
      return sessionStorage.getItem('omerta.view');
    } catch {
      return null;
    }
  });
  const [openedPath] = useState(() => window.location.pathname);

  const setActiveViewId = useCallback((id: string) => {
    setChosenView(id);
    try {
      sessionStorage.setItem('omerta.view', id);
    } catch {
      // ignore
    }
  }, []);
  const refreshViews = useCallback(async () => {
    setViews((await api.listViews()).views || []);
  }, []);

  const setActiveWorkspaceId = useCallback((id: string) => {
    setActiveWorkspaceIdState(id);
    setActiveViewId('');
    try {
      localStorage.setItem('omerta.workspace', id);
    } catch {
      // ignore
    }
  }, [setActiveViewId]);

  const refreshWorkspaces = useCallback(async () => {
    const res = await api.listWorkspaces();
    setWorkspaces(res.workspaces || []);
    setShared(res.shared || []);
    await refreshViews(); // sources may have come or gone
  }, [refreshViews]);

  const refreshSession = useCallback(async () => {
    let demo = false;
    try {
      const status = await api.authStatus();
      setAuthStatus(status);
      demo = Boolean(status.demo_mode);
    } catch {
      setAuthStatus({ initialized: true, registration_enabled: false });
    }
    try {
      const me = await api.me();
      // The demo account is shared by every visitor: keep its preferences in this browser.
      await loadPreferences({ remote: !demo });
      setPrincipal(me);
      const [wsRes, viewRes, sysRes] = await Promise.all([
        api.listWorkspaces(),
        api.listViews().catch(() => ({ views: [] as CombinedView[] })),
        api.systemStatus().catch(() => null),
      ]);
      setWorkspaces(wsRes.workspaces || []);
      setShared(wsRes.shared || []);
      setViews(viewRes.views || []);
      setSystemStatus(sysRes);
    } catch {
      setPrincipal(null);
      setWorkspaces([]);
      setShared([]);
      setViews([]);
      setSystemStatus(null);
      setPersons([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshSession();
  }, [refreshSession]);

  const sharedWorkspaces = useMemo<Workspace[]>(
    () =>
      shared.map((s) => ({
        id: s.id,
        name: t.sharing.sharedBy.replace('{name}', s.shared_by),
        kind: 'personal',
        default_currency: s.default_currency,
        created_at: '',
        share: s,
      })),
    [shared, t]
  );
  // A remembered workspace the user lost access to falls back to one of their own.
  const activeWorkspace = useMemo(
    () => pickWorkspace([...workspaces, ...sharedWorkspaces], activeWorkspaceId),
    [workspaces, sharedWorkspaces, activeWorkspaceId]
  );

  const activeView = useMemo(() => pickView(views, chosenView, openedPath), [views, chosenView, openedPath]);

  // Members linked to a person start with their own finances; the shared demo shows everything.
  const me = authStatus?.demo_mode ? '' : (activeWorkspace?.person_id ?? '');
  const [storedPerson, setStoredPerson] = usePersistentState<string>(`person.${activeWorkspace?.id ?? ''}`, me);
  const personFilter = persons.some((p) => p.id === storedPerson) ? storedPerson : '';
  const setPersonFilter = useCallback((id: string) => setStoredPerson(id), [setStoredPerson]);

  const refreshPersons = useCallback(async () => {
    if (!principal || !activeWorkspace) {
      setPersons([]);
      return;
    }
    try {
      const res = await api.listPersons(activeWorkspace.id);
      setPersons(res.persons || []);
    } catch {
      setPersons([]);
    }
  }, [principal, activeWorkspace]);

  useEffect(() => {
    void refreshPersons();
  }, [refreshPersons]);

  const logout = useCallback(async () => {
    try {
      await api.logout();
    } finally {
      resetPreferences();
      setPrincipal(null);
      setWorkspaces([]);
      setShared([]);
      setPersons([]);
      setViews([]);
      setChosenView(null);
      try {
        sessionStorage.removeItem('omerta.view');
      } catch {
        // ignore
      }
      setSystemStatus(null);
    }
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      loading,
      authStatus,
      principal,
      systemStatus,
      workspaces,
      sharedWorkspaces,
      activeWorkspace,
      views,
      activeView,
      setActiveViewId,
      refreshViews,
      persons,
      personFilter,
      setPersonFilter,
      setActiveWorkspaceId,
      refreshSession,
      refreshWorkspaces,
      refreshPersons,
      logout,
    }),
    [
      loading,
      authStatus,
      principal,
      systemStatus,
      workspaces,
      sharedWorkspaces,
      activeWorkspace,
      views,
      activeView,
      setActiveViewId,
      refreshViews,
      persons,
      personFilter,
      setPersonFilter,
      setActiveWorkspaceId,
      refreshSession,
      refreshWorkspaces,
      refreshPersons,
      logout,
    ]
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used within AuthProvider');
  return ctx;
}

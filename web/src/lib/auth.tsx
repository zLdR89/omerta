import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import {
  api,
  type AuthStatus,
  type Person,
  type Principal,
  type SystemStatus,
  type Workspace,
} from './api';

interface AuthContextValue {
  loading: boolean;
  authStatus: AuthStatus | null;
  principal: Principal | null;
  systemStatus: SystemStatus | null;
  workspaces: Workspace[];
  activeWorkspace: Workspace | null;
  persons: Person[];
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
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [activeWorkspaceId, setActiveWorkspaceIdState] = useState<string>(() => {
    try {
      return localStorage.getItem('omerta.workspace') || '';
    } catch {
      return '';
    }
  });
  const [persons, setPersons] = useState<Person[]>([]);

  const setActiveWorkspaceId = useCallback((id: string) => {
    setActiveWorkspaceIdState(id);
    try {
      localStorage.setItem('omerta.workspace', id);
    } catch {
      // ignore
    }
  }, []);

  const refreshWorkspaces = useCallback(async () => {
    const res = await api.listWorkspaces();
    const list = res.workspaces || [];
    setWorkspaces(list);
    setActiveWorkspaceIdState((prev) => {
      if (prev && list.some((w) => w.id === prev)) return prev;
      const next = list[0]?.id || '';
      try {
        if (next) localStorage.setItem('omerta.workspace', next);
      } catch {
        // ignore
      }
      return next;
    });
  }, []);

  const refreshSession = useCallback(async () => {
    setLoading(true);
    try {
      const status = await api.authStatus();
      setAuthStatus(status);
    } catch {
      setAuthStatus({ initialized: true, registration_enabled: false });
    }
    try {
      const me = await api.me();
      setPrincipal(me);
      const [wsRes, sysRes] = await Promise.all([
        api.listWorkspaces(),
        api.systemStatus().catch(() => null),
      ]);
      const list = wsRes.workspaces || [];
      setWorkspaces(list);
      setSystemStatus(sysRes);
      setActiveWorkspaceIdState((prev) => {
        if (prev && list.some((w) => w.id === prev)) return prev;
        const next = list[0]?.id || '';
        try {
          if (next) localStorage.setItem('omerta.workspace', next);
        } catch {
          // ignore
        }
        return next;
      });
    } catch {
      setPrincipal(null);
      setWorkspaces([]);
      setSystemStatus(null);
      setPersons([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refreshSession();
  }, [refreshSession]);

  const activeWorkspace = useMemo(
    () => workspaces.find((w) => w.id === activeWorkspaceId) || workspaces[0] || null,
    [workspaces, activeWorkspaceId]
  );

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
      setPrincipal(null);
      setWorkspaces([]);
      setPersons([]);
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
      activeWorkspace,
      persons,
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
      activeWorkspace,
      persons,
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

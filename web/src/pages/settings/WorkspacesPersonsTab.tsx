import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Download, FileJson, FileSpreadsheet, Layers, Plus, Share2, Trash2, Upload, Wallet } from 'lucide-react';
import { api, type Account, type Person, type Workspace, type WorkspaceKind } from '../../lib/api';
import { accessOf } from '../../lib/access';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { formatMinor } from '../../lib/money';
import { formatAccountLabel } from '../../lib/formatters';
import { accountSubtitle } from '../../lib/accounts';
import { MoveDialog } from '../../components/MoveDialog';
import {
  Button,
  GlassPanel,
  InfoTip,
  Input,
  Select,
  StatusPill,
  WorkspaceKindBadge,
} from '../../components/ui';

export function WorkspacesPersonsTab() {
  const { workspaces, sharedWorkspaces = [], activeWorkspace, refreshWorkspaces, setActiveWorkspaceId } = useAuth();
  const owned = useMemo(() => workspaces.filter((w) => accessOf(w).manage), [workspaces]);
  const { locale, t } = useI18n();

  const [wsName, setWsName] = useState('');
  const [wsKind, setWsKind] = useState<WorkspaceKind>('business');
  const [wsCurrency, setWsCurrency] = useState('EUR');
  const [exportWsId, setExportWsId] = useState('');
  const [restoring, setRestoring] = useState(false);
  const restoreInputRef = useRef<HTMLInputElement>(null);

  const [allAccounts, setAllAccounts] = useState<Account[]>([]);
  const [personsByWorkspace, setPersonsByWorkspace] = useState<Record<string, Person[]>>({});
  const [moving, setMoving] = useState<{ account: Account; target: string } | null>(null);
  const [assigningPersonId, setAssigningPersonId] = useState<string | null>(null);
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  const loadAllAccounts = useCallback(async () => {
    try {
      const res = await api.listAllAccounts();
      setAllAccounts(res.accounts || []);
    } catch {
      setAllAccounts([]);
    }
  }, []);

  const loadAllPersons = useCallback(async () => {
    if (workspaces.length === 0) {
      setPersonsByWorkspace({});
      return;
    }
    const entries = await Promise.all(
      workspaces.map(async (w) => {
        try {
          const res = await api.listPersons(w.id);
          return [w.id, res.persons || []] as const;
        } catch {
          return [w.id, [] as Person[]] as const;
        }
      })
    );
    const next: Record<string, Person[]> = {};
    for (const [wsId, list] of entries) next[wsId] = list;
    setPersonsByWorkspace(next);
  }, [workspaces]);

  useEffect(() => {
    void loadAllAccounts();
  }, [loadAllAccounts]);

  useEffect(() => {
    void loadAllPersons();
  }, [loadAllPersons]);

  const workspaceMap = useMemo(() => {
    const m = new Map<string, Workspace>();
    for (const w of workspaces) m.set(w.id, w);
    return m;
  }, [workspaces]);

  const effectiveExportWsId = exportWsId || (owned.find((w) => w.id === activeWorkspace?.id) ?? owned[0])?.id || '';

  async function handleCreateWorkspace(e: React.FormEvent) {
    e.preventDefault();
    setError('');
    try {
      const created = await api.createWorkspace({
        name: wsName.trim(),
        kind: wsKind,
        default_currency: wsCurrency.toUpperCase(),
      });
      setWsName('');
      await refreshWorkspaces();
      setActiveWorkspaceId(created.id);
      setBanner(`Workspace "${created.name}" created.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create workspace');
    }
  }

  async function handleUpdateWorkspaceKind(ws: Workspace, kind: WorkspaceKind) {
    setError('');
    try {
      await api.updateWorkspace(ws.id, { kind });
      await refreshWorkspaces();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update workspace');
    }
  }

  async function handleRenameWorkspace(ws: Workspace, newName: string) {
    const trimmed = newName.trim();
    if (!trimmed || trimmed === ws.name) return;
    setError('');
    try {
      await api.updateWorkspace(ws.id, { name: trimmed });
      await refreshWorkspaces();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rename workspace');
    }
  }

  async function handleDeleteWorkspace(ws: Workspace) {
    setError('');
    try {
      await api.deleteWorkspace(ws.id);
      await refreshWorkspaces();
      await loadAllAccounts();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete workspace');
    }
  }

  async function handleGiveUp(ws: Workspace) {
    if (!window.confirm(t.sharing.shared.giveUpConfirm.replace('{name}', ws.share?.shared_by ?? ''))) return;
    setError('');
    try {
      await api.giveUpShare(ws.id);
      await refreshWorkspaces();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }


  async function handleAssignPerson(acc: Account, newPersonId: string) {
    if ((acc.person_id || '') === newPersonId) return;
    setAssigningPersonId(acc.id);
    setError('');
    setBanner('');
    try {
      await api.patchAccount(acc.workspace_id, acc.id, { person_id: newPersonId });
      const wsPersons = personsByWorkspace[acc.workspace_id] || [];
      const personName = newPersonId
        ? wsPersons.find((p) => p.id === newPersonId)?.name || newPersonId
        : t.app.unassigned;
      setBanner(`"${formatAccountLabel(acc, t.accountTypes)}" → ${personName}`);
      await loadAllAccounts();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to assign person');
    } finally {
      setAssigningPersonId(null);
    }
  }

  async function handleRestoreBackup(file: File | undefined) {
    if (!file || !effectiveExportWsId) return;
    setRestoring(true);
    setError('');
    setBanner('');
    try {
      const res = await api.importWorkspaceBackup(effectiveExportWsId, file, false);
      setBanner(
        `Backup restored: +${res.accounts_restored} accounts, +${res.transactions_added} transactions (${res.transactions_skipped} skipped), +${res.contracts_restored} contracts, +${res.budgets_restored} budgets, +${res.holdings_restored} holdings.`
      );
      await loadAllAccounts();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Backup restore failed');
    } finally {
      setRestoring(false);
    }
  }

  return (
    <div className="space-y-6">
      {banner && (
        <div className="rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-2.5 text-sm status-positive">
          {banner}
        </div>
      )}
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-2.5 text-sm status-critical">
          {error}
        </div>
      )}

      {/* Global Workspaces CRUD */}
      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <Layers className="h-4 w-4 text-primary" />
          <h2 className="text-base font-bold">{t.settings.workspaces.title}</h2>
          <InfoTip title={t.phase25.tips.workspaceKindTitle} text={t.phase25.tips.workspaceKind} />
        </div>

        <div className="space-y-2.5">
          {workspaces.map((ws) => (
            <div
              key={ws.id}
              className="rounded-md border border-border bg-muted/25 p-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="flex items-center gap-2 flex-wrap">
                <Input
                  defaultValue={ws.name}
                  disabled={!accessOf(ws).manage}
                  onBlur={(e) => void handleRenameWorkspace(ws, e.target.value)}
                  className="h-8 w-44 font-semibold"
                />
                <WorkspaceKindBadge kind={ws.kind} label={t.workspaceKinds[ws.kind] || ws.kind} />
                <span className="font-data text-xs text-muted-foreground">{ws.default_currency}</span>
                {!accessOf(ws).manage && <StatusPill tone="neutral">{t.sharing.roles[accessOf(ws).role]}</StatusPill>}
              </div>

              {accessOf(ws).manage && <div className="flex items-center gap-2">
                <Select
                  value={ws.kind}
                  onChange={(e) => void handleUpdateWorkspaceKind(ws, e.target.value as WorkspaceKind)}
                  className="h-8 text-xs"
                >
                  <option value="personal">{t.workspaceKinds.personal}</option>
                  <option value="business">{t.workspaceKinds.business}</option>
                  <option value="household">{t.workspaceKinds.household}</option>
                </Select>
                {owned.length > 1 && (
                  <Button size="sm" variant="ghost" onClick={() => void handleDeleteWorkspace(ws)} aria-label={t.app.delete}>
                    <Trash2 className="h-3.5 w-3.5 status-critical" />
                  </Button>
                )}
              </div>}
            </div>
          ))}
        </div>

        <form onSubmit={handleCreateWorkspace} className="grid gap-2.5 sm:grid-cols-4 border-t border-border pt-4">
          <Input
            placeholder={t.settings.workspaces.name}
            value={wsName}
            onChange={(e) => setWsName(e.target.value)}
            required
          />
          <Select value={wsKind} onChange={(e) => setWsKind(e.target.value as WorkspaceKind)}>
            <option value="personal">{t.workspaceKinds.personal}</option>
            <option value="business">{t.workspaceKinds.business}</option>
            <option value="household">{t.workspaceKinds.household}</option>
          </Select>
          <Input
            value={wsCurrency}
            onChange={(e) => setWsCurrency(e.target.value.toUpperCase())}
            maxLength={3}
            className="font-data"
          />
          <Button type="submit">
            <Plus className="h-4 w-4" />
            <span>{t.settings.workspaces.createTitle}</span>
          </Button>
        </form>
      </GlassPanel>

      {sharedWorkspaces.length > 0 && (
        <GlassPanel className="space-y-3">
          <div className="flex items-center gap-2">
            <Share2 className="h-4 w-4 text-primary" />
            <div>
              <h2 className="text-base font-bold">{t.sharing.shared.title}</h2>
              <p className="text-xs text-muted-foreground">{t.sharing.shared.subtitle}</p>
            </div>
          </div>
          <ul className="divide-y divide-border">
            {sharedWorkspaces.map((ws) => (
              <li key={ws.id} className="flex flex-wrap items-center justify-between gap-3 py-2.5">
                <span className="flex flex-wrap items-center gap-2 text-sm font-semibold">
                  {ws.name}
                  <StatusPill tone="neutral">{t.sharing.access[ws.share?.access ?? 'view']}</StatusPill>
                </span>
                <Button size="sm" variant="outline" onClick={() => void handleGiveUp(ws)}>
                  {t.sharing.shared.giveUp}
                </Button>
              </li>
            ))}
          </ul>
        </GlassPanel>
      )}

      {/* Unified All-Accounts Table Across ALL Workspaces */}
      <GlassPanel className="space-y-4">
        <div className="flex items-start justify-between gap-2">
          <div>
            <div className="flex items-center gap-2">
              <Wallet className="h-4 w-4 text-primary" />
              <h2 className="text-base font-bold">{t.phase25.allAccountsTitle}</h2>
              <InfoTip title={t.phase25.tips.aadMoveTitle} text={t.phase25.tips.aadMove} />
            </div>
            <p className="text-xs text-muted-foreground mt-0.5">{t.phase25.allAccountsSubtitle}</p>
          </div>
          <span className="font-data text-xs text-muted-foreground shrink-0">{allAccounts.length}</span>
        </div>

        {allAccounts.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t.dashboard.noAccounts}</p>
        ) : (
          <div className="space-y-2">
            {allAccounts.map((acc) => {
              const ownerWs = workspaceMap.get(acc.workspace_id);
              const wsPersons = personsByWorkspace[acc.workspace_id] || [];
              const busy = assigningPersonId === acc.id;
              return (
                <div
                  key={acc.id}
                  className="rounded-md border border-border bg-muted/25 p-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-0.5">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-sm font-semibold truncate">{formatAccountLabel(acc, t.accountTypes)}</span>
                      {ownerWs && (
                        <WorkspaceKindBadge
                          kind={ownerWs.kind}
                          label={t.workspaceKinds[ownerWs.kind] || ownerWs.kind}
                        />
                      )}
                    </div>
                    <div className="font-data text-xs text-muted-foreground">
                      {accountSubtitle(acc, t.accountTypes)} •{' '}
                      <span className="text-foreground font-semibold">
                        {formatMinor(acc.balance_minor, acc.currency, locale)}
                      </span>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2 shrink-0">
                    <Select
                      value={acc.workspace_id}
                      disabled={owned.length < 2 || !accessOf(ownerWs).manage || busy}
                      onChange={(e) => {
                        if (e.target.value !== acc.workspace_id) setMoving({ account: acc, target: e.target.value });
                      }}
                      className="h-8 text-xs min-w-[160px]"
                      aria-label={t.settings.workspaces.targetWorkspace}
                    >
                      {workspaces.filter((w) => w.id === acc.workspace_id || accessOf(w).manage).map((w) => (
                        <option key={w.id} value={w.id}>
                          {w.name} ({t.workspaceKinds[w.kind] || w.kind})
                        </option>
                      ))}
                    </Select>
                    <Select
                      value={acc.person_id || ''}
                      disabled={(wsPersons.length === 0 && !acc.person_id) || !accessOf(ownerWs).edit || busy}
                      onChange={(e) => void handleAssignPerson(acc, e.target.value)}
                      className="h-8 text-xs min-w-[140px]"
                      aria-label={t.dashboard.assignPerson}
                    >
                      <option value="">{t.app.unassigned}</option>
                      {wsPersons.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                        </option>
                      ))}
                    </Select>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </GlassPanel>

      {moving && (
        <MoveDialog
          subject={{
            kind: 'account',
            id: moving.account.id,
            label: formatAccountLabel(moving.account, t.accountTypes),
            workspaceId: moving.account.workspace_id,
          }}
          targets={owned.filter((w) => w.id !== moving.account.workspace_id)}
          initialTarget={moving.target}
          onClose={() => setMoving(null)}
          onMoved={(target) => {
            setBanner(`"${formatAccountLabel(moving.account, t.accountTypes)}" → ${target.name}`);
            setMoving(null);
            void loadAllAccounts();
          }}
        />
      )}

      {/* Zero Lock-In Data Export & Backup */}
      {effectiveExportWsId && (
        <GlassPanel className="space-y-4">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
            <div>
              <div className="flex items-center gap-2">
                <Download className="h-4 w-4 text-primary" />
                <h2 className="text-base font-bold">{t.phase25.exportTitle}</h2>
              </div>
              <p className="text-xs text-muted-foreground mt-0.5">{t.phase25.exportSubtitle}</p>
            </div>
            {owned.length > 1 && (
              <Select
                aria-label="Export workspace"
                value={effectiveExportWsId}
                onChange={(e) => setExportWsId(e.target.value)}
                className="h-9 text-xs sm:min-w-[180px]"
              >
                {owned.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name} ({t.workspaceKinds[w.kind] || w.kind})
                  </option>
                ))}
              </Select>
            )}
          </div>

          <div className="flex flex-wrap gap-2.5">
            <a
              href={api.exportTransactionsCSVUrl(effectiveExportWsId, locale === 'de' ? 'semicolon' : 'comma')}
              download
              className="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-border bg-card px-4 text-sm font-semibold text-foreground hover:bg-muted transition-colors"
            >
              <FileSpreadsheet className="h-4 w-4 text-primary" />
              <span>{t.phase25.exportCsvButton}</span>
            </a>
            <a
              href={api.exportWorkspaceBackupUrl(effectiveExportWsId)}
              download
              className="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-border bg-card px-4 text-sm font-semibold text-foreground hover:bg-muted transition-colors"
            >
              <FileJson className="h-4 w-4 text-secondary" />
              <span>{t.phase25.exportJsonButton}</span>
            </a>
            <Button
              type="button"
              variant="outline"
              disabled={restoring}
              onClick={() => restoreInputRef.current?.click()}
            >
              <Upload className="h-4 w-4 text-primary" />
              <span>{restoring ? t.phase25.restoring : t.phase25.restoreJsonButton}</span>
            </Button>
            <input
              ref={restoreInputRef}
              type="file"
              accept=".json,application/json"
              className="hidden"
              onChange={(e) => {
                void handleRestoreBackup(e.target.files?.[0]);
                e.target.value = '';
              }}
            />
          </div>
          <p className="text-xs text-muted-foreground">{t.phase25.exportSecretNote}</p>
        </GlassPanel>
      )}
    </div>
  );
}

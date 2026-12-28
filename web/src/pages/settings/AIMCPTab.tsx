import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Bot, Check, Copy, Key, Shield, Trash2 } from 'lucide-react';
import { api, type APIToken } from '../../lib/api';
import { accessOf } from '../../lib/access';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { formatDateTime } from '../../lib/money';
import { AIFunctions } from './AIFunctions';
import { AIProviderForm } from './AIProviderForm';
import { Button, GlassPanel, InfoTip, Input, Select, StatusPill } from '../../components/ui';

const READ_ONLY_SCOPES = [
  'read:accounts',
  'read:transactions',
  'read:analytics',
  'read:contracts',
  'read:rules',
  'read:connections',
];

type WorkspaceScopeMode = 'all' | 'multi' | 'single';

export function AIMCPTab() {
  const { activeWorkspace: current, workspaces: all, systemStatus, principal } = useAuth();
  // Tokens only work in workspaces their user owns.
  const workspaces = useMemo(() => all.filter((w) => accessOf(w).manage), [all]);
  const activeWorkspace = workspaces.find((w) => w.id === current?.id) ?? workspaces[0] ?? null;
  const { locale, t } = useI18n();

  const [tokens, setTokens] = useState<APIToken[]>([]);
  const [name, setName] = useState('MCP Read-Only Agent');
  const [selectedScopes, setSelectedScopes] = useState<string[]>([
    'read:accounts',
    'read:transactions',
    'read:analytics',
    'read:contracts',
  ]);
  const [piiMode, setPiiMode] = useState<'strict' | 'balanced' | 'full'>('strict');
  const [scopeMode, setScopeMode] = useState<WorkspaceScopeMode>('all');
  const [singleWorkspaceId, setSingleWorkspaceId] = useState<string>('');
  const [multiWorkspaceIds, setMultiWorkspaceIds] = useState<string[]>([]);
  const [mintedRaw, setMintedRaw] = useState<string>('');
  const [copied, setCopied] = useState(false);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (activeWorkspace && !singleWorkspaceId) {
      setSingleWorkspaceId(activeWorkspace.id);
    }
    if (workspaces.length > 0 && multiWorkspaceIds.length === 0) {
      setMultiWorkspaceIds(workspaces.map((w) => w.id));
    }
  }, [activeWorkspace, workspaces, singleWorkspaceId, multiWorkspaceIds.length]);

  const loadTokens = useCallback(async () => {
    try {
      const res = await api.listGlobalTokens();
      setTokens(res.tokens || []);
    } catch {
      if (activeWorkspace) {
        const fallback = await api.listTokens(activeWorkspace.id);
        setTokens(fallback.tokens || []);
      }
    }
  }, [activeWorkspace]);

  useEffect(() => {
    void loadTokens();
  }, [loadTokens]);

  const wsNameMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const w of workspaces) m.set(w.id, w.name);
    return m;
  }, [workspaces]);

  function toggleScope(sc: string) {
    setSelectedScopes((prev) => (prev.includes(sc) ? prev.filter((x) => x !== sc) : [...prev, sc]));
  }

  function toggleWorkspace(wsId: string) {
    setMultiWorkspaceIds((prev) =>
      prev.includes(wsId) ? prev.filter((x) => x !== wsId) : [...prev, wsId]
    );
  }

  async function handleCreateToken(e: React.FormEvent) {
    e.preventDefault();
    if (selectedScopes.length === 0) return;
    if (scopeMode === 'multi' && multiWorkspaceIds.length === 0) return;
    setCreating(true);
    setError('');
    try {
      const payload =
        scopeMode === 'all'
          ? {
              name: name.trim(),
              all_workspaces: true,
              scopes: selectedScopes,
              pii_mode: piiMode,
            }
          : scopeMode === 'multi'
            ? {
                name: name.trim(),
                workspace_ids: multiWorkspaceIds,
                all_workspaces: false,
                scopes: selectedScopes,
                pii_mode: piiMode,
              }
            : {
                name: name.trim(),
                workspace_id: singleWorkspaceId || activeWorkspace?.id,
                all_workspaces: false,
                scopes: selectedScopes,
                pii_mode: piiMode,
              };

      const res = await api.createGlobalToken(payload);
      setMintedRaw(res.raw_token);
      setName('MCP Read-Only Agent');
      await loadTokens();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create token');
    } finally {
      setCreating(false);
    }
  }

  async function handleRevoke(tokenId: string) {
    setError('');
    try {
      await api.revokeGlobalToken(tokenId);
      await loadTokens();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to revoke token');
    }
  }

  async function copyRaw(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // ignore
    }
  }

  const activePII = systemStatus?.ai_pii_mode || 'disabled';
  const piiDesc =
    activePII === 'strict'
      ? t.settings.ai.piiDescStrict
      : activePII === 'balanced'
        ? t.settings.ai.piiDescBalanced
        : activePII === 'full'
          ? t.settings.ai.piiDescFull
          : t.settings.ai.piiDescDisabled;

  const mcpSnippet = mintedRaw
    ? JSON.stringify(
        {
          mcpServers: {
            omerta: {
              url: `${window.location.origin}/mcp`,
              headers: {
                Authorization: `Bearer ${mintedRaw}`,
              },
            },
          },
        },
        null,
        2
      )
    : '';

  function renderTokenWorkspaceScope(tok: APIToken) {
    if (tok.all_workspaces) {
      return <StatusPill tone="primary">{t.phase25.tokenScopeAll}</StatusPill>;
    }
    const ids = tok.workspace_ids && tok.workspace_ids.length > 0 ? tok.workspace_ids : [tok.workspace_id];
    const names = ids.map((id) => wsNameMap.get(id) || id.slice(0, 8));
    return <StatusPill tone="neutral">{names.join(', ')}</StatusPill>;
  }

  return (
    <div className="space-y-6">
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-2.5 text-sm status-critical">
          {error}
        </div>
      )}

      {/* AI Provider & PII Redaction Status */}
      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <Bot className="h-5 w-5 text-primary" />
          <h2 className="text-base font-bold">{t.settings.ai.statusTitle}</h2>
          <InfoTip title={t.phase25.tips.piiModeTitle} text={t.phase25.tips.piiMode} />
        </div>

        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div className="rounded-md border border-border bg-muted/25 p-3">
            <div className="text-xs text-muted-foreground">{t.settings.ai.aiEnabled}</div>
            <div className="mt-1.5">
              <StatusPill tone={systemStatus?.ai_enabled ? 'positive' : 'neutral'}>
                {systemStatus?.ai_enabled ? t.settings.ai.active : t.settings.ai.disabled}
              </StatusPill>
            </div>
          </div>

          <div className="rounded-md border border-border bg-muted/25 p-3">
            <div className="text-xs text-muted-foreground">{t.settings.ai.piiMode}</div>
            <div className="mt-1.5 font-data text-sm font-bold uppercase text-primary">{activePII}</div>
          </div>

          <div className="rounded-md border border-border bg-muted/25 p-3">
            <div className="text-xs text-muted-foreground">{t.settings.ai.model}</div>
            <div className="mt-1.5 font-data text-sm font-semibold truncate">
              {systemStatus?.ai_model || '—'}
            </div>
          </div>

          <div className="rounded-md border border-border bg-muted/25 p-3">
            <div className="text-xs text-muted-foreground">
              {t.settings.ai.dbDriver} / {t.settings.ai.version}
            </div>
            <div className="mt-1.5 font-data text-sm font-semibold">
              {systemStatus?.db_driver || 'sqlite'} • {systemStatus?.version || 'dev'}
            </div>
          </div>
        </div>

        <div className="rounded-md border border-border bg-muted/20 p-3 flex items-start gap-2.5 text-xs text-muted-foreground">
          <Shield className="h-4 w-4 text-status-positive shrink-0 mt-0.5" />
          <span>{piiDesc}</span>
        </div>
      </GlassPanel>

      <AIFunctions />

      {principal?.role === 'admin' && <AIProviderForm />}

      {/* Global Read-Only MCP & API Token Manager */}
      <GlassPanel variant="featured" className="space-y-5">
        <div className="flex items-start gap-2.5">
          <Key className="h-5 w-5 text-primary shrink-0 mt-0.5" />
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-base font-bold">{t.settings.ai.mcpTitle}</h2>
              <InfoTip title={t.phase25.tips.tokenWorkspaceTitle} text={t.phase25.tips.tokenWorkspace} />
            </div>
            <p className="text-xs text-muted-foreground">{t.settings.ai.mcpSubtitle}</p>
          </div>
        </div>

        {/* One-time raw token reveal */}
        {mintedRaw && (
          <div className="rounded-md border border-status-warning/50 bg-status-warning/10 p-4 space-y-3">
            <div className="text-sm font-semibold status-warning">{t.settings.ai.rawTokenWarning}</div>
            <div className="flex items-center gap-2">
              <Input readOnly value={mintedRaw} className="font-data text-xs" />
              <Button size="sm" variant="secondary" onClick={() => void copyRaw(mintedRaw)}>
                {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                <span>{copied ? t.app.copied : t.app.copy}</span>
              </Button>
            </div>
            <div className="space-y-1">
              <div className="text-xs font-semibold text-muted-foreground">{t.settings.ai.mcpConfigSnippet}</div>
              <pre className="overflow-x-auto rounded-md border border-border bg-background p-3 font-data text-[11px]">
                {mcpSnippet}
              </pre>
            </div>
          </div>
        )}

        {/* Create Token Form */}
        <form onSubmit={handleCreateToken} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.settings.ai.tokenName}
              </label>
              <Input value={name} onChange={(e) => setName(e.target.value)} required />
            </div>

            <div className="space-y-1">
              <div className="flex items-center gap-1.5">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t.settings.ai.tokenPiiMode}
                </label>
                <InfoTip title={t.phase25.tips.piiModeTitle} text={t.phase25.tips.piiMode} />
              </div>
              <Select
                value={piiMode}
                onChange={(e) => setPiiMode(e.target.value as 'strict' | 'balanced' | 'full')}
                className="w-full"
              >
                <option value="strict">strict (recommended for external LLMs)</option>
                <option value="balanced">balanced</option>
                <option value="full">full (local Ollama / LAN only)</option>
              </Select>
            </div>
          </div>

          {/* Workspace Access Scope */}
          <div className="space-y-2 rounded-md border border-border bg-muted/20 p-3">
            <div className="flex items-center gap-1.5">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.phase25.tokenScopeMode}
              </span>
              <InfoTip title={t.phase25.tips.tokenWorkspaceTitle} text={t.phase25.tips.tokenWorkspace} />
            </div>
            <div className="grid gap-2 sm:grid-cols-3">
              {(
                [
                  { id: 'all', label: t.phase25.tokenScopeAll },
                  { id: 'multi', label: t.phase25.tokenScopeMulti },
                  { id: 'single', label: t.phase25.tokenScopeSingle },
                ] as const
              ).map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setScopeMode(opt.id)}
                  className={`rounded-md border px-3 py-2 text-left text-xs font-medium transition-colors ${
                    scopeMode === opt.id
                      ? 'border-primary bg-primary/15 text-primary'
                      : 'border-border bg-card text-muted-foreground hover:text-foreground'
                  }`}
                >
                  {opt.label}
                </button>
              ))}
            </div>

            {scopeMode === 'single' && (
              <Select
                value={singleWorkspaceId}
                onChange={(e) => setSingleWorkspaceId(e.target.value)}
                className="w-full sm:max-w-xs"
              >
                {workspaces.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name} ({t.workspaceKinds[w.kind] || w.kind})
                  </option>
                ))}
              </Select>
            )}

            {scopeMode === 'multi' && (
              <div className="flex flex-wrap gap-2 pt-1">
                {workspaces.map((w) => {
                  const active = multiWorkspaceIds.includes(w.id);
                  return (
                    <button
                      key={w.id}
                      type="button"
                      onClick={() => toggleWorkspace(w.id)}
                      className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                        active
                          ? 'border-primary bg-primary/15 text-primary'
                          : 'border-border bg-card text-muted-foreground hover:text-foreground'
                      }`}
                    >
                      {w.name}
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          {/* Read-only scopes */}
          <div className="space-y-1.5">
            <div className="flex items-center gap-1.5">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.settings.ai.scopes}
              </span>
              <InfoTip title={t.phase25.tips.mcpScopesTitle} text={t.phase25.tips.mcpScopes} />
            </div>
            <div className="flex flex-wrap gap-2">
              {READ_ONLY_SCOPES.map((sc) => {
                const active = selectedScopes.includes(sc);
                return (
                  <button
                    key={sc}
                    type="button"
                    onClick={() => toggleScope(sc)}
                    className={`rounded-full border px-3 py-1 font-data text-xs transition-colors ${
                      active
                        ? 'border-primary bg-primary/15 text-primary font-semibold'
                        : 'border-border bg-card text-muted-foreground hover:text-foreground'
                    }`}
                  >
                    {sc}
                  </button>
                );
              })}
            </div>
          </div>

          <Button
            type="submit"
            disabled={
              creating ||
              selectedScopes.length === 0 ||
              (scopeMode === 'multi' && multiWorkspaceIds.length === 0)
            }
          >
            <Key className="h-4 w-4" />
            <span>{creating ? t.app.loading : t.settings.ai.mintButton}</span>
          </Button>
        </form>

        {/* Existing Tokens (All Workspaces) */}
        <div className="border-t border-border pt-4 space-y-2">
          {tokens.map((tok) => {
            const isRevoked = !!tok.revoked_at;
            return (
              <div
                key={tok.id}
                className="rounded-md border border-border bg-muted/25 p-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="space-y-1 min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold text-sm">{tok.name}</span>
                    <span className="font-data text-xs text-muted-foreground">{tok.token_prefix}…</span>
                    <StatusPill tone={isRevoked ? 'critical' : 'positive'}>
                      {isRevoked ? t.settings.ai.revoked : t.settings.ai.activeStatus}
                    </StatusPill>
                    <StatusPill tone="info">PII: {tok.pii_mode}</StatusPill>
                    {renderTokenWorkspaceScope(tok)}
                  </div>
                  <div className="font-data text-[11px] text-muted-foreground">
                    {tok.scopes.join(', ')} • {t.settings.ai.lastUsed}:{' '}
                    {tok.last_used_at ? formatDateTime(tok.last_used_at, locale) : '—'}
                  </div>
                </div>
                {!isRevoked && (
                  <Button size="sm" variant="destructive" onClick={() => void handleRevoke(tok.id)}>
                    <Trash2 className="h-3.5 w-3.5" />
                    <span>{t.settings.ai.revoke}</span>
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      </GlassPanel>
    </div>
  );
}

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  ArrowRightLeft,
  BookOpen,
  Building2,
  Check,
  CheckCircle2,
  Copy,
  Download,
  ExternalLink,
  History,
  Info,
  KeyRound,
  RefreshCw,
  Search,
  ShieldCheck,
  Trash2,
  Upload,
} from 'lucide-react';
import {
  api,
  type ASPSP,
  type Connection,
  type EnableBankingApp,
  type FinTSBankEndpoint,
  type FinTSSyncResponse,
  type SyncRun,
} from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { BANK_GUIDES, matchBankGuide } from '../../lib/bankGuides';
import { daysUntil, formatDate, formatDateTime } from '../../lib/money';
import { OpenbankPayCard } from '../../components/OpenbankPayCard';
import {
  Button,
  GlassPanel,
  InfoTip,
  Input,
  Modal,
  Select,
  StatusPill,
  Textarea,
} from '../../components/ui';

const COUNTRIES = ['DE', 'AT', 'CH', 'NL', 'FR', 'ES', 'IT', 'BE', 'FI', 'IE', 'LT', 'LU', 'PT', 'SE'];

export function ConnectionsTab() {
  const { activeWorkspace, workspaces } = useAuth();
  const { locale, t } = useI18n();
  const [searchParams, setSearchParams] = useSearchParams();

  const [connections, setConnections] = useState<Connection[]>([]);
  const [apps, setApps] = useState<EnableBankingApp[]>([]);
  const [recommendedCallback, setRecommendedCallback] = useState('');
  const [syncingId, setSyncingId] = useState<string | null>(null);
  const [auditConn, setAuditConn] = useState<Connection | null>(null);
  const [syncRuns, setSyncRuns] = useState<SyncRun[]>([]);
  const [moveConn, setMoveConn] = useState<Connection | null>(null);
  const [moveTargetWs, setMoveTargetWs] = useState('');
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  // Wizard state
  const [selectedAppIdRef, setSelectedAppIdRef] = useState('');
  const [generatedCert, setGeneratedCert] = useState('');
  const [callbackUrl, setCallbackUrl] = useState('');
  const [generatingKey, setGeneratingKey] = useState(false);
  const [showPemUpload, setShowPemUpload] = useState(false);
  const [uploadName, setUploadName] = useState('Enable Banking App');
  const [uploadAppUuid, setUploadAppUuid] = useState('');
  const [uploadPem, setUploadPem] = useState('');

  const [appUuidInput, setAppUuidInput] = useState('');
  const [savingAppUuid, setSavingAppUuid] = useState(false);

  const [country, setCountry] = useState('DE');
  const [aspsps, setAspsps] = useState<ASPSP[]>([]);
  const [loadingBanks, setLoadingBanks] = useState(false);
  const [bankSearch, setBankSearch] = useState('');
  const [selectedBank, setSelectedBank] = useState<ASPSP | null>(null);
  const [psuType, setPsuType] = useState<'personal' | 'business'>('personal');
  const [connectionLabel, setConnectionLabel] = useState('');
  const [renewConnId, setRenewConnId] = useState('');
  const [authorizing, setAuthorizing] = useState(false);
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const [expandedGuideId, setExpandedGuideId] = useState<string | null>('c24');

  // FinTS 3.0 Read-Only state (PIN is strictly ephemeral, never persisted)
  const [fintsBanks, setFintsBanks] = useState<FinTSBankEndpoint[]>([]);
  const [fintsSearch, setFintsSearch] = useState('');
  const [fintsName, setFintsName] = useState('');
  const [fintsBlz, setFintsBlz] = useState('');
  const [fintsUrl, setFintsUrl] = useState('');
  const [fintsUserId, setFintsUserId] = useState('');
  const [fintsCustomerId, setFintsCustomerId] = useState('');
  const [fintsIban, setFintsIban] = useState('');
  const [savingFinTS, setSavingFinTS] = useState(false);

  const [fintsSyncConn, setFintsSyncConn] = useState<Connection | null>(null);
  const [fintsPin, setFintsPin] = useState('');
  const [fintsChallenge, setFintsChallenge] = useState<FinTSSyncResponse | null>(null);
  const [fintsTan, setFintsTan] = useState('');
  const [fintsSyncing, setFintsSyncing] = useState(false);

  const loadAll = useCallback(async () => {
    if (!activeWorkspace) return;
    const [cRes, aRes, fbRes] = await Promise.all([
      api.listConnections(activeWorkspace.id),
      api.listEnableBankingApps(activeWorkspace.id),
      api.listFinTSBanks().catch(() => ({ banks: [] })),
    ]);
    setConnections(cRes.connections || []);
    setFintsBanks(fbRes.banks || []);
    const appList = aRes.apps || [];
    setApps(appList);
    setRecommendedCallback(aRes.recommended_callback || `${window.location.origin}/api/v1/connections/enable-banking/callback`);

    setSelectedAppIdRef((prev) => {
      if (prev && appList.some((a) => a.id === prev)) return prev;
      return appList[0]?.id || '';
    });
  }, [activeWorkspace]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  // Sync wizard fields when active app credential changes.
  const selectedApp = useMemo(
    () => apps.find((a) => a.id === selectedAppIdRef) || null,
    [apps, selectedAppIdRef]
  );

  useEffect(() => {
    if (selectedApp) {
      setAppUuidInput(selectedApp.app_id || '');
      if (selectedApp.certificate_pem) setGeneratedCert(selectedApp.certificate_pem);
      if (selectedApp.redirect_url) setCallbackUrl(selectedApp.redirect_url);
    }
  }, [selectedApp]);

  // Handle ?linked=1 and ?renew=<connId> URL query params.
  useEffect(() => {
    if (searchParams.get('linked') === '1') {
      setBanner(t.settings.connections.linkedSuccess);
      const next = new URLSearchParams(searchParams);
      next.delete('linked');
      next.delete('connection');
      setSearchParams(next, { replace: true });
    }
    const renew = searchParams.get('renew');
    if (renew) {
      setRenewConnId(renew);
    }
  }, [searchParams, setSearchParams, t.settings.connections.linkedSuccess]);

  // Default PSU type based on active workspace kind (Business workspace -> business PSU!).
  useEffect(() => {
    if (activeWorkspace?.kind === 'business') {
      setPsuType('business');
    } else {
      setPsuType('personal');
    }
  }, [activeWorkspace?.kind]);

  async function copyText(key: string, val: string) {
    try {
      await navigator.clipboard.writeText(val);
      setCopiedField(key);
      setTimeout(() => setCopiedField((prev) => (prev === key ? null : prev)), 2000);
    } catch {
      // ignore clipboard errors
    }
  }

  function downloadCertPem(pem: string) {
    const blob = new Blob([pem], { type: 'application/x-pem-file' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'omerta-enable-banking.crt';
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  async function handleGenerateKey() {
    if (!activeWorkspace) return;
    setGeneratingKey(true);
    setError('');
    try {
      const res = await api.generateEnableBankingKey(activeWorkspace.id, {
        name: `${activeWorkspace.name} Enable Banking`,
        redirect_url: `${window.location.origin}/api/v1/connections/enable-banking/callback`,
      });
      setGeneratedCert(res.certificate_pem);
      setCallbackUrl(res.callback_url);
      setSelectedAppIdRef(res.id);
      setAppUuidInput(res.app_id || '');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Key generation failed');
    } finally {
      setGeneratingKey(false);
    }
  }

  async function handleSaveUploadedPem(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace) return;
    setError('');
    try {
      const created = await api.createEnableBankingApp(activeWorkspace.id, {
        name: uploadName.trim() || 'Uploaded Enable Banking App',
        app_id: uploadAppUuid.trim(),
        private_key_pem: uploadPem,
        redirect_url: `${window.location.origin}/api/v1/connections/enable-banking/callback`,
      });
      setSelectedAppIdRef(created.id);
      setUploadPem('');
      setShowPemUpload(false);
      await loadAll();
      setBanner('App credential saved encrypted.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Invalid RSA private key PEM');
    }
  }

  async function handleSaveAppUuid() {
    if (!activeWorkspace || !selectedAppIdRef) return;
    setSavingAppUuid(true);
    setError('');
    try {
      await api.updateEnableBankingApp(activeWorkspace.id, selectedAppIdRef, {
        app_id: appUuidInput.trim(),
        redirect_url: callbackUrl || recommendedCallback,
      });
      await loadAll();
      setBanner('Application ID saved for reuse.');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save App ID');
    } finally {
      setSavingAppUuid(false);
    }
  }

  async function handleLoadBanks() {
    if (!activeWorkspace) return;
    setLoadingBanks(true);
    setError('');
    try {
      const res = await api.listEnableBankingASPSPs(activeWorkspace.id, country, selectedAppIdRef || undefined);
      setAspsps(res.aspsps || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to fetch ASPSP list');
    } finally {
      setLoadingBanks(false);
    }
  }

  async function handleAuthorizeBank() {
    if (!activeWorkspace || !selectedBank) return;
    setAuthorizing(true);
    setError('');
    try {
      const res = await api.authorizeEnableBanking(activeWorkspace.id, {
        name: connectionLabel.trim() || selectedBank.name,
        app_ref: selectedAppIdRef || undefined,
        app_id: appUuidInput.trim() || undefined,
        renew_connection_id: renewConnId || undefined,
        aspsp_name: selectedBank.name,
        country: selectedBank.country || country,
        psu_type: psuType,
        redirect_url: callbackUrl || recommendedCallback || `${window.location.origin}/api/v1/connections/enable-banking/callback`,
      });
      // Navigate browser to bank OAuth consent URL.
      window.location.assign(res.authorization_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to start OAuth authorization');
      setAuthorizing(false);
    }
  }

  async function handleSync(conn: Connection) {
    if (!activeWorkspace) return;
    setSyncingId(conn.id);
    setError('');
    try {
      const run = await api.triggerSync(activeWorkspace.id, conn.id);
      setBanner(`${conn.name}: +${run.transactions_added} added, ${run.transactions_updated} updated.`);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Sync failed');
    } finally {
      setSyncingId(null);
    }
  }

  async function openAuditLog(conn: Connection) {
    if (!activeWorkspace) return;
    setAuditConn(conn);
    const res = await api.listSyncRuns(activeWorkspace.id, conn.id);
    setSyncRuns(res.sync_runs || []);
  }

  async function handleMoveConnection() {
    if (!activeWorkspace || !moveConn || !moveTargetWs) return;
    setError('');
    try {
      await api.moveConnection(activeWorkspace.id, moveConn.id, moveTargetWs);
      setMoveConn(null);
      setBanner('Connection moved and re-encrypted with target workspace AAD.');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Move failed');
    }
  }

  async function handleDeleteConnection(conn: Connection) {
    if (!activeWorkspace) return;
    await api.deleteConnection(activeWorkspace.id, conn.id);
    await loadAll();
  }

  async function handleCreateFinTS(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !fintsBlz.trim() || !fintsUrl.trim() || !fintsUserId.trim()) return;
    setSavingFinTS(true);
    setError('');
    try {
      await api.createFinTSConnection(activeWorkspace.id, {
        name: fintsName.trim() || `FinTS ${fintsBlz.trim()}`,
        blz: fintsBlz.trim(),
        fints_url: fintsUrl.trim(),
        user_id: fintsUserId.trim(),
        customer_id: fintsCustomerId.trim() || undefined,
        account_iban: fintsIban.trim() || undefined,
        account_name: fintsName.trim() || undefined,
      });
      setFintsName('');
      setFintsUserId('');
      setFintsCustomerId('');
      setFintsIban('');
      setBanner('FinTS read-only connection saved (zero PIN stored).');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save FinTS connection');
    } finally {
      setSavingFinTS(false);
    }
  }

  async function handleStartFinTSSync(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !fintsSyncConn || !fintsPin) return;
    setFintsSyncing(true);
    setError('');
    try {
      const res = await api.syncFinTS(activeWorkspace.id, fintsSyncConn.id, fintsPin);
      if (res.challenge_required) {
        setFintsChallenge(res);
      } else {
        setBanner(
          `${fintsSyncConn.name}: +${res.transactions_added || 0} added, ${res.transactions_updated || 0} updated.`
        );
        setFintsSyncConn(null);
        setFintsPin('');
        setFintsChallenge(null);
        setFintsTan('');
        await loadAll();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'FinTS sync failed');
    } finally {
      setFintsSyncing(false);
    }
  }

  async function handleSubmitFinTSTAN(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !fintsSyncConn || !fintsChallenge?.dialog_id) return;
    setFintsSyncing(true);
    setError('');
    try {
      const res = await api.submitFinTSTAN(activeWorkspace.id, fintsSyncConn.id, {
        pin: fintsPin,
        dialog_id: fintsChallenge.dialog_id,
        order_ref: fintsChallenge.order_ref || '',
        tan: fintsTan.trim(),
      });
      setBanner(
        `${fintsSyncConn.name}: +${res.transactions_added || 0} added, ${res.transactions_updated || 0} updated.`
      );
      setFintsSyncConn(null);
      setFintsPin('');
      setFintsChallenge(null);
      setFintsTan('');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'FinTS TAN submission failed');
    } finally {
      setFintsSyncing(false);
    }
  }

  const filteredFinTSBanks = useMemo(() => {
    const q = fintsSearch.trim().toLowerCase();
    if (!q) return fintsBanks;
    return fintsBanks.filter(
      (b) =>
        b.name.toLowerCase().includes(q) ||
        b.blz.includes(q) ||
        b.bic.toLowerCase().includes(q)
    );
  }, [fintsBanks, fintsSearch]);

  const filteredBanks = useMemo(() => {
    const q = bankSearch.trim().toLowerCase();
    if (!q) return aspsps.slice(0, 60);
    return aspsps
      .filter((b) => b.name.toLowerCase().includes(q) || (b.bic || '').toLowerCase().includes(q))
      .slice(0, 60);
  }, [aspsps, bankSearch]);

  const activeBankGuide = useMemo(
    () => (selectedBank ? matchBankGuide(selectedBank.name) : undefined),
    [selectedBank]
  );

  const otherWorkspaces = workspaces.filter((w) => w.id !== activeWorkspace?.id);
  const effectiveCallback = callbackUrl || recommendedCallback || `${window.location.origin}/api/v1/connections/enable-banking/callback`;

  return (
    <div className="space-y-6">
      {banner && (
        <div className="flex items-center justify-between gap-2 rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-3 text-sm status-positive">
          <span className="inline-flex items-center gap-2">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            {banner}
          </span>
          <button type="button" onClick={() => setBanner('')} className="text-xs underline">
            {t.app.close}
          </button>
        </div>
      )}
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-3 text-sm status-critical">
          {error}
        </div>
      )}

      {/* Existing Connections */}
      <GlassPanel className="space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-bold">{t.settings.connections.activeConnections}</h2>
          <Button variant="ghost" size="sm" onClick={() => void loadAll()}>
            <RefreshCw className="h-3.5 w-3.5" />
          </Button>
        </div>

        {connections.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t.settings.connections.noConnections}</p>
        ) : (
          <div className="space-y-2.5">
            {connections.map((conn) => {
              const expDays = daysUntil(conn.consent_expires_at);
              const tone =
                conn.status === 'active'
                  ? expDays !== null && expDays <= 14
                    ? 'warning'
                    : 'positive'
                  : conn.status === 'expired' || conn.status === 'error'
                    ? 'critical'
                    : 'neutral';
              return (
                <div
                  key={conn.id}
                  className="rounded-md border border-border bg-muted/25 p-3.5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="space-y-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <Building2 className="h-4 w-4 text-primary shrink-0" />
                      <span className="font-semibold text-sm">{conn.name}</span>
                      <StatusPill tone={tone}>{conn.status}</StatusPill>
                      <StatusPill tone="neutral">{conn.provider}</StatusPill>
                    </div>
                    <div className="flex flex-wrap items-center gap-3 text-xs font-data text-muted-foreground">
                      <span>
                        {t.settings.connections.lastSync}:{' '}
                        {conn.last_sync_at ? formatDateTime(conn.last_sync_at, locale) : t.settings.connections.never}
                      </span>
                      {conn.consent_expires_at && (
                        <span>
                          {t.settings.connections.consentValidUntil}: {formatDate(conn.consent_expires_at, locale)}
                          {expDays !== null ? ` (${expDays}d)` : ''}
                        </span>
                      )}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {conn.provider === 'enable_banking' && (
                      <>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={syncingId === conn.id}
                          onClick={() => void handleSync(conn)}
                        >
                          <RefreshCw className={`h-3.5 w-3.5 ${syncingId === conn.id ? 'animate-spin' : ''}`} />
                          <span>{syncingId === conn.id ? t.settings.connections.syncing : t.settings.connections.syncNow}</span>
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            setRenewConnId(conn.id);
                            setConnectionLabel(conn.name);
                          }}
                        >
                          {t.settings.connections.renew}
                        </Button>
                      </>
                    )}
                    {conn.provider === 'fints' && (
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          setFintsSyncConn(conn);
                          setFintsPin('');
                          setFintsChallenge(null);
                          setFintsTan('');
                        }}
                      >
                        <KeyRound className="h-3.5 w-3.5" />
                        <span>{t.phase25.fintsSyncNow}</span>
                      </Button>
                    )}
                    {conn.provider === 'openbankpay' && (
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          document.getElementById('openbankpay-portal-sync')?.scrollIntoView({ behavior: 'smooth' });
                        }}
                      >
                        <RefreshCw className="h-3.5 w-3.5" />
                        <span>{t.phase25.obpSyncNow}</span>
                      </Button>
                    )}
                    <Button size="sm" variant="ghost" onClick={() => void openAuditLog(conn)} title={t.settings.connections.auditLog}>
                      <History className="h-3.5 w-3.5" />
                    </Button>
                    {otherWorkspaces.length > 0 && (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => {
                          setMoveConn(conn);
                          setMoveTargetWs(otherWorkspaces[0].id);
                        }}
                        title={t.settings.connections.moveWorkspace}
                      >
                        <ArrowRightLeft className="h-3.5 w-3.5" />
                      </Button>
                    )}
                    <Button size="sm" variant="ghost" onClick={() => void handleDeleteConnection(conn)} aria-label={t.app.delete}>
                      <Trash2 className="h-3.5 w-3.5 status-critical" />
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </GlassPanel>

      {/* 5-Step Visual Enable Banking Wizard */}
      <GlassPanel variant="featured" className="space-y-6">
        <div className="flex items-start justify-between gap-3 flex-wrap">
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-5 w-5 text-primary" />
              <h2 className="text-lg font-bold tracking-tight">{t.settings.connections.wizardTitle}</h2>
            </div>
            <p className="text-sm text-muted-foreground">{t.settings.connections.wizardSubtitle}</p>
          </div>
          {renewConnId && (
            <StatusPill tone="warning">
              <span>{t.settings.connections.renew}</span>
              <button type="button" onClick={() => setRenewConnId('')} className="ml-1 underline">
                ×
              </button>
            </StatusPill>
          )}
        </div>

        {/* Step 1: RSA Keypair & Self-Signed X.509 Cert OR Upload .pem */}
        <section className="space-y-3 border-t border-border pt-4">
          <div className="flex items-center justify-between flex-wrap gap-2">
            <h3 className="text-sm font-bold">{t.settings.connections.step1Title}</h3>
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" onClick={() => void handleGenerateKey()} disabled={generatingKey}>
                <KeyRound className="h-3.5 w-3.5" />
                <span>{generatingKey ? t.settings.connections.step1Generating : t.settings.connections.step1GenerateBtn}</span>
              </Button>
              <Button size="sm" variant="outline" onClick={() => setShowPemUpload((v) => !v)}>
                <Upload className="h-3.5 w-3.5" />
                <span>{t.settings.connections.step1UploadToggle}</span>
              </Button>
            </div>
          </div>

          {apps.length > 0 && (
            <div className="space-y-1.5">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.settings.connections.step1SavedApps}
              </label>
              <div className="flex flex-wrap items-center gap-2">
                <Select
                  value={selectedAppIdRef}
                  onChange={(e) => setSelectedAppIdRef(e.target.value)}
                  className="min-w-[260px]"
                >
                  {apps.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name} {a.app_id ? `(${a.app_id.slice(0, 8)}…)` : '(App ID pending)'}
                    </option>
                  ))}
                </Select>
                {selectedApp && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={async () => {
                      if (!activeWorkspace) return;
                      await api.deleteEnableBankingApp(activeWorkspace.id, selectedApp.id);
                      setGeneratedCert('');
                      await loadAll();
                    }}
                  >
                    <Trash2 className="h-3.5 w-3.5 status-critical" />
                  </Button>
                )}
              </div>
            </div>
          )}

          {showPemUpload && (
            <form onSubmit={handleSaveUploadedPem} className="rounded-md border border-border bg-muted/25 p-4 space-y-3">
              <div className="grid gap-3 sm:grid-cols-2">
                <Input
                  placeholder="App Label"
                  value={uploadName}
                  onChange={(e) => setUploadName(e.target.value)}
                />
                <Input
                  placeholder={t.settings.connections.step3AppIdLabel}
                  value={uploadAppUuid}
                  onChange={(e) => setUploadAppUuid(e.target.value)}
                  className="font-data"
                />
              </div>
              <div className="space-y-1">
                <div className="flex items-center justify-between">
                  <label className="text-xs text-muted-foreground">{t.settings.connections.step5ManualPemLabel}</label>
                  <label className="text-xs text-primary underline cursor-pointer">
                    Load .pem file
                    <input
                      type="file"
                      accept=".pem,.key"
                      className="hidden"
                      onChange={async (e) => {
                        const file = e.target.files?.[0];
                        if (file) setUploadPem(await file.text());
                      }}
                    />
                  </label>
                </div>
                <Textarea
                  rows={4}
                  required
                  value={uploadPem}
                  onChange={(e) => setUploadPem(e.target.value)}
                  placeholder="-----BEGIN PRIVATE KEY-----"
                  className="font-data text-xs"
                />
              </div>
              <Button type="submit" size="sm">
                {t.settings.connections.step5SavePemBtn}
              </Button>
            </form>
          )}

          {/* Callback URL + Generated X.509 Cert with 1-Click Copy */}
          <div className="space-y-3">
            <div className="space-y-1">
              <div className="flex items-center justify-between">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t.settings.connections.step1CallbackLabel}
                </label>
                <Button size="sm" variant="ghost" onClick={() => void copyText('cb', effectiveCallback)}>
                  {copiedField === 'cb' ? <Check className="h-3.5 w-3.5 status-positive" /> : <Copy className="h-3.5 w-3.5" />}
                  <span>{copiedField === 'cb' ? t.app.copied : t.app.copy}</span>
                </Button>
              </div>
              <Input
                value={effectiveCallback}
                onChange={(e) => setCallbackUrl(e.target.value)}
                className="font-data text-xs"
              />
            </div>

            {generatedCert && (
              <div className="space-y-1">
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    {t.settings.connections.step1CertLabel}
                  </label>
                  <div className="flex items-center gap-1.5">
                    <Button size="sm" variant="outline" onClick={() => downloadCertPem(generatedCert)}>
                      <Download className="h-3.5 w-3.5" />
                      <span>.crt</span>
                    </Button>
                    <Button size="sm" variant="secondary" onClick={() => void copyText('cert', generatedCert)}>
                      {copiedField === 'cert' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                      <span>{copiedField === 'cert' ? t.app.copied : t.app.copy}</span>
                    </Button>
                  </div>
                </div>
                <Textarea readOnly rows={5} value={generatedCert} className="font-data text-[11px]" />
              </div>
            )}
          </div>
        </section>

        {/* Step 2: Guided Personal / Restricted Mode Notice */}
        <section className="space-y-2 border-t border-border pt-4">
          <h3 className="text-sm font-bold">{t.settings.connections.step2Title}</h3>
          <div className="rounded-md border border-primary/35 bg-primary/10 p-3.5 flex items-start gap-3 text-sm">
            <Info className="h-4 w-4 text-primary shrink-0 mt-0.5" />
            <div className="space-y-2">
              <p className="leading-relaxed">{t.settings.connections.step2Guide}</p>
              <ol className="list-decimal pl-5 text-xs text-muted-foreground space-y-1">
                {t.settings.connections.step2Checklist.map((item, idx) => (
                  <li key={idx}>{item}</li>
                ))}
              </ol>
              <a
                href="https://enablebanking.com/cp/"
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline"
              >
                <span>enablebanking.com/cp/</span>
                <ExternalLink className="h-3.5 w-3.5" />
              </a>
            </div>
          </div>
        </section>

        {/* Step 3: Save & Reuse Application ID */}
        <section className="space-y-2 border-t border-border pt-4">
          <h3 className="text-sm font-bold">{t.settings.connections.step3Title}</h3>
          <div className="flex flex-col sm:flex-row gap-2">
            <Input
              value={appUuidInput}
              onChange={(e) => setAppUuidInput(e.target.value)}
              placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
              className="font-data"
            />
            <Button
              variant="secondary"
              disabled={!selectedAppIdRef || !appUuidInput.trim() || savingAppUuid}
              onClick={() => void handleSaveAppUuid()}
              className="shrink-0"
            >
              {savingAppUuid ? t.app.loading : t.settings.connections.step3SaveApp}
            </Button>
          </div>
        </section>

        {/* Step 4: Searchable Live Bank Picker + DE/EU Bank Guides */}
        <section className="space-y-4 border-t border-border pt-4">
          <h3 className="text-sm font-bold">{t.settings.connections.step4Title}</h3>

          <div className="grid gap-3 sm:grid-cols-4">
            <Select value={country} onChange={(e) => setCountry(e.target.value)} aria-label={t.settings.connections.step4Country}>
              {COUNTRIES.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>

            <Button variant="outline" onClick={() => void handleLoadBanks()} disabled={loadingBanks || !selectedAppIdRef}>
              <RefreshCw className={`h-3.5 w-3.5 ${loadingBanks ? 'animate-spin' : ''}`} />
              <span>{loadingBanks ? t.app.loading : t.settings.connections.step4LoadBanks}</span>
            </Button>

            <div className="relative sm:col-span-2">
              <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                value={bankSearch}
                onChange={(e) => setBankSearch(e.target.value)}
                placeholder={t.settings.connections.step4SearchBanks}
                className="pl-9"
              />
            </div>
          </div>

          {aspsps.length > 0 && (
            <div className="max-h-56 overflow-y-auto rounded-md border border-border divide-y divide-border/60">
              {filteredBanks.map((bank) => {
                const isSel = selectedBank?.name === bank.name && selectedBank?.country === bank.country;
                return (
                  <button
                    key={`${bank.country}-${bank.name}-${bank.bic || ''}`}
                    type="button"
                    onClick={() => {
                      setSelectedBank(bank);
                      if (!renewConnId) setConnectionLabel(bank.name);
                      const guide = matchBankGuide(bank.name);
                      if (guide) setExpandedGuideId(guide.id);
                    }}
                    className={`w-full px-3.5 py-2.5 text-left text-sm flex items-center justify-between gap-2 transition-colors ${
                      isSel ? 'bg-primary/15 text-primary font-semibold' : 'hover:bg-muted/40'
                    }`}
                  >
                    <span className="truncate">{bank.name}</span>
                    <span className="font-data text-xs text-muted-foreground shrink-0">
                      {bank.bic || bank.country}
                    </span>
                  </button>
                );
              })}
            </div>
          )}

          {/* Contextual Bank Guide when a known bank is selected */}
          {activeBankGuide && (
            <div className="rounded-md border border-status-info/40 bg-status-info/10 p-3.5 space-y-1.5 text-sm">
              <div className="flex items-center gap-2 font-bold status-info">
                <BookOpen className="h-4 w-4" />
                <span>{activeBankGuide.displayName}</span>
              </div>
              <p className="font-medium">{activeBankGuide[locale].summary}</p>
              <ul className="list-disc pl-5 text-xs text-muted-foreground space-y-1">
                {activeBankGuide[locale].tips.map((tip, i) => (
                  <li key={i}>{tip}</li>
                ))}
              </ul>
            </div>
          )}

          {/* Built-in DE/EU Bank SCA Reference Guides */}
          <div className="space-y-2">
            <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground flex items-center gap-1.5">
              <BookOpen className="h-3.5 w-3.5" />
              <span>{t.settings.connections.step4BankGuidesTitle}</span>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {BANK_GUIDES.map((g) => (
                <button
                  key={g.id}
                  type="button"
                  onClick={() => setExpandedGuideId((prev) => (prev === g.id ? null : g.id))}
                  className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                    expandedGuideId === g.id
                      ? 'border-primary bg-primary/15 text-primary'
                      : 'border-border bg-card text-muted-foreground hover:text-foreground'
                  }`}
                >
                  {g.displayName}
                </button>
              ))}
            </div>
            {expandedGuideId && (
              <div className="rounded-md border border-border bg-muted/30 p-3.5 text-xs space-y-1.5">
                {(() => {
                  const g = BANK_GUIDES.find((x) => x.id === expandedGuideId);
                  if (!g) return null;
                  return (
                    <>
                      <div className="font-semibold text-sm text-foreground">{g.displayName}</div>
                      <p className="text-foreground/90">{g[locale].summary}</p>
                      <ul className="list-disc pl-5 text-muted-foreground space-y-1">
                        {g[locale].tips.map((tip, idx) => (
                          <li key={idx}>{tip}</li>
                        ))}
                      </ul>
                    </>
                  );
                })()}
              </div>
            )}
          </div>
        </section>

        {/* Step 5: PSU Type + 1-Click OAuth Launch */}
        <section className="space-y-3 border-t border-border pt-4">
          <h3 className="text-sm font-bold">{t.settings.connections.step5Title}</h3>
          <div className="grid gap-3 sm:grid-cols-3 items-end">
            <div className="space-y-1">
              <div className="flex items-center gap-1.5">
                <label className="text-xs text-muted-foreground">{t.settings.connections.step4PsuType}</label>
                <InfoTip title={t.phase25.tips.psuTypeTitle} text={t.phase25.tips.psuType} />
              </div>
              <Select
                value={psuType}
                onChange={(e) => setPsuType(e.target.value as 'personal' | 'business')}
                className="w-full"
              >
                <option value="personal">{t.settings.connections.step4PsuPersonal}</option>
                <option value="business">{t.settings.connections.step4PsuBusiness}</option>
              </Select>
            </div>
            <div className="space-y-1">
              <label className="text-xs text-muted-foreground">{t.settings.connections.step4ConnectionName}</label>
              <Input
                value={connectionLabel}
                onChange={(e) => setConnectionLabel(e.target.value)}
                placeholder={selectedBank?.name || 'My Bank'}
              />
            </div>
            <Button
              shine
              disabled={!selectedBank || !selectedAppIdRef || !appUuidInput.trim() || authorizing}
              onClick={() => void handleAuthorizeBank()}
            >
              <ExternalLink className="h-4 w-4" />
              <span>
                {authorizing
                  ? t.app.loading
                  : renewConnId
                    ? t.settings.connections.step5RenewBtn
                    : t.settings.connections.step5ConnectBtn}
              </span>
            </Button>
          </div>
        </section>
      </GlassPanel>

      {/* FinTS 3.0 / HBCI Read-Only German Banks */}
      <GlassPanel className="space-y-5">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <Building2 className="h-5 w-5 text-primary" />
            <h2 className="text-base font-bold tracking-tight">{t.phase25.fintsTitle}</h2>
            <InfoTip title={t.phase25.tips.fintsPinTitle} text={t.phase25.tips.fintsPin} />
          </div>
          <p className="text-xs text-muted-foreground">{t.phase25.fintsSubtitle}</p>
        </div>

        {/* Curated German Bank Directory */}
        <div className="space-y-2">
          <div className="relative max-w-sm">
            <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
            <Input
              value={fintsSearch}
              onChange={(e) => setFintsSearch(e.target.value)}
              placeholder="Search BLZ, BIC, or German bank (ING, DKB, Sparkasse, VR)…"
              className="pl-9"
            />
          </div>
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3 max-h-48 overflow-y-auto pr-1">
            {filteredFinTSBanks.map((bank) => (
              <button
                key={`${bank.blz}-${bank.fints_url}`}
                type="button"
                onClick={() => {
                  setFintsName(bank.name);
                  setFintsBlz(bank.blz);
                  setFintsUrl(bank.fints_url);
                }}
                className={`rounded-md border p-2.5 text-left text-xs transition-colors ${
                  fintsBlz === bank.blz
                    ? 'border-primary bg-primary/15 text-primary'
                    : 'border-border bg-muted/25 hover:bg-muted/50'
                }`}
              >
                <div className="font-semibold truncate">{bank.name}</div>
                <div className="font-data text-[11px] text-muted-foreground">
                  BLZ {bank.blz} • {bank.sca_method}
                </div>
              </button>
            ))}
          </div>
        </div>

        {/* Save FinTS Connection (NO PIN) */}
        <form onSubmit={handleCreateFinTS} className="grid gap-3 sm:grid-cols-3 border-t border-border pt-4">
          <Input
            placeholder="Connection name (e.g. DKB Giro)"
            value={fintsName}
            onChange={(e) => setFintsName(e.target.value)}
            required
          />
          <Input
            placeholder="BLZ (8 digits)"
            value={fintsBlz}
            onChange={(e) => setFintsBlz(e.target.value)}
            className="font-data"
            required
          />
          <Input
            placeholder="FinTS 3.0 Endpoint URL"
            value={fintsUrl}
            onChange={(e) => setFintsUrl(e.target.value)}
            className="font-data text-xs"
            required
          />
          <Input
            placeholder="Online Banking Login / User ID"
            value={fintsUserId}
            onChange={(e) => setFintsUserId(e.target.value)}
            required
          />
          <Input
            placeholder="Customer ID (optional)"
            value={fintsCustomerId}
            onChange={(e) => setFintsCustomerId(e.target.value)}
          />
          <Input
            placeholder="Account IBAN (optional)"
            value={fintsIban}
            onChange={(e) => setFintsIban(e.target.value.toUpperCase())}
            className="font-data"
          />
          <div className="sm:col-span-3">
            <Button type="submit" disabled={savingFinTS}>
              <ShieldCheck className="h-4 w-4" />
              <span>{savingFinTS ? t.app.loading : t.phase25.fintsSaveConn}</span>
            </Button>
          </div>
        </form>
      </GlassPanel>

      {/* Amazon Visa (Openbank Pay) — Experimental Portal Sync */}
      <OpenbankPayCard id="openbankpay-portal-sync" onSynced={() => void loadAll()} />

      {/* Interactive FinTS Ephemeral PIN & TAN Modal */}
      <Modal
        open={!!fintsSyncConn}
        title={`${t.phase25.fintsSyncNow}: ${fintsSyncConn?.name || ''}`}
        onClose={() => {
          setFintsSyncConn(null);
          setFintsPin('');
          setFintsChallenge(null);
          setFintsTan('');
        }}
      >
        {!fintsChallenge ? (
          <form onSubmit={handleStartFinTSSync} className="space-y-4">
            <p className="text-xs text-muted-foreground">{t.phase25.tips.fintsPin}</p>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.phase25.fintsPinPrompt}
              </label>
              <Input
                type="password"
                autoComplete="off"
                value={fintsPin}
                onChange={(e) => setFintsPin(e.target.value)}
                required
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => setFintsSyncConn(null)}>
                {t.app.cancel}
              </Button>
              <Button type="submit" disabled={fintsSyncing || !fintsPin}>
                {fintsSyncing ? t.app.loading : t.settings.connections.syncNow}
              </Button>
            </div>
          </form>
        ) : (
          <form onSubmit={handleSubmitFinTSTAN} className="space-y-4">
            <div className="rounded-md border border-status-info/40 bg-status-info/10 p-3 text-sm">
              <div className="font-semibold status-info mb-1">{t.phase25.fintsTanPrompt}</div>
              <p className="text-xs text-foreground">
                {fintsChallenge.challenge_text || 'Please approve the decoupled pushTAN in your banking app, then click Confirm.'}
              </p>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                TAN (leave empty for decoupled pushTAN approval)
              </label>
              <Input
                value={fintsTan}
                onChange={(e) => setFintsTan(e.target.value)}
                placeholder="Optional 6-digit TAN"
                className="font-data"
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  setFintsChallenge(null);
                  setFintsSyncConn(null);
                  setFintsPin('');
                }}
              >
                {t.app.cancel}
              </Button>
              <Button type="submit" disabled={fintsSyncing}>
                {fintsSyncing ? t.app.loading : t.phase25.fintsSubmitTan}
              </Button>
            </div>
          </form>
        )}
      </Modal>

      {/* Sync Audit Log Modal */}
      <Modal
        open={!!auditConn}
        title={`${t.settings.connections.auditLog}: ${auditConn?.name || ''}`}
        onClose={() => setAuditConn(null)}
        maxWidth="max-w-2xl"
      >
        {syncRuns.length === 0 ? (
          <p className="text-sm text-muted-foreground">No sync runs recorded yet.</p>
        ) : (
          <div className="space-y-2">
            {syncRuns.map((r) => (
              <div key={r.id} className="rounded-md border border-border bg-muted/25 p-3 text-xs space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <StatusPill tone={r.status === 'success' ? 'positive' : r.status === 'error' ? 'critical' : 'warning'}>
                    {r.status}
                  </StatusPill>
                  <span className="font-data text-muted-foreground">{formatDateTime(r.started_at, locale)}</span>
                </div>
                <div className="font-data">
                  +{r.transactions_added} added • {r.transactions_updated} updated
                </div>
                {r.error_message && <div className="status-critical">{r.error_message}</div>}
              </div>
            ))}
          </div>
        )}
      </Modal>

      {/* Move Connection Modal */}
      <Modal
        open={!!moveConn}
        title={`${t.settings.connections.moveWorkspace}: ${moveConn?.name || ''}`}
        onClose={() => setMoveConn(null)}
      >
        <div className="space-y-4">
          <p className="text-sm text-muted-foreground">{t.settings.workspaces.moveDesc}</p>
          <Select value={moveTargetWs} onChange={(e) => setMoveTargetWs(e.target.value)} className="w-full">
            {otherWorkspaces.map((w) => (
              <option key={w.id} value={w.id}>
                {w.name} ({t.workspaceKinds[w.kind] || w.kind})
              </option>
            ))}
          </Select>
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setMoveConn(null)}>
              {t.app.cancel}
            </Button>
            <Button onClick={() => void handleMoveConnection()}>{t.settings.workspaces.moveButton}</Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}

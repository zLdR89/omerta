import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Code2,
  Copy,
  CreditCard,
  ExternalLink,
  KeyRound,
  RefreshCw,
  ShieldCheck,
  Trash2,
  Upload,
} from 'lucide-react';
import {
  api,
  type OpenbankPayImportResponse,
  type OpenbankPaySidecarSyncResponse,
  type OpenbankPayStatusResponse,
} from '../lib/api';
import { OPENBANKPAY_CAPTURE_SNIPPET, OPENBANKPAY_PORTAL_URL } from '../lib/openbankpay';
import { useAccess } from '../lib/access';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatMinor } from '../lib/money';
import { Button, GlassPanel, Input, StatusPill, Textarea } from './ui';

interface OpenbankPayCardProps {
  id?: string;
  onSynced?: (res: OpenbankPayImportResponse | OpenbankPaySidecarSyncResponse) => void;
}

export function OpenbankPayCard({ id, onSynced }: OpenbankPayCardProps) {
  const { activeWorkspace } = useAuth();
  // Editors start a sync; credentials and imports belong to owners.
  const { manage } = useAccess();
  const { locale, t } = useI18n();
  const obp = t.phase25;

  // Automated sidecar status & form state
  const [status, setStatus] = useState<OpenbankPayStatusResponse | null>(null);
  const [email, setEmail] = useState('');
  const [passcode, setPasscode] = useState('');
  const [saveCreds, setSaveCreds] = useState(true);
  const [challengeId, setChallengeId] = useState('');
  const [challengeText, setChallengeText] = useState('');
  const [smsCode, setSmsCode] = useState('');
  const [autoBusy, setAutoBusy] = useState(false);

  // Manual JSON capture fallback state
  const [manualOpen, setManualOpen] = useState(false);
  const [jsonText, setJsonText] = useState('');
  const [accountName, setAccountName] = useState('');
  const [cardLast4, setCardLast4] = useState('');
  const [showSnippet, setShowSnippet] = useState(false);
  const [copied, setCopied] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<OpenbankPayImportResponse | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  const loadStatus = useCallback(async () => {
    if (!activeWorkspace) return;
    try {
      const s = await api.getOpenbankPayStatus(activeWorkspace.id);
      setStatus(s);
      if (s.card_last4) setCardLast4((prev) => prev || s.card_last4 || '');
      if (s.account_name) setAccountName((prev) => prev || s.account_name || '');
    } catch {
      setStatus(null);
    }
  }, [activeWorkspace]);

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  function normalizeSidecarSummary(res: OpenbankPaySidecarSyncResponse): OpenbankPayImportResponse {
    return {
      connection_id: res.connection_id,
      account_name: res.account_name || 'Amazon Visa',
      card_last4: res.card_last4,
      accounts_imported: res.accounts_imported ?? 1,
      transactions_added: res.transactions_added ?? 0,
      transactions_updated: res.transactions_updated ?? 0,
      booked_count: res.booked_count ?? 0,
      pending_count: res.pending_count ?? 0,
      balance_found: !!res.balance_found,
      balance_minor: res.balance_minor ?? 0,
      currency: res.currency || 'EUR',
      credit_limit_minor: res.credit_limit_minor,
      available_amount_minor: res.available_amount_minor,
    };
  }

  async function handleAutomatedSync(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace) return;
    setAutoBusy(true);
    setError('');
    setResult(null);
    setChallengeId('');
    try {
      const res = await api.syncOpenbankPay(activeWorkspace.id, {
        email: email.trim() || undefined,
        passcode: passcode.trim() || undefined,
        save_credentials: manage && saveCreds,
        card_last4: cardLast4.trim() || undefined,
        account_name: accountName.trim() || undefined,
      });
      if (res.challenge_required && res.challenge_id) {
        setChallengeId(res.challenge_id);
        setChallengeText(res.challenge_text || '');
        setSmsCode('');
      } else {
        const summary = normalizeSidecarSummary(res);
        setResult(summary);
        setPasscode('');
        onSynced?.(res);
      }
      await loadStatus();
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Automated sync failed';
      setError(msg.includes('portal_schema_changed') ? obp.obpSchemaError : msg);
    } finally {
      setAutoBusy(false);
    }
  }

  async function handleSubmit2FA(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !challengeId || !smsCode.trim()) return;
    setAutoBusy(true);
    setError('');
    try {
      const res = await api.submitOpenbankPay2FA(activeWorkspace.id, {
        challenge_id: challengeId,
        code: smsCode.trim(),
        card_last4: cardLast4.trim() || undefined,
        account_name: accountName.trim() || undefined,
      });
      setChallengeId('');
      setSmsCode('');
      setPasscode('');
      const summary = normalizeSidecarSummary(res);
      setResult(summary);
      onSynced?.(res);
      await loadStatus();
    } catch (err) {
      const msg = err instanceof Error ? err.message : '2FA submission failed';
      setError(msg.includes('portal_schema_changed') ? obp.obpSchemaError : msg);
    } finally {
      setAutoBusy(false);
    }
  }

  async function handleDisableAutoSync() {
    if (!activeWorkspace) return;
    setAutoBusy(true);
    setError('');
    try {
      await api.configureOpenbankPay(activeWorkspace.id, { auto_sync_enabled: false });
      setEmail('');
      setPasscode('');
      await loadStatus();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to disable auto-sync');
    } finally {
      setAutoBusy(false);
    }
  }

  async function copySnippet() {
    try {
      await navigator.clipboard.writeText(OPENBANKPAY_CAPTURE_SNIPPET);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setShowSnippet(true);
    }
  }

  async function submitJson(raw: string) {
    if (!activeWorkspace) return;
    const trimmed = raw.trim();
    if (!trimmed) return;
    setBusy(true);
    setError('');
    setResult(null);
    try {
      const res = await api.importOpenbankPayJSON(activeWorkspace.id, trimmed, {
        account_name: accountName.trim() || undefined,
        card_last4: cardLast4.trim() || undefined,
        currency: activeWorkspace.default_currency || 'EUR',
      });
      setResult(res);
      setJsonText('');
      onSynced?.(res);
      await loadStatus();
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Openbank Pay sync failed';
      setError(msg.includes('portal_schema_changed') ? obp.obpSchemaError : msg);
    } finally {
      setBusy(false);
    }
  }

  async function handleFile(file: File | undefined) {
    if (!file) return;
    const text = await file.text();
    setJsonText(text);
    await submitJson(text);
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    void submitJson(jsonText);
  }

  const sidecarEnabled = !!status?.portal_sync_enabled;
  const showManualSection = manage && (!sidecarEnabled || manualOpen);

  return (
    <GlassPanel id={id} className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex items-start gap-2.5">
          <CreditCard className="h-5 w-5 text-primary shrink-0 mt-0.5" />
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-base font-bold">{obp.obpTitle}</h2>
              <StatusPill tone="warning">{obp.obpBadge}</StatusPill>
              <StatusPill tone="positive">
                <ShieldCheck className="h-3 w-3" />
                <span>Read-Only</span>
              </StatusPill>
              {status?.auto_sync_enabled && status?.has_credentials && (
                <StatusPill tone="positive">{obp.obpAutoActiveBadge}</StatusPill>
              )}
            </div>
            <p className="mt-1 text-xs text-muted-foreground">{obp.obpSubtitle}</p>
          </div>
        </div>
      </div>

      {result && (
        <div className="rounded-md border border-status-positive/40 bg-status-positive/10 p-3.5 space-y-2 text-xs">
          <div className="flex items-center gap-2 font-semibold status-positive text-sm">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>
              {result.account_name}: +{result.transactions_added} added · {result.transactions_updated} updated
            </span>
          </div>
          <div className="flex flex-wrap gap-x-4 gap-y-1 font-data text-foreground">
            {result.balance_found && (
              <span>
                {obp.obpBalance}: {formatMinor(result.balance_minor, result.currency, locale)}
              </span>
            )}
            {result.credit_limit_minor !== undefined && (
              <span>
                {obp.obpLimit}: {formatMinor(result.credit_limit_minor, result.currency, locale)}
              </span>
            )}
            {result.available_amount_minor !== undefined && (
              <span>
                {obp.obpAvailable}: {formatMinor(result.available_amount_minor, result.currency, locale)}
              </span>
            )}
            {result.pending_count > 0 && (
              <span>
                {obp.obpPending}: {result.pending_count}
              </span>
            )}
          </div>
        </div>
      )}

      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-3.5 py-2.5 text-xs status-critical">
          {error}
        </div>
      )}

      {/* Optional Automated Portal-Sync Sidecar (only active when OMERTA_PORTAL_SYNC_URL is configured) */}
      {sidecarEnabled ? (
        <div className="rounded-md border border-primary/30 bg-primary/5 p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-semibold flex items-center gap-2">
                <KeyRound className="h-4 w-4 text-primary" />
                <span>{obp.obpAutoTitle}</span>
                <StatusPill tone={status?.sidecar_healthy ? 'positive' : 'critical'}>
                  {status?.sidecar_healthy ? 'online' : 'offline'}
                </StatusPill>
              </div>
              <p className="mt-0.5 text-xs text-muted-foreground">{obp.obpAutoSubtitle}</p>
            </div>
            {manage && status?.has_credentials && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={autoBusy}
                onClick={() => void handleDisableAutoSync()}
              >
                <Trash2 className="h-3.5 w-3.5 status-critical" />
                <span className="status-critical">{obp.obpDisableAuto}</span>
              </Button>
            )}
          </div>

          {!challengeId ? (
            <form onSubmit={handleAutomatedSync} className="space-y-3">
              {manage && <div className="grid gap-2.5 sm:grid-cols-2">
                <Input
                  type="email"
                  placeholder={status?.has_credentials ? `${obp.obpEmailLabel} (saved)` : obp.obpEmailLabel}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  required={!status?.has_credentials}
                />
                <Input
                  type="password"
                  inputMode="numeric"
                  autoComplete="off"
                  placeholder={status?.has_credentials ? `${obp.obpPasscodeLabel} (saved)` : obp.obpPasscodeLabel}
                  value={passcode}
                  onChange={(e) => setPasscode(e.target.value)}
                  required={!status?.has_credentials}
                />
              </div>}

              {manage && <label className="flex items-center gap-2 text-xs text-muted-foreground cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={saveCreds}
                  onChange={(e) => setSaveCreds(e.target.checked)}
                  className="rounded border-border"
                />
                <span>{obp.obpSaveCredentials}</span>
              </label>}

              <div className="flex flex-wrap items-center gap-2">
                <Button type="submit" disabled={autoBusy || !status?.sidecar_healthy}>
                  <RefreshCw className={`h-3.5 w-3.5 ${autoBusy ? 'animate-spin' : ''}`} />
                  <span>{autoBusy ? obp.obpSyncing : obp.obpRunAutoSync}</span>
                </Button>
              </div>
            </form>
          ) : (
            <form onSubmit={handleSubmit2FA} className="space-y-3">
              <div className="rounded-md border border-status-info/40 bg-status-info/10 p-3 text-xs">
                <div className="font-semibold status-info mb-1">{obp.obpSmsTitle}</div>
                <p className="text-foreground">{challengeText}</p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Input
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  placeholder={obp.obpSmsPlaceholder}
                  value={smsCode}
                  onChange={(e) => setSmsCode(e.target.value)}
                  className="font-data max-w-xs"
                  required
                />
                <Button type="submit" disabled={autoBusy || !smsCode.trim()}>
                  {autoBusy ? obp.obpSyncing : obp.obpSmsSubmit}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    setChallengeId('');
                    setSmsCode('');
                  }}
                >
                  {t.app.cancel}
                </Button>
              </div>
            </form>
          )}
        </div>
      ) : (
        status && (
          <p className="text-xs text-muted-foreground rounded-md border border-border bg-muted/20 px-3 py-2">
            {obp.obpAutoDisabledHint}
          </p>
        )
      )}

      {/* Manual Browser Capture Fallback (expanded when sidecar disabled, collapsible when enabled) */}
      {manage && sidecarEnabled && (
        <button
          type="button"
          onClick={() => setManualOpen((v) => !v)}
          className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground hover:text-foreground transition-colors"
        >
          {manualOpen ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
          <span>{obp.obpManualFallback}</span>
        </button>
      )}

      {showManualSection && (
        <div className="space-y-4">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="rounded-md border border-border bg-muted/20 p-3.5 space-y-2.5">
              <div className="text-xs font-semibold">{obp.obpStep1Title}</div>
              <p className="text-xs text-muted-foreground">{obp.obpStep1Hint}</p>
              <a
                href={OPENBANKPAY_PORTAL_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-3 py-1.5 text-xs font-medium hover:border-primary/60 transition-colors"
              >
                <ExternalLink className="h-3.5 w-3.5 text-primary" />
                <span>{obp.obpOpenPortal}</span>
              </a>
            </div>

            <div className="rounded-md border border-border bg-muted/20 p-3.5 space-y-2.5">
              <div className="text-xs font-semibold">{obp.obpStep2Title}</div>
              <p className="text-xs text-muted-foreground">{obp.obpStep2Hint}</p>
              <div className="flex flex-wrap items-center gap-2">
                <Button type="button" size="sm" variant="secondary" onClick={() => void copySnippet()}>
                  {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  <span>{copied ? t.app.copied : obp.obpCopySnippet}</span>
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => setShowSnippet((v) => !v)}
                >
                  <Code2 className="h-3.5 w-3.5" />
                  <span>{showSnippet ? obp.obpHideSnippet : obp.obpShowSnippet}</span>
                </Button>
              </div>
            </div>
          </div>

          {showSnippet && (
            <pre className="max-h-48 overflow-auto rounded-md border border-border bg-muted/40 p-3 text-[11px] font-data text-muted-foreground whitespace-pre-wrap break-all">
              {OPENBANKPAY_CAPTURE_SNIPPET}
            </pre>
          )}

          <form onSubmit={handleSubmit} className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs font-semibold">{obp.obpStep3Title}</span>
              <div className="flex items-center gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => fileRef.current?.click()}
                >
                  <Upload className="h-3.5 w-3.5" />
                  <span>{obp.obpUploadFile}</span>
                </Button>
                <input
                  ref={fileRef}
                  type="file"
                  accept=".json,application/json"
                  className="hidden"
                  onChange={(e) => {
                    void handleFile(e.target.files?.[0]);
                    e.target.value = '';
                  }}
                />
              </div>
            </div>

            <Textarea
              rows={4}
              value={jsonText}
              onChange={(e) => setJsonText(e.target.value)}
              placeholder={obp.obpJsonPlaceholder}
              className="font-data text-xs"
            />

            <div className="grid gap-2.5 sm:grid-cols-3 items-center">
              <Input
                placeholder={t.importMerge.accountNameOptional}
                value={accountName}
                onChange={(e) => setAccountName(e.target.value)}
              />
              <Input
                placeholder={obp.obpCardLast4}
                maxLength={4}
                value={cardLast4}
                onChange={(e) => setCardLast4(e.target.value.replace(/\D/g, '').slice(0, 4))}
                className="font-data"
              />
              <Button type="submit" disabled={busy || !jsonText.trim()}>
                {busy ? obp.obpSyncing : obp.obpSyncButton}
              </Button>
            </div>
          </form>
        </div>
      )}
    </GlassPanel>
  );
}

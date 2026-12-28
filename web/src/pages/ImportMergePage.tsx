import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ArrowRight,
  CheckCircle2,
  FileSpreadsheet,
  GitMerge,
  Upload,
} from 'lucide-react';
import {
  api,
  type Account,
  type AccountMergeResult,
  type AccountMergeSuggestion,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatMinor } from '../lib/money';
import { formatAccountLabel } from '../lib/formatters';
import { OpenbankPayCard } from '../components/OpenbankPayCard';
import {
  Button,
  GlassPanel,
  InfoTip,
  Input,
  Modal,
  Select,
  StatusPill,
} from '../components/ui';

export function ImportMergePage() {
  const { activeWorkspace } = useAuth();
  const { locale, t } = useI18n();

  const [accounts, setAccounts] = useState<Account[]>([]);
  const [suggestions, setSuggestions] = useState<AccountMergeSuggestion[]>([]);
  const [busyImport, setBusyImport] = useState<'xlsx' | 'csv' | null>(null);
  const [xlsxPreview, setXlsxPreview] = useState<{ file: File; added: number; known: number; categories: number } | null>(null);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  // CSV options
  const [csvAccountName, setCsvAccountName] = useState('');
  const [csvIBAN, setCsvIBAN] = useState('');
  const [csvCurrency, setCsvCurrency] = useState('EUR');

  // Manual merge state
  const [sourceId, setSourceId] = useState('');
  const [targetId, setTargetId] = useState('');
  const [previewResult, setPreviewResult] = useState<AccountMergeResult | null>(null);
  const [merging, setMerging] = useState(false);

  const xlsxInputRef = useRef<HTMLInputElement>(null);
  const csvInputRef = useRef<HTMLInputElement>(null);

  const loadData = useCallback(async () => {
    if (!activeWorkspace) return;
    const [aRes, sRes] = await Promise.all([
      api.listAccounts(activeWorkspace.id),
      api.listMergeSuggestions(activeWorkspace.id),
    ]);
    setAccounts(aRes.accounts || []);
    setSuggestions(sRes.suggestions || []);
  }, [activeWorkspace]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  // Nothing is imported before the person has seen what is new and what exists already.
  async function previewXLSX(file: File | undefined) {
    if (!file || !activeWorkspace) return;
    setError('');
    setMessage('');
    setBusyImport('xlsx');
    try {
      const p = await api.importFinanzguruXLSX(activeWorkspace.id, file, activeWorkspace.default_currency, true);
      setXlsxPreview({
        file,
        added: p.transactions_added,
        known: p.transactions_updated,
        categories: p.categories_added ?? 0,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'XLSX import failed');
    } finally {
      setBusyImport(null);
    }
  }

  async function handleXLSXUpload(file: File | undefined) {
    if (!file || !activeWorkspace) return;
    setXlsxPreview(null);
    setError('');
    setMessage('');
    setBusyImport('xlsx');
    try {
      const res = await api.importFinanzguruXLSX(activeWorkspace.id, file, activeWorkspace.default_currency);
      setMessage(
        `${t.importMerge.importSuccess}: ${res.accounts_imported} accounts, +${res.transactions_added} added, ${res.transactions_updated} updated.`
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'XLSX import failed');
    } finally {
      setBusyImport(null);
    }
  }

  async function handleCSVUpload(file: File | undefined) {
    if (!file || !activeWorkspace) return;
    setError('');
    setMessage('');
    setBusyImport('csv');
    try {
      const res = await api.importCSV(activeWorkspace.id, file, {
        account_name: csvAccountName,
        account_iban: csvIBAN,
        currency: csvCurrency,
      });
      setMessage(
        `${t.importMerge.importSuccess}: +${res.transactions_added} added, ${res.transactions_updated} updated.`
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'CSV import failed');
    } finally {
      setBusyImport(null);
    }
  }

  async function openPreview(src: string, dst: string) {
    if (!activeWorkspace || !src || !dst || src === dst) return;
    setError('');
    try {
      const res = await api.mergeAccounts(activeWorkspace.id, {
        source_account_id: src,
        target_account_id: dst,
        dry_run: true,
      });
      setSourceId(src);
      setTargetId(dst);
      setPreviewResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Preview failed');
    }
  }

  async function executeMerge() {
    if (!activeWorkspace || !previewResult) return;
    setMerging(true);
    setError('');
    try {
      const res = await api.mergeAccounts(activeWorkspace.id, {
        source_account_id: previewResult.source_account_id,
        target_account_id: previewResult.target_account_id,
        dry_run: false,
      });
      setPreviewResult(null);
      setMessage(
        `${t.importMerge.mergeDone}: +${res.transactions_moved} · ${res.transactions_deduplicated} ${t.importMerge.willDedup}.`
      );
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Merge failed');
    } finally {
      setMerging(false);
    }
  }

  const acctById = (id: string) => accounts.find((a) => a.id === id);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.importMerge.title}</h1>
        <p className="text-sm text-muted-foreground">{t.importMerge.subtitle}</p>
      </div>

      {message && (
        <div className="flex items-center gap-2 rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-3 text-sm status-positive">
          <CheckCircle2 className="h-4 w-4 shrink-0" />
          <span>{message}</span>
        </div>
      )}
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-3 text-sm status-critical">
          {error}
        </div>
      )}

      <Modal open={!!xlsxPreview} onClose={() => setXlsxPreview(null)} title={t.importMerge.xlsxPreviewTitle}>
        {xlsxPreview && (
          <div className="space-y-4">
            <dl className="divide-y divide-border rounded-md border border-border text-sm">
              {(
                [
                  [t.importMerge.xlsxNew, xlsxPreview.added],
                  [t.importMerge.xlsxKnown, xlsxPreview.known],
                  [t.importMerge.xlsxCategories, xlsxPreview.categories],
                ] as const
              ).map(([label, n]) => (
                <div key={label} className="flex items-center justify-between gap-4 px-3 py-2.5">
                  <dt>{label}</dt>
                  <dd className="font-data font-bold">{n}</dd>
                </div>
              ))}
            </dl>
            <p className="text-xs text-muted-foreground">{t.importMerge.xlsxPreviewNote}</p>
            <div className="flex justify-end gap-2 pt-2">
              <Button variant="outline" onClick={() => setXlsxPreview(null)}>
                {t.app.cancel}
              </Button>
              <Button onClick={() => void handleXLSXUpload(xlsxPreview.file)}>{t.importMerge.xlsxConfirm}</Button>
            </div>
          </div>
        )}
      </Modal>

      {/* Drag & Drop Importers */}
      <div className="grid gap-5 lg:grid-cols-2">
        {/* Finanzguru XLSX */}
        <GlassPanel className="space-y-4">
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="h-5 w-5 text-primary" />
            <div>
              <h2 className="text-base font-bold">{t.importMerge.finanzguruTitle}</h2>
              <p className="text-xs text-muted-foreground">{t.importMerge.finanzguruDesc}</p>
            </div>
          </div>

          <div
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              void previewXLSX(e.dataTransfer.files?.[0]);
            }}
            onClick={() => xlsxInputRef.current?.click()}
            role="button"
            tabIndex={0}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') xlsxInputRef.current?.click();
            }}
            className="flex flex-col items-center justify-center rounded-lg border-2 border-dashed border-border bg-muted/25 p-8 text-center hover:border-primary/60 transition-colors cursor-pointer"
          >
            <Upload className="h-7 w-7 text-primary mb-2" />
            <div className="text-sm font-medium">
              {busyImport === 'xlsx' ? t.importMerge.uploading : t.importMerge.dropHere}
            </div>
            <div className="mt-1 text-xs font-data text-muted-foreground">.xlsx</div>
            <input
              ref={xlsxInputRef}
              type="file"
              accept=".xlsx"
              className="hidden"
              onChange={(e) => {
                void previewXLSX(e.target.files?.[0]);
                e.target.value = '';
              }}
            />
          </div>
        </GlassPanel>

        {/* Generic Bank CSV */}
        <GlassPanel className="space-y-4">
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="h-5 w-5 text-secondary" />
            <div>
              <h2 className="text-base font-bold">{t.importMerge.csvTitle}</h2>
              <p className="text-xs text-muted-foreground">{t.importMerge.csvDesc}</p>
            </div>
          </div>

          <div className="grid gap-2.5 sm:grid-cols-3">
            <Input
              placeholder={t.importMerge.accountNameOptional}
              value={csvAccountName}
              onChange={(e) => setCsvAccountName(e.target.value)}
            />
            <Input
              placeholder={t.importMerge.ibanOptional}
              value={csvIBAN}
              onChange={(e) => setCsvIBAN(e.target.value)}
            />
            <Input
              placeholder="EUR"
              maxLength={3}
              value={csvCurrency}
              onChange={(e) => setCsvCurrency(e.target.value.toUpperCase())}
              className="font-data"
            />
          </div>

          <div
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              void handleCSVUpload(e.dataTransfer.files?.[0]);
            }}
            onClick={() => csvInputRef.current?.click()}
            role="button"
            tabIndex={0}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') csvInputRef.current?.click();
            }}
            className="flex flex-col items-center justify-center rounded-lg border-2 border-dashed border-border bg-muted/25 p-6 text-center hover:border-secondary/60 transition-colors cursor-pointer"
          >
            <Upload className="h-6 w-6 text-secondary mb-2" />
            <div className="text-sm font-medium">
              {busyImport === 'csv' ? t.importMerge.uploading : t.importMerge.dropHere}
            </div>
            <div className="mt-1 text-xs font-data text-muted-foreground">.csv</div>
            <input
              ref={csvInputRef}
              type="file"
              accept=".csv,text/csv"
              className="hidden"
              onChange={(e) => {
                void handleCSVUpload(e.target.files?.[0]);
                e.target.value = '';
              }}
            />
          </div>
        </GlassPanel>
      </div>

      {/* Amazon Visa (Openbank Pay) Portal JSON Sync */}
      <OpenbankPayCard onSynced={() => void loadData()} />

      {/* Account Merge Assistant */}
      <GlassPanel variant="featured" className="space-y-5">
        <div className="flex items-start gap-3">
          <GitMerge className="h-5 w-5 text-primary shrink-0 mt-0.5" />
          <div>
            <div className="flex items-center gap-2">
              <h2 className="text-lg font-bold tracking-tight">{t.importMerge.mergeTitle}</h2>
              <InfoTip title={t.phase25.tips.mergeTitle} text={t.phase25.tips.merge} />
            </div>
            <p className="text-sm text-muted-foreground">{t.importMerge.mergeSubtitle}</p>
          </div>
        </div>

        {/* Automatic IBAN Matches */}
        <div className="space-y-3">
          <h3 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            {t.importMerge.autoMatches}
          </h3>
          {suggestions.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t.importMerge.noAutoMatches}</p>
          ) : (
            <div className="space-y-2.5">
              {suggestions.map((s) => (
                <div
                  key={`${s.source_account.id}-${s.target_account.id}`}
                  className="rounded-md border border-border bg-muted/30 p-3.5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="flex items-center gap-3 flex-wrap min-w-0">
                    <div>
                      <div className="font-semibold text-sm">{s.source_account.name}</div>
                      <div className="font-data text-xs text-muted-foreground">
                        {s.source_provider} • {s.source_tx_count} txs • {s.source_account.iban_masked}
                      </div>
                    </div>
                    <ArrowRight className="h-4 w-4 text-primary shrink-0" />
                    <div>
                      <div className="flex items-center gap-1.5">
                        <span className="font-semibold text-sm">{s.target_account.name}</span>
                        <StatusPill tone="positive">{s.target_provider}</StatusPill>
                      </div>
                      <div className="font-data text-xs text-muted-foreground">
                        {s.target_tx_count} txs • {formatMinor(s.target_account.balance_minor, s.target_account.currency, locale)}
                      </div>
                    </div>
                  </div>
                  <Button
                    size="sm"
                    onClick={() => void openPreview(s.source_account.id, s.target_account.id)}
                  >
                    {t.importMerge.previewMerge}
                  </Button>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Manual Account Merge */}
        {accounts.length >= 2 && (
          <div className="border-t border-border pt-4 space-y-3">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              {t.importMerge.manualMerge}
            </h3>
            <div className="grid gap-3 md:grid-cols-3 items-end">
              <div className="space-y-1">
                <label className="text-xs text-muted-foreground">{t.importMerge.sourceAccount}</label>
                <Select value={sourceId} onChange={(e) => setSourceId(e.target.value)} className="w-full">
                  <option value="">—</option>
                  {accounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {formatAccountLabel(a, t.accountTypes)}
                    </option>
                  ))}
                </Select>
              </div>

              <div className="space-y-1">
                <label className="text-xs text-muted-foreground">{t.importMerge.targetAccount}</label>
                <Select value={targetId} onChange={(e) => setTargetId(e.target.value)} className="w-full">
                  <option value="">—</option>
                  {accounts
                    .filter((a) => a.id !== sourceId)
                    .map((a) => (
                      <option key={a.id} value={a.id}>
                        {formatAccountLabel(a, t.accountTypes)} — {formatMinor(a.balance_minor, a.currency, locale)}
                      </option>
                    ))}
                </Select>
              </div>

              <Button
                variant="secondary"
                disabled={!sourceId || !targetId || sourceId === targetId}
                onClick={() => void openPreview(sourceId, targetId)}
              >
                <GitMerge className="h-4 w-4" />
                <span>{t.importMerge.previewMerge}</span>
              </Button>
            </div>
          </div>
        )}
      </GlassPanel>

      {/* Dry-Run Preview Modal */}
      <Modal
        open={!!previewResult}
        title={t.importMerge.previewTitle}
        onClose={() => setPreviewResult(null)}
      >
        {previewResult && (
          <div className="space-y-4">
            <div className="rounded-md border border-border bg-muted/30 p-3 flex items-center justify-between gap-2 text-sm">
              <span className="font-semibold">{acctById(previewResult.source_account_id)?.name}</span>
              <ArrowRight className="h-4 w-4 text-primary" />
              <span className="font-semibold">{acctById(previewResult.target_account_id)?.name}</span>
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div className="rounded-md border border-status-positive/30 bg-status-positive/10 p-3">
                <div className="text-xs text-muted-foreground">{t.importMerge.willMove}</div>
                <div className="mt-1 font-data text-2xl font-bold status-positive">
                  {previewResult.transactions_moved}
                </div>
              </div>
              <div className="rounded-md border border-border bg-muted/30 p-3">
                <div className="text-xs text-muted-foreground">{t.importMerge.willDedup}</div>
                <div className="mt-1 font-data text-2xl font-bold">
                  {previewResult.transactions_deduplicated}
                </div>
              </div>
            </div>

            <p className="text-xs text-muted-foreground">{t.importMerge.sourceRemovalNote}</p>

            <div className="flex justify-end gap-2 pt-2">
              <Button variant="outline" onClick={() => setPreviewResult(null)}>
                {t.app.cancel}
              </Button>
              <Button onClick={() => void executeMerge()} disabled={merging}>
                {merging ? t.app.loading : t.importMerge.executeMerge}
              </Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}

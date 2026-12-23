import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Briefcase,
  Landmark,
  Pencil,
  Plus,
  Trash2,
  TrendingUp,
  Upload,
  Wallet,
} from 'lucide-react';
import { api, type CurrencyNetWorth, type HoldingDetail } from '../lib/api';
import { useAccess } from '../lib/access';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatBpsPercent, formatMinor, parseMajorToMinor } from '../lib/money';
import { formatMicroShares, parseSharesToMicros } from '../lib/formatters';
import { ActivePersonChip } from '../components/Layout';
import {
  ActionMenu,
  Button,
  EmptyState,
  GlassPanel,
  InfoTip,
  Input,
  Modal,
  Select,
  SkeletonRows,
  StatCard,
  StatusPill,
} from '../components/ui';

export function PortfolioPage() {
  const { activeWorkspace, persons, personFilter } = useAuth();
  const { manage } = useAccess();
  const { locale, t } = useI18n();

  const [loading, setLoading] = useState(true);
  const [holdings, setHoldings] = useState<HoldingDetail[]>([]);
  const [netWorth, setNetWorth] = useState<CurrencyNetWorth[]>([]);
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  // Add holding modal
  const [modalOpen, setModalOpen] = useState(false);
  const [isin, setIsin] = useState('');
  const [ticker, setTicker] = useState('');
  const [secName, setSecName] = useState('');
  const [assetClass, setAssetClass] = useState('etf');
  const [sharesStr, setSharesStr] = useState('');
  const [avgCostStr, setAvgCostStr] = useState('');
  const [lastPriceStr, setLastPriceStr] = useState('');
  const [currency, setCurrency] = useState('EUR');
  const [personId, setPersonId] = useState('');
  const [editing, setEditing] = useState<HoldingDetail | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<HoldingDetail | null>(null);

  const fileRef = useRef<HTMLInputElement>(null);

  const loadData = useCallback(async () => {
    if (!activeWorkspace) return;
    setLoading(true);
    try {
      const pid = personFilter || undefined;
      const [hRes, nwRes] = await Promise.all([
        api.listHoldings(activeWorkspace.id, pid),
        api.netWorth(activeWorkspace.id, pid),
      ]);
      setHoldings(hRes.holdings || []);
      setNetWorth(nwRes.net_worth || []);
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace, personFilter]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  function resetForm() {
    setEditing(null);
    setIsin('');
    setTicker('');
    setSecName('');
    setSharesStr('');
    setAvgCostStr('');
    setLastPriceStr('');
    setPersonId('');
  }

  function openEditHolding(h: HoldingDetail) {
    setEditing(h);
    setIsin(h.isin);
    setTicker(h.ticker || '');
    setSecName(h.security_name);
    setAssetClass(h.asset_class);
    setSharesStr(String(h.quantity_micros / 1_000_000).replace('.', ','));
    setAvgCostStr((h.avg_cost_minor / 100).toFixed(2).replace('.', ','));
    setLastPriceStr((h.last_price_minor / 100).toFixed(2).replace('.', ','));
    setCurrency(h.currency);
    setPersonId(h.person_id || '');
    setModalOpen(true);
  }

  async function handleAddHolding(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace) return;
    setError('');
    const qty = parseSharesToMicros(sharesStr);
    const avg = parseMajorToMinor(avgCostStr) ?? 0;
    const price = parseMajorToMinor(lastPriceStr) ?? avg;
    if (!qty || qty <= 0) {
      setError('Please enter a valid positive share quantity.');
      return;
    }
    if (editing) {
      try {
        await api.updateHolding(activeWorkspace.id, editing.id, {
          security_id: editing.security_id,
          person_id: personId || null,
          account_id: editing.account_id ?? null,
          quantity_micros: qty,
          avg_cost_minor: avg,
          market_value_minor: Math.round((qty * price) / 1_000_000),
          currency: editing.currency,
        });
        setModalOpen(false);
        resetForm();
        await loadData();
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to save position');
      }
      return;
    }
    try {
      await api.createHolding(activeWorkspace.id, {
        isin: isin.trim().toUpperCase(),
        ticker: ticker.trim().toUpperCase(),
        security_name: secName.trim(),
        asset_class: assetClass,
        quantity_micros: qty,
        avg_cost_minor: avg,
        last_price_minor: price,
        currency: currency.toUpperCase() || 'EUR',
        person_id: personId || null,
      });
      setModalOpen(false);
      setIsin('');
      setTicker('');
      setSecName('');
      setSharesStr('');
      setAvgCostStr('');
      setLastPriceStr('');
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save position');
    }
  }

  async function handleImportCSV(file: File | undefined) {
    if (!file || !activeWorkspace) return;
    setError('');
    setBanner('');
    try {
      const res = await api.importPortfolioCSV(activeWorkspace.id, file, activeWorkspace.default_currency);
      setBanner(`${t.importMerge.importSuccess}: ${res.positions_imported} positions imported.`);
      await loadData();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Portfolio CSV import failed');
    }
  }

  async function handleDelete(h: HoldingDetail) {
    if (!activeWorkspace) return;
    setConfirmDelete(null);
    await api.deleteHolding(activeWorkspace.id, h.id);
    await loadData();
  }

  const primaryNW = netWorth[0];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1 basis-80">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.phase25.portfolioTitle}</h1>
            <InfoTip title={t.phase25.tips.netWorthTitle} text={t.phase25.tips.netWorth} />
            <ActivePersonChip />
          </div>
          <p className="text-sm text-muted-foreground">{t.phase25.portfolioSubtitle}</p>
        </div>

        {manage && <div className="flex shrink-0 flex-nowrap items-center gap-2">
          <Button variant="outline" onClick={() => fileRef.current?.click()}>
            <Upload className="h-4 w-4" />
            <span className="hidden sm:inline">{t.phase25.importPortfolioCsv}</span>
          </Button>
          <input
            ref={fileRef}
            type="file"
            accept=".csv,text/csv"
            className="hidden"
            onChange={(e) => {
              void handleImportCSV(e.target.files?.[0]);
              e.target.value = '';
            }}
          />
          <Button
            onClick={() => {
              resetForm();
              setModalOpen(true);
            }}
          >
            <Plus className="h-4 w-4" />
            <span>{t.phase25.addPosition}</span>
          </Button>
        </div>}
      </div>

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

      {/* Net Worth KPI Cards */}
      {primaryNW && (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <StatCard
            featured
            label={t.phase25.totalNetWorth}
            infoTip={t.phase25.tips.netWorth}
            value={formatMinor(primaryNW.total_net_worth_minor, primaryNW.currency, locale)}
            subtext={`${primaryNW.accounts_count} accounts + ${primaryNW.holdings_count} positions`}
            icon={<Wallet className="h-4 w-4" />}
          />
          <StatCard
            label={t.phase25.cashLiquidity}
            value={formatMinor(primaryNW.cash_balance_minor, primaryNW.currency, locale)}
            icon={<Landmark className="h-4 w-4" />}
          />
          <StatCard
            label={t.phase25.portfolioValue}
            value={formatMinor(primaryNW.portfolio_market_minor, primaryNW.currency, locale)}
            subtext={`${t.phase25.avgCost}: ${formatMinor(primaryNW.portfolio_cost_basis_minor, primaryNW.currency, locale)}`}
            icon={<Briefcase className="h-4 w-4" />}
          />
          <StatCard
            label={t.phase25.unrealizedGain}
            value={formatMinor(primaryNW.portfolio_gain_minor, primaryNW.currency, locale, { showSign: true })}
            subtext={formatBpsPercent(primaryNW.portfolio_gain_bps, locale)}
            icon={<TrendingUp className="h-4 w-4" />}
            tone={primaryNW.portfolio_gain_minor >= 0 ? 'positive' : 'critical'}
          />
        </div>
      )}

      {/* Holdings Table */}
      {loading ? (
        <SkeletonRows count={4} />
      ) : holdings.length === 0 ? (
        <EmptyState
          icon={<TrendingUp className="h-6 w-6" />}
          title={t.phase25.portfolioTitle}
          description={t.phase25.noHoldings}
        />
      ) : (
        <GlassPanel variant="compact" className="overflow-x-auto p-0">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border text-left text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                <th className="py-3 px-3 sm:px-4">{t.phase25.security}</th>
                <th className="py-3 px-3 text-right hidden md:table-cell">{t.phase25.shares}</th>
                <th className="py-3 px-3 text-right hidden md:table-cell">{t.phase25.avgCost}</th>
                <th className="py-3 px-3 text-right">{t.phase25.marketValue}</th>
                <th className="py-3 px-3 text-right hidden sm:table-cell">{t.phase25.gainLoss}</th>
                <th className="py-3 px-1 sm:px-4 text-right" />
              </tr>
            </thead>
            <tbody className="divide-y divide-border/60">
              {holdings.map((h) => (
                <tr key={h.id} className="hover:bg-muted/35 transition-colors">
                  <td className="py-3 px-4">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-semibold">{h.security_name}</span>
                      <StatusPill tone="neutral">{h.asset_class.toUpperCase()}</StatusPill>
                    </div>
                    <div className="font-data text-xs text-muted-foreground">
                      {h.isin} {h.ticker ? `· ${h.ticker}` : ''}
                    </div>
                    <div className="font-data text-xs text-muted-foreground md:hidden">
                      {formatMicroShares(h.quantity_micros, locale)} × {formatMinor(h.avg_cost_minor, h.currency, locale)}
                    </div>
                  </td>
                  <td className="py-3 px-3 text-right font-data hidden md:table-cell">
                    {formatMicroShares(h.quantity_micros, locale)}
                  </td>
                  <td className="py-3 px-3 text-right font-data text-muted-foreground hidden md:table-cell">
                    {formatMinor(h.avg_cost_minor, h.currency, locale)}
                  </td>
                  <td className="py-3 px-3 text-right font-data font-semibold whitespace-nowrap">
                    {formatMinor(h.market_value_minor, h.currency, locale)}
                    <div
                      className={`sm:hidden text-[11px] ${
                        h.unrealized_gain_minor >= 0 ? 'status-positive' : 'status-critical'
                      }`}
                    >
                      {formatBpsPercent(h.unrealized_gain_bps, locale)}
                    </div>
                  </td>
                  <td
                    className={`hidden sm:table-cell py-3 px-3 text-right font-data font-semibold whitespace-nowrap ${
                      h.unrealized_gain_minor >= 0 ? 'status-positive' : 'status-critical'
                    }`}
                  >
                    <div>{formatMinor(h.unrealized_gain_minor, h.currency, locale, { showSign: true })}</div>
                    <div className="text-[11px]">{formatBpsPercent(h.unrealized_gain_bps, locale)}</div>
                  </td>
                  <td className="py-3 px-1 sm:px-4 text-right">
                    {manage && <ActionMenu
                      label={t.phase25.positionActions}
                      items={[
                        { label: t.phase25.editPosition, icon: <Pencil className="h-3.5 w-3.5" />, onClick: () => openEditHolding(h) },
                        {
                          label: `${t.phase25.deletePosition} …`,
                          icon: <Trash2 className="h-3.5 w-3.5" />,
                          destructive: true,
                          onClick: () => setConfirmDelete(h),
                        },
                      ]}
                    />}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </GlassPanel>
      )}

      {/* Add Position Modal */}
      <Modal
        open={confirmDelete !== null}
        title={
          confirmDelete ? t.phase25.deleteConfirmTitle.replace('{name}', confirmDelete.security_name) : t.phase25.deletePosition
        }
        onClose={() => setConfirmDelete(null)}
        maxWidth="max-w-md"
      >
        {confirmDelete && (
          <div className="space-y-4">
            <p className="text-sm text-muted-foreground">
              {(confirmDelete.source === 'manual' ? t.phase25.deleteConfirmManual : t.phase25.deleteConfirmImport)
                .replace('{shares}', formatMicroShares(confirmDelete.quantity_micros, locale))
                .replace('{value}', formatMinor(confirmDelete.market_value_minor, confirmDelete.currency, locale))}
            </p>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setConfirmDelete(null)}>
                {t.app.cancel}
              </Button>
              <Button variant="destructive" onClick={() => void handleDelete(confirmDelete)}>
                {t.app.delete}
              </Button>
            </div>
          </div>
        )}
      </Modal>

      <Modal
        open={modalOpen}
        title={editing ? t.phase25.editPosition : t.phase25.addPosition}
        onClose={() => {
          setModalOpen(false);
          resetForm();
        }}
      >
        <form onSubmit={handleAddHolding} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">ISIN</label>
              <Input disabled={editing !== null} value={isin} onChange={(e) => setIsin(e.target.value)} placeholder="IE00B4L5Y983" className="font-data" required />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Ticker</label>
              <Input disabled={editing !== null} value={ticker} onChange={(e) => setTicker(e.target.value)} placeholder="EUNL" className="font-data" />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <div className="sm:col-span-2 space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Name</label>
              <Input disabled={editing !== null} value={secName} onChange={(e) => setSecName(e.target.value)} placeholder="MSCI World ETF" required />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Type</label>
              <Select disabled={editing !== null} value={assetClass} onChange={(e) => setAssetClass(e.target.value)} className="w-full">
                <option value="etf">ETF</option>
                <option value="stock">Stock</option>
                <option value="bond">Bond</option>
                <option value="fund">Fund</option>
                <option value="crypto">Crypto</option>
                <option value="other">Other</option>
              </Select>
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.phase25.shares}</label>
              <Input value={sharesStr} onChange={(e) => setSharesStr(e.target.value)} placeholder="12.5" className="font-data" required />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.phase25.avgCost}</label>
              <Input value={avgCostStr} onChange={(e) => setAvgCostStr(e.target.value)} placeholder="80.00" className="font-data" required />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Current Price</label>
              <Input value={lastPriceStr} onChange={(e) => setLastPriceStr(e.target.value)} placeholder="100.00" className="font-data" required />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.auth.currency}</label>
              <Input disabled={editing !== null} value={currency} onChange={(e) => setCurrency(e.target.value.toUpperCase())} maxLength={3} className="font-data" />
            </div>
            {persons.length > 0 && (
              <div className="space-y-1">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.contracts.person}</label>
                <Select value={personId} onChange={(e) => setPersonId(e.target.value)} className="w-full">
                  <option value="">{t.app.unassigned}</option>
                  {persons.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </Select>
              </div>
            )}
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <Button variant="outline" onClick={() => setModalOpen(false)}>
              {t.app.cancel}
            </Button>
            <Button type="submit">{t.app.save}</Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}

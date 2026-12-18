import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { BarChart3, PieChart, TrendingUp, Users } from 'lucide-react';
import {
  api,
  type CurrencyNetWorth,
  type CurrencySummary,
  type MonthlyCashflowBucket,
  type PersonBreakdown,
  type Workspace,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatMinor } from '../lib/money';
import { translateCategoryName } from '../lib/formatters';
import {
  EmptyState,
  GlassPanel,
  InfoTip,
  PersonBadge,
  ProgressMeter,
  Select,
  SkeletonRows,
  WorkspaceKindBadge,
} from '../components/ui';

interface WorkspaceComparisonRow {
  workspace: Workspace;
  currency: string;
  balanceMinor: number;
  inflowMinor: number;
  outflowMinor: number;
}

export function AnalyticsPage() {
  const { activeWorkspace, workspaces, persons } = useAuth();
  const { locale, t } = useI18n();

  const [months, setMonths] = useState<number>(6);
  const [personId, setPersonId] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [monthly, setMonthly] = useState<MonthlyCashflowBucket[]>([]);
  const [byPerson, setByPerson] = useState<PersonBreakdown[]>([]);
  const [summaries, setSummaries] = useState<CurrencySummary[]>([]);
  const [netWorths, setNetWorths] = useState<CurrencyNetWorth[]>([]);
  const [wsComparison, setWsComparison] = useState<WorkspaceComparisonRow[]>([]);

  const loadData = useCallback(async () => {
    if (!activeWorkspace) return;
    setLoading(true);
    try {
      const now = new Date();
      const from = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - (months - 1), 1));
      const fromStr = from.toISOString().slice(0, 10);
      const pid = personId || undefined;

      const [cfRes, spRes, nwRes] = await Promise.all([
        api.cashflowAnalytics(activeWorkspace.id, { months, person_id: pid }),
        api.spendingSummary(activeWorkspace.id, { from: fromStr, person_id: pid }),
        api.netWorth(activeWorkspace.id, pid).catch(() => ({ net_worth: [] })),
      ]);
      setMonthly(cfRes.monthly || []);
      setByPerson(cfRes.by_person || []);
      setSummaries(spRes.summaries || []);
      setNetWorths(nwRes.net_worth || []);

      // Cross-workspace Personal vs. Business / Household comparison
      if (workspaces.length > 0) {
        const rows = await Promise.all(
          workspaces.map(async (ws) => {
            const [acctsRes, spendRes] = await Promise.all([
              api.listAccounts(ws.id).catch(() => ({ accounts: [] })),
              api.spendingSummary(ws.id, { from: fromStr }).catch(() => ({ summaries: [] })),
            ]);
            const accts = acctsRes.accounts || [];
            const primaryCur = accts[0]?.currency || ws.default_currency || 'EUR';
            const balanceMinor = accts
              .filter((a) => a.currency === primaryCur)
              .reduce((acc, a) => acc + a.balance_minor, 0);
            const curSpend = (spendRes.summaries || []).find((s) => s.currency === primaryCur);
            return {
              workspace: ws,
              currency: primaryCur,
              balanceMinor,
              inflowMinor: curSpend?.inflow_minor || 0,
              outflowMinor: curSpend?.outflow_minor || 0,
            };
          })
        );
        setWsComparison(rows);
      }
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace, workspaces, months, personId]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  useEffect(() => {
    setPersonId('');
  }, [activeWorkspace?.id]);

  const primaryCurrency = summaries[0]?.currency || monthly[0]?.currency || activeWorkspace?.default_currency || 'EUR';
  const primarySummary = summaries.find((s) => s.currency === primaryCurrency) || summaries[0];
  const monthlySeries = useMemo(
    () => monthly.filter((m) => m.currency === primaryCurrency),
    [monthly, primaryCurrency]
  );

  const maxBarMinor = useMemo(() => {
    let max = 100;
    for (const m of monthlySeries) {
      if (m.inflow_minor > max) max = m.inflow_minor;
      if (m.outflow_minor > max) max = m.outflow_minor;
    }
    return max;
  }, [monthlySeries]);

  const topCategories = useMemo(() => {
    if (!primarySummary) return [];
    return [...(primarySummary.by_category || [])].filter((c) => c.outflow_minor > 0);
  }, [primarySummary]);

  const totalOutflow = primarySummary?.outflow_minor || 1;

  return (
    <div className="space-y-6">
      {/* Header & Controls */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.analytics.title}</h1>
          <p className="text-sm text-muted-foreground">{t.analytics.subtitle}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center rounded-md border border-border bg-card p-0.5">
            {[
              { v: 3, label: t.analytics.months3 },
              { v: 6, label: t.analytics.months6 },
              { v: 12, label: t.analytics.months12 },
            ].map((opt) => (
              <button
                key={opt.v}
                type="button"
                onClick={() => setMonths(opt.v)}
                className={`rounded px-3 py-1 text-xs font-data font-semibold transition-colors ${
                  months === opt.v
                    ? 'bg-primary text-primary-foreground'
                    : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>

          {persons.length > 0 && (
            <Select value={personId} onChange={(e) => setPersonId(e.target.value)} aria-label={t.transactions.allPersons}>
              <option value="">{t.transactions.allPersons}</option>
              {persons.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          )}
        </div>
      </div>

      {loading ? (
        <SkeletonRows count={6} />
      ) : (
        <>
          {/* Period Totals */}
          {primarySummary && (
            <div className="grid gap-4 sm:grid-cols-3">
              <GlassPanel variant="compact">
                <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t.analytics.inflow}
                </div>
                <div className="mt-1 font-data text-2xl font-bold status-positive">
                  {formatMinor(primarySummary.inflow_minor, primaryCurrency, locale, { showSign: true })}
                </div>
              </GlassPanel>
              <GlassPanel variant="compact">
                <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t.analytics.outflow}
                </div>
                <div className="mt-1 font-data text-2xl font-bold status-critical">
                  -{formatMinor(primarySummary.outflow_minor, primaryCurrency, locale)}
                </div>
              </GlassPanel>
              <GlassPanel variant="compact">
                <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t.analytics.net}
                </div>
                <div
                  className={`mt-1 font-data text-2xl font-bold ${
                    primarySummary.net_minor >= 0 ? 'status-positive' : 'status-critical'
                  }`}
                >
                  {formatMinor(primarySummary.net_minor, primaryCurrency, locale, { showSign: true })}
                </div>
              </GlassPanel>
            </div>
          )}

          {/* Total Net Worth Strip (Cash + Depot) */}
          {netWorths.length > 0 && (
            <GlassPanel variant="compact" className="space-y-3">
              <div className="flex items-center justify-between gap-2 flex-wrap">
                <div className="flex items-center gap-2">
                  <TrendingUp className="h-4 w-4 text-primary" />
                  <h2 className="text-sm font-bold tracking-tight">{t.phase25.totalNetWorth}</h2>
                  <InfoTip title={t.phase25.tips.netWorthTitle} text={t.phase25.tips.netWorth} />
                </div>
                <Link to="/portfolio" className="text-xs font-semibold text-primary hover:underline">
                  {t.phase25.portfolioTitle} →
                </Link>
              </div>
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {netWorths.map((nw) => (
                  <div key={nw.currency} className="rounded-md border border-border/70 bg-muted/25 p-3 space-y-1">
                    <div className="font-data text-lg font-bold">
                      {formatMinor(nw.total_net_worth_minor, nw.currency, locale)}
                    </div>
                    <div className="flex items-center justify-between text-xs font-data text-muted-foreground">
                      <span>
                        {t.phase25.cashLiquidity}: {formatMinor(nw.cash_balance_minor, nw.currency, locale)}
                      </span>
                      <span>
                        {t.phase25.portfolioValue}: {formatMinor(nw.portfolio_market_minor, nw.currency, locale)}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            </GlassPanel>
          )}

          {/* Monthly Cashflow Brandkit SVG Bar Chart */}
          <GlassPanel className="space-y-4">
            <div className="flex items-center justify-between flex-wrap gap-2">
              <div className="flex items-center gap-2">
                <BarChart3 className="h-4 w-4 text-primary" />
                <h2 className="text-base font-bold tracking-tight">
                  {t.analytics.monthlyCashflow} ({primaryCurrency})
                </h2>
              </div>
              <div className="flex items-center gap-4 text-xs text-muted-foreground">
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-status-positive" />
                  {t.analytics.inflow}
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-status-critical" />
                  {t.analytics.outflow}
                </span>
              </div>
            </div>

            {monthlySeries.length === 0 ? (
              <p className="text-sm text-muted-foreground py-6">{t.analytics.noData}</p>
            ) : (
              <div className="overflow-x-auto">
                <svg
                  viewBox={`0 0 ${Math.max(480, monthlySeries.length * 76)} 220`}
                  className="w-full min-w-[460px] h-56"
                  role="img"
                  aria-label={t.analytics.monthlyCashflow}
                >
                  {/* Baseline grid */}
                  <line
                    x1="12"
                    y1="175"
                    x2={Math.max(468, monthlySeries.length * 76 - 12)}
                    y2="175"
                    stroke="hsl(var(--border))"
                    strokeWidth="1"
                  />
                  <line
                    x1="12"
                    y1="95"
                    x2={Math.max(468, monthlySeries.length * 76 - 12)}
                    y2="95"
                    stroke="hsl(var(--border))"
                    strokeOpacity="0.45"
                    strokeDasharray="3 3"
                  />
                  {monthlySeries.map((bucket, idx) => {
                    const slotW = Math.max(460, monthlySeries.length * 76) / monthlySeries.length;
                    const cx = idx * slotW + slotW / 2;
                    const barW = Math.min(20, slotW * 0.28);
                    const inH = Math.max(2, Math.round((bucket.inflow_minor / maxBarMinor) * 148));
                    const outH = Math.max(2, Math.round((bucket.outflow_minor / maxBarMinor) * 148));
                    return (
                      <g key={bucket.month}>
                        <rect
                          x={cx - barW - 2}
                          y={175 - inH}
                          width={barW}
                          height={inH}
                          rx="4"
                          fill="hsl(var(--status-positive))"
                        >
                          <title>
                            {bucket.month} {t.analytics.inflow}: {formatMinor(bucket.inflow_minor, bucket.currency, locale)}
                          </title>
                        </rect>
                        <rect
                          x={cx + 2}
                          y={175 - outH}
                          width={barW}
                          height={outH}
                          rx="4"
                          fill="hsl(var(--status-critical))"
                        >
                          <title>
                            {bucket.month} {t.analytics.outflow}: {formatMinor(bucket.outflow_minor, bucket.currency, locale)}
                          </title>
                        </rect>
                        <text
                          x={cx}
                          y="196"
                          textAnchor="middle"
                          fontSize="11"
                          fill="hsl(var(--muted-foreground))"
                          className="font-data"
                        >
                          {bucket.month.slice(2)}
                        </text>
                      </g>
                    );
                  })}
                </svg>

                {/* Tabular monthly breakdown below chart */}
                <div className="mt-4 grid gap-2 sm:grid-cols-3 lg:grid-cols-6">
                  {monthlySeries.slice(-6).map((b) => (
                    <div key={b.month} className="rounded-md border border-border/70 bg-muted/30 p-2.5 text-xs">
                      <div className="font-data font-semibold text-muted-foreground">{b.month}</div>
                      <div className="mt-1 font-data status-positive">
                        +{formatMinor(b.inflow_minor, b.currency, locale)}
                      </div>
                      <div className="font-data status-critical">
                        -{formatMinor(b.outflow_minor, b.currency, locale)}
                      </div>
                      <div className="mt-1 border-t border-border/60 pt-1 font-data font-semibold">
                        {formatMinor(b.net_minor, b.currency, locale, { showSign: true })}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </GlassPanel>

          {/* Category Breakdown & Person Breakdown */}
          <div className="grid gap-6 lg:grid-cols-2">
            {/* Spending by Category */}
            <GlassPanel className="space-y-4">
              <div className="flex items-center gap-2">
                <PieChart className="h-4 w-4 text-primary" />
                <h2 className="text-base font-bold tracking-tight">{t.analytics.spendingByCategory}</h2>
              </div>

              {topCategories.length === 0 ? (
                <EmptyState icon={<PieChart className="h-5 w-5" />} title={t.analytics.noData} />
              ) : (
                <div className="space-y-3">
                  {topCategories.map((cat) => {
                    const pct = Math.round((cat.outflow_minor * 100) / totalOutflow);
                    return (
                      <Link
                        key={cat.category_id || cat.category_name}
                        to={`/transactions?category_id=${encodeURIComponent(cat.category_id || 'uncategorized')}`}
                        className="block rounded-md p-2 -mx-2 hover:bg-muted/40 transition-colors"
                      >
                        <div className="flex items-center justify-between gap-2 text-sm mb-1.5">
                          <span className="font-medium truncate">
                            {translateCategoryName(cat.category_name, locale)}{' '}
                            <span className="text-xs text-muted-foreground font-data">
                              ({cat.tx_count} {t.analytics.transactionsCount})
                            </span>
                          </span>
                          <span className="font-data font-semibold shrink-0">
                            {formatMinor(cat.outflow_minor, cat.currency, locale)}{' '}
                            <span className="text-xs text-muted-foreground">({pct}%)</span>
                          </span>
                        </div>
                        <ProgressMeter percent={pct} tone="primary" />
                      </Link>
                    );
                  })}
                </div>
              )}
            </GlassPanel>

            {/* Person Breakdown & Workspace Comparison */}
            <div className="space-y-6">
              <GlassPanel className="space-y-4">
                <div className="flex items-center gap-2">
                  <Users className="h-4 w-4 text-primary" />
                  <h2 className="text-base font-bold tracking-tight">{t.analytics.personBreakdown}</h2>
                </div>
                {byPerson.length === 0 ? (
                  <p className="text-sm text-muted-foreground">{t.analytics.noData}</p>
                ) : (
                  <div className="space-y-3">
                    {byPerson.map((row) => (
                      <div
                        key={`${row.person_id || 'unassigned'}-${row.currency}`}
                        className="rounded-md border border-border/70 bg-muted/25 p-3 space-y-1.5"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <PersonBadge
                            name={row.person_id ? row.person_name : t.app.unassigned}
                            isShared={row.is_shared}
                          />
                          <span className="font-data text-sm font-bold">
                            {t.analytics.balance}: {formatMinor(row.balance_minor, row.currency, locale)}
                          </span>
                        </div>
                        <div className="flex items-center justify-between text-xs font-data text-muted-foreground">
                          <span className="status-positive">
                            +{formatMinor(row.inflow_minor, row.currency, locale)}
                          </span>
                          <span className="status-critical">
                            -{formatMinor(row.outflow_minor, row.currency, locale)}
                          </span>
                          <span className="text-foreground font-semibold">
                            {t.analytics.net}: {formatMinor(row.net_minor, row.currency, locale, { showSign: true })}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </GlassPanel>

              {/* Personal vs. Business Workspace Overview */}
              <GlassPanel className="space-y-4">
                <h2 className="text-base font-bold tracking-tight">{t.analytics.workspaceComparison}</h2>
                <div className="space-y-2.5">
                  {wsComparison.map((row) => (
                    <div
                      key={row.workspace.id}
                      className="rounded-md border border-border/70 bg-muted/25 p-3 flex items-center justify-between gap-3 flex-wrap"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        <span className="font-semibold text-sm truncate">{row.workspace.name}</span>
                        <WorkspaceKindBadge
                          kind={row.workspace.kind}
                          label={t.workspaceKinds[row.workspace.kind] || row.workspace.kind}
                        />
                      </div>
                      <div className="text-right font-data text-xs space-y-0.5">
                        <div className="text-sm font-bold">
                          {formatMinor(row.balanceMinor, row.currency, locale)}
                        </div>
                        <div className="text-muted-foreground">
                          <span className="status-positive">+{formatMinor(row.inflowMinor, row.currency, locale)}</span>
                          {' / '}
                          <span className="status-critical">-{formatMinor(row.outflowMinor, row.currency, locale)}</span>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </GlassPanel>
            </div>
          </div>
        </>
      )}
    </div>
  );
}

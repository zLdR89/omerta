import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  BarChart3,
  ChevronLeft,
  ChevronRight,
  Gauge,
  Landmark,
  LifeBuoy,
  LineChart,
  PiggyBank,
  PieChart,
  TrendingUp,
  Users,
} from 'lucide-react';
import {
  api,
  type Account,
  type BudgetStatus,
  type CurrencyNetWorth,
  type MonthlyBalance,
  type MonthlyCategorySpend,
  type MonthlyCashflowBucket,
  type PersonBreakdown,
  type Workspace,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatMinor } from '../lib/money';
import { translateCategoryName } from '../lib/formatters';
import { CashflowBars, StackBar, TrendChart } from '../components/charts';
import { ActivePersonChip } from '../components/Layout';
import {
  balanceSeries,
  canStepBack,
  categorySeries,
  HISTORY_MONTHS,
  monthKey,
  monthList,
  PERIODS,
  periodAverages,
  periodCategories,
  periodTotals,
  periodWindow,
  type PeriodMonths,
  UNCATEGORISED,
  wealthSplit,
} from '../lib/analytics';
import { avgMonthlyOutflow, emergencyFundTenths, emergencyLevel } from '../lib/wealth';
import { usePersistentState } from '../lib/usePersistentState';
import {
  Button,
  EmptyState,
  GlassPanel,
  InfoTip,
  PersonBadge,
  ProgressMeter,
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

function Tile({
  label,
  icon,
  value,
  caption,
  tone,
  className,
}: {
  label: React.ReactNode;
  icon?: React.ReactNode;
  value: string;
  caption?: React.ReactNode;
  tone?: string;
  className?: string;
}) {
  return (
    <GlassPanel variant="compact" className={className}>
      <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
        {icon}
        {label}
      </div>
      <div className={`mt-1 font-data text-lg font-bold sm:text-2xl ${tone ?? ''}`}>{value}</div>
      {caption && <div className="text-xs text-muted-foreground">{caption}</div>}
    </GlassPanel>
  );
}

/**
 * Analysis with one period control (1, 3, 6 or 12 months, stepped back and forth).
 * Section order and figures match the app.
 */
export function AnalyticsPage() {
  const { activeWorkspace, workspaces, personFilter } = useAuth();
  const { locale, t } = useI18n();

  const [period, setPeriod] = usePersistentState<PeriodMonths>('analytics.period', 1);
  const size: PeriodMonths = (PERIODS as readonly number[]).includes(period) ? period : 1;
  const [offset, setOffset] = useState(0);
  const [showTable, setShowTable] = useState(false);
  const [loading, setLoading] = useState(true);
  const [monthly, setMonthly] = useState<MonthlyCashflowBucket[]>([]);
  const [byCategoryMonthly, setByCategoryMonthly] = useState<MonthlyCategorySpend[]>([]);
  const [history, setHistory] = useState<MonthlyBalance[]>([]);
  const [byPerson, setByPerson] = useState<PersonBreakdown[]>([]);
  const [netWorths, setNetWorths] = useState<CurrencyNetWorth[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [budgets, setBudgets] = useState<BudgetStatus[]>([]);
  const [wsComparison, setWsComparison] = useState<WorkspaceComparisonRow[]>([]);
  const [trendCategory, setTrendCategory] = usePersistentState<string>('analytics.trendCategory', '');
  const trendRef = useRef<HTMLDivElement>(null);

  const now = useMemo(() => new Date(), []);
  const months = useMemo(() => periodWindow(size, offset, now), [size, offset, now]);
  const first = months[0];
  const last = months[months.length - 1];
  const from = `${first}-01`;
  const lastDay = new Date(Number(last.slice(0, 4)), Number(last.slice(5, 7)), 0).getDate();
  const to = `${last}-${String(lastDay).padStart(2, '0')}`;

  // Stepping starts again at the running period when the size or the workspace changes.
  useEffect(() => setOffset(0), [size, activeWorkspace?.id]);

  const loadHistory = useCallback(async () => {
    if (!activeWorkspace) return;
    setLoading(true);
    try {
      const pid = personFilter || undefined;
      const [cfRes, nwRes, acRes, budRes] = await Promise.all([
        api.cashflowAnalytics(activeWorkspace.id, { months: HISTORY_MONTHS, person_id: pid }),
        api.netWorth(activeWorkspace.id, pid).catch(() => ({ net_worth: [] as CurrencyNetWorth[] })),
        api.listAccounts(activeWorkspace.id, pid).catch(() => ({ accounts: [] as Account[] })),
        activeWorkspace.share
          ? { statuses: [] as BudgetStatus[] }
          : api.budgetStatus(activeWorkspace.id, { person_id: pid }).catch(() => ({ statuses: [] as BudgetStatus[] })),
      ]);
      setMonthly(cfRes.monthly || []);
      setByCategoryMonthly(cfRes.by_category || []);
      setHistory(cfRes.balance_history || []);
      setNetWorths(nwRes.net_worth || []);
      setAccounts(acRes.accounts || []);
      setBudgets(budRes.statuses || []);
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace, personFilter]);

  useEffect(() => {
    void loadHistory();
  }, [loadHistory]);

  // Per-person and per-workspace figures for exactly the selected period.
  useEffect(() => {
    if (!activeWorkspace) return;
    let cancelled = false;
    void (async () => {
      const cf = await api
        .cashflowAnalytics(activeWorkspace.id, { from, to })
        .catch(() => ({ by_person: [] as PersonBreakdown[] }));
      if (!cancelled) setByPerson(cf.by_person || []);
      if (workspaces.length > 1) {
        const rows = await Promise.all(
          workspaces.map(async (ws) => {
            const [acctsRes, spendRes] = await Promise.all([
              api.listAccounts(ws.id).catch(() => ({ accounts: [] as Account[] })),
              api.spendingSummary(ws.id, { from, to }).catch(() => ({ summaries: [] })),
            ]);
            const accts = acctsRes.accounts || [];
            const cur = ws.default_currency || accts[0]?.currency || 'EUR';
            const spend = (spendRes.summaries || []).find((s) => s.currency === cur);
            return {
              workspace: ws,
              currency: cur,
              balanceMinor: accts.filter((a) => a.currency === cur).reduce((s, a) => s + a.balance_minor, 0),
              inflowMinor: spend?.inflow_minor || 0,
              outflowMinor: spend?.outflow_minor || 0,
            };
          })
        );
        if (!cancelled) setWsComparison(rows);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [activeWorkspace, workspaces, from, to]);

  const cur = (activeWorkspace?.default_currency || monthly[0]?.currency || 'EUR').toUpperCase();
  const money = (minor: number) => formatMinor(minor, cur, locale);
  const compact = (minor: number) =>
    new Intl.NumberFormat(locale, { style: 'currency', currency: cur, maximumFractionDigits: 0 }).format(minor / 100);
  const monthName = (key: string, style: 'short' | 'long') =>
    new Date(Number(key.slice(0, 4)), Number(key.slice(5, 7)) - 1, 1).toLocaleDateString(locale, {
      month: style,
      ...(style === 'long' ? { year: 'numeric' } : {}),
    });
  const periodTitle =
    months.length === 1 ? monthName(first, 'long') : `${monthName(first, 'short')} – ${monthName(last, 'long')}`;

  const totals = useMemo(() => periodTotals(monthly, cur, months), [monthly, cur, months]);
  const averages = useMemo(() => periodAverages(monthly, cur, months, now), [monthly, cur, months, now]);
  const pct = (bps: number | null) =>
    bps === null ? '–' : `${(bps / 100).toLocaleString(locale, { maximumFractionDigits: 1 })} %`;

  const nw = netWorths.find((n) => n.currency === cur);
  const depotMinor = nw?.portfolio_market_minor ?? 0;
  const cashMinor =
    nw?.cash_balance_minor ?? accounts.filter((a) => a.currency === cur).reduce((s, a) => s + a.balance_minor, 0);
  const avgOut = avgMonthlyOutflow(monthly, cur, now);
  const fundTenths = emergencyFundTenths(cashMinor, avgOut);

  // Charts show at least six months up to the end of the period, so one month has context.
  const chartMonths = useMemo(() => {
    const end = new Date(Number(last.slice(0, 4)), Number(last.slice(5, 7)) - 1, 1);
    return monthList(Math.max(6, size), end);
  }, [last, size]);
  const inPeriod = useMemo(() => new Set(months), [months]);
  const bars = chartMonths.map((m) => {
    const b = monthly.find((x) => x.month === m && x.currency === cur);
    return {
      key: m,
      label: monthName(m, 'short'),
      inflow: b?.inflow_minor ?? 0,
      outflow: Math.abs(b?.outflow_minor ?? 0),
      title: monthName(m, 'long'),
      active: inPeriod.has(m),
    };
  });

  const wealthPoints = useMemo(
    () =>
      balanceSeries(history, monthly, cur)
        .filter((p) => p.month <= last)
        .map((p) => ({
          label: monthName(p.month, 'short'),
          value: p.minor + depotMinor,
          title: `${monthName(p.month, 'long')}: ${money(p.minor + depotMinor)}`,
        })),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [history, monthly, cur, depotMinor, last, locale]
  );
  const split = useMemo(() => wealthSplit(accounts, cur, depotMinor), [accounts, cur, depotMinor]);

  const cats = useMemo(() => periodCategories(byCategoryMonthly, cur, months), [byCategoryMonthly, cur, months]);
  const catTotal = cats.reduce((s, c) => s + c.totalMinor, 0) || 1;
  const allCats = useMemo(
    () => periodCategories(byCategoryMonthly, cur, monthList(HISTORY_MONTHS, now)),
    [byCategoryMonthly, cur, now]
  );
  const trendKey = allCats.some((c) => c.key === trendCategory)
    ? trendCategory
    : (allCats.find((c) => /housing|wohnen|miete/i.test(c.name)) || allCats[0])?.key;
  const catName = (key: string) => {
    const c = allCats.find((x) => x.key === key);
    return c && c.name && key !== UNCATEGORISED ? translateCategoryName(c.name, locale) : t.analytics.uncategorized;
  };
  const trend = useMemo(
    () => (trendKey === undefined ? [] : categorySeries(byCategoryMonthly, cur, trendKey, chartMonths)),
    [byCategoryMonthly, cur, trendKey, chartMonths]
  );
  const running = monthKey(now);
  const trendDone = trend.filter((p) => p.month < running);
  const trendAvg = trendDone.length ? Math.round(trendDone.reduce((s, p) => s + p.minor, 0) / trendDone.length) : 0;
  const trendMax = trend.reduce((best, p) => (p.minor > best.minor ? p : best), { month: '', minor: 0 });
  const trendInPeriod = trend.filter((p) => inPeriod.has(p.month)).reduce((s, p) => s + p.minor, 0);

  function showTrend(key: string) {
    setTrendCategory(key);
    trendRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  return (
    <div className="space-y-6">
      {/* 1 · Header and period control */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.analytics.title}</h1>
            <ActivePersonChip />
          </div>
          <p className="text-sm text-muted-foreground">{t.analytics.subtitle}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2" role="group" aria-label={t.analytics.periodLabel}>
          <div className="flex items-center rounded-md border border-border bg-card p-0.5">
            {PERIODS.map((p) => (
              <button
                key={p}
                type="button"
                aria-pressed={size === p}
                onClick={() => setPeriod(p)}
                className={`min-h-[36px] min-w-[44px] rounded px-2.5 font-data text-xs font-semibold transition-colors ${
                  size === p ? 'bg-primary/15 text-primary' : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {p === 1 ? t.analytics.months1 : p === 3 ? t.analytics.months3 : p === 6 ? t.analytics.months6 : t.analytics.months12}
              </button>
            ))}
          </div>
          <div className="flex items-center gap-1">
            <Button
              variant="outline"
              size="sm"
              className="h-9 w-9 px-0"
              aria-label={t.analytics.prevPeriod}
              disabled={!canStepBack(size, offset, now)}
              onClick={() => setOffset((o) => o + 1)}
            >
              <ChevronLeft className="h-4 w-4" />
            </Button>
            <span className="min-w-[9.5rem] text-center text-sm font-semibold">{periodTitle}</span>
            <Button
              variant="outline"
              size="sm"
              className="h-9 w-9 px-0"
              aria-label={t.analytics.nextPeriod}
              disabled={offset === 0}
              onClick={() => setOffset((o) => Math.max(0, o - 1))}
            >
              <ChevronRight className="h-4 w-4" />
            </Button>
          </div>
        </div>
      </div>

      {loading ? (
        <SkeletonRows count={6} />
      ) : (
        <>
          {/* 2 · Income, spending, net for exactly the period */}
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4">
            <Tile
              label={t.analytics.inflow}
              value={formatMinor(totals.inflowMinor, cur, locale, { showSign: true })}
              tone="status-positive"
            />
            <Tile label={t.analytics.outflow} value={formatMinor(-totals.outflowMinor, cur, locale)} tone="status-critical" />
            <Tile
              className="col-span-2 sm:col-span-1"
              label={t.analytics.net}
              value={formatMinor(totals.netMinor, cur, locale, { showSign: true })}
              tone={totals.netMinor >= 0 ? 'status-positive' : 'status-critical'}
              caption={`${t.analytics.savingsRate} ${pct(totals.savingsRateBps)}`}
            />
          </div>

          {/* 3 · Averages over complete months + emergency fund */}
          <div className="grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
            <Tile
              label={t.analytics.avgIncome}
              value={money(averages.inflowMinor)}
              caption={t.analytics.avgBasis.replace('{count}', String(averages.months))}
            />
            <Tile
              label={t.analytics.avgSpending}
              value={money(averages.outflowMinor)}
              caption={t.analytics.avgBasis.replace('{count}', String(averages.months))}
            />
            <Tile
              label={t.analytics.avgLeft}
              icon={<PiggyBank className="h-3.5 w-3.5" />}
              value={formatMinor(averages.netMinor, cur, locale, { showSign: true })}
              tone={averages.netMinor < 0 ? 'status-critical' : 'status-positive'}
              caption={`${t.analytics.savingsRate} ${pct(averages.savingsRateBps)}`}
            />
            <Tile
              label={
                <>
                  {t.dashboard.emergencyFund}
                  <InfoTip title={t.dashboard.emergencyFund} text={t.dashboard.emergencyFundTip} />
                </>
              }
              icon={<LifeBuoy className="h-3.5 w-3.5" />}
              value={
                fundTenths === null
                  ? '–'
                  : t.dashboard.emergencyMonths.replace(
                      '{n}',
                      (fundTenths / 10).toLocaleString(locale, { maximumFractionDigits: 1 })
                    )
              }
              tone={fundTenths !== null && emergencyLevel(fundTenths) === 'low' ? 'status-warning' : ''}
              caption={t.dashboard.emergencyCaption.replace('{avg}', money(avgOut))}
            />
          </div>

          {/* 4 · Monthly cashflow */}
          <GlassPanel className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <BarChart3 className="h-4 w-4 text-primary" />
                <h2 className="text-base font-bold tracking-tight">{t.analytics.monthlyCashflow}</h2>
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
                <button
                  type="button"
                  onClick={() => setShowTable((v) => !v)}
                  className="font-semibold text-primary hover:underline"
                >
                  {showTable ? t.analytics.showChart : t.analytics.showTable}
                </button>
              </div>
            </div>
            {showTable ? (
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left text-xs text-muted-foreground">
                      <th className="py-2 pr-3 font-medium" />
                      <th className="py-2 px-3 text-right font-medium">{t.analytics.inflow}</th>
                      <th className="py-2 px-3 text-right font-medium">{t.analytics.outflow}</th>
                      <th className="py-2 pl-3 text-right font-medium">{t.analytics.net}</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border/50 font-data">
                    {bars.map((b) => (
                      <tr key={b.key} className={b.active ? '' : 'opacity-50'}>
                        <td className="py-2 pr-3 font-sans">{b.title}</td>
                        <td className="py-2 px-3 text-right status-positive">
                          {formatMinor(b.inflow, cur, locale, { showSign: true })}
                        </td>
                        <td className="py-2 px-3 text-right status-critical">{formatMinor(-b.outflow, cur, locale)}</td>
                        <td className="py-2 pl-3 text-right font-semibold">
                          {formatMinor(b.inflow - b.outflow, cur, locale, { showSign: true })}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <CashflowBars
                bars={bars}
                axisLabel={compact}
                ariaLabel={t.analytics.monthlyCashflow}
                inflowLabel={t.analytics.inflow}
                outflowLabel={t.analytics.outflow}
              />
            )}
          </GlassPanel>

          {/* 5 · Wealth over time + where it sits */}
          <div className="grid gap-6 lg:grid-cols-5">
            <GlassPanel className="space-y-3 lg:col-span-3">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <div className="flex items-center gap-2">
                  <LineChart className="h-4 w-4 text-primary" />
                  <h2 className="text-base font-bold tracking-tight">{t.analytics.wealthOverTime}</h2>
                  <InfoTip title={t.analytics.wealthOverTime} text={t.analytics.wealthOverTimeTip} />
                </div>
                {wealthPoints.length > 1 && (
                  <span className="font-data text-xs text-muted-foreground">
                    {formatMinor(wealthPoints[wealthPoints.length - 1].value - wealthPoints[0].value, cur, locale, {
                      showSign: true,
                    })}
                  </span>
                )}
              </div>
              {wealthPoints.length < 2 ? (
                <p className="py-6 text-sm text-muted-foreground">{t.analytics.noData}</p>
              ) : (
                <TrendChart kind="line" points={wealthPoints} axisLabel={compact} ariaLabel={t.analytics.wealthOverTime} />
              )}
            </GlassPanel>
            <GlassPanel className="space-y-4 lg:col-span-2">
              <div className="flex items-center gap-2">
                <Landmark className="h-4 w-4 text-primary" />
                <h2 className="text-base font-bold tracking-tight">{t.analytics.wealthSplit}</h2>
              </div>
              <div className="font-data text-2xl font-bold">{money(split.reduce((s, p) => s + p.minor, 0))}</div>
              <StackBar
                format={money}
                parts={split.map((p, i) => ({
                  key: p.key,
                  label: t.accounts.purposes[p.key],
                  minor: p.minor,
                  color: `var(--series-${i + 1})`,
                }))}
              />
            </GlassPanel>
          </div>

          {netWorths.length > 1 && (
            <GlassPanel variant="compact" className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <TrendingUp className="h-4 w-4 text-primary" />
                  <h2 className="text-sm font-bold tracking-tight">{t.phase25.totalNetWorth}</h2>
                </div>
                <Link to="/portfolio" className="text-xs font-semibold text-primary hover:underline">
                  {t.phase25.portfolioTitle} →
                </Link>
              </div>
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {netWorths.map((n) => (
                  <div key={n.currency} className="space-y-1 rounded-md border border-border/70 bg-muted/25 p-3">
                    <div className="font-data text-lg font-bold">{formatMinor(n.total_net_worth_minor, n.currency, locale)}</div>
                    <div className="flex items-center justify-between font-data text-xs text-muted-foreground">
                      <span>
                        {t.phase25.cashLiquidity}: {formatMinor(n.cash_balance_minor, n.currency, locale)}
                      </span>
                      <span>
                        {t.phase25.portfolioValue}: {formatMinor(n.portfolio_market_minor, n.currency, locale)}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            </GlassPanel>
          )}

          {/* 6 · Spending by category in the period */}
          <GlassPanel className="space-y-4">
            <div className="flex items-center gap-2">
              <PieChart className="h-4 w-4 text-primary" />
              <h2 className="text-base font-bold tracking-tight">{t.analytics.spendingByCategory}</h2>
            </div>
            {cats.length === 0 ? (
              <EmptyState icon={<PieChart className="h-5 w-5" />} title={t.analytics.noData} />
            ) : (
              <div className="grid gap-x-8 gap-y-1 lg:grid-cols-2">
                {cats.map((c) => {
                  const share = Math.round((c.totalMinor * 100) / catTotal);
                  return (
                    <button
                      key={c.key}
                      type="button"
                      onClick={() => showTrend(c.key)}
                      className="-mx-2 block rounded-md p-2 text-left transition-colors hover:bg-muted/40"
                    >
                      <div className="mb-1.5 flex items-center justify-between gap-2 text-sm">
                        <span className="truncate font-medium">{catName(c.key)}</span>
                        <span className="shrink-0 font-data font-semibold">
                          {money(c.totalMinor)} <span className="text-xs text-muted-foreground">({share} %)</span>
                        </span>
                      </div>
                      <ProgressMeter percent={share} tone="primary" />
                    </button>
                  );
                })}
              </div>
            )}
          </GlassPanel>

          {/* 7 · One category over time */}
          {allCats.length > 0 && trendKey !== undefined && (
            <div ref={trendRef} className="scroll-mt-24">
              <GlassPanel className="space-y-4">
                <div className="flex items-center gap-2">
                  <BarChart3 className="h-4 w-4 text-primary" />
                  <h2 className="text-base font-bold tracking-tight">{t.analytics.categoryTrend}</h2>
                </div>
                {/* Category chips (same as the app); the chosen one stays visible even outside the top 10 */}
                <div className="flex gap-2 overflow-x-auto pb-1 sm:flex-wrap" role="radiogroup" aria-label={t.analytics.categoryTrend}>
                  {[
                    ...allCats.slice(0, 10),
                    ...allCats.slice(10).filter((c) => c.key === trendKey),
                  ].map((c) => (
                    <button
                      key={c.key}
                      type="button"
                      role="radio"
                      aria-checked={c.key === trendKey}
                      onClick={() => setTrendCategory(c.key)}
                      className={`shrink-0 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${
                        c.key === trendKey
                          ? 'border-primary bg-primary text-primary-foreground'
                          : 'border-border bg-card text-muted-foreground hover:text-foreground'
                      }`}
                    >
                      {catName(c.key)}
                    </button>
                  ))}
                </div>
                <div className="grid grid-cols-3 gap-2 sm:gap-3">
                  <div className="rounded-md border border-border/70 bg-muted/25 p-3">
                    <div className="text-xs text-muted-foreground">{t.analytics.avgPerMonth}</div>
                    <div className="font-data text-sm font-bold sm:text-lg">{money(trendAvg)}</div>
                  </div>
                  <div className="rounded-md border border-border/70 bg-muted/25 p-3">
                    <div className="text-xs text-muted-foreground">{periodTitle}</div>
                    <div className="font-data text-sm font-bold sm:text-lg">{money(trendInPeriod)}</div>
                  </div>
                  <div className="rounded-md border border-border/70 bg-muted/25 p-3">
                    <div className="text-xs text-muted-foreground">{t.analytics.highestMonth}</div>
                    <div className="font-data text-sm font-bold sm:text-lg">{money(trendMax.minor)}</div>
                    {trendMax.month && <div className="text-xs text-muted-foreground">{monthName(trendMax.month, 'long')}</div>}
                  </div>
                </div>
                <TrendChart
                  kind="bar"
                  points={trend.map((p) => ({
                    label: monthName(p.month, 'short'),
                    value: p.minor,
                    title: `${monthName(p.month, 'long')}: ${money(p.minor)}`,
                  }))}
                  average={trendAvg}
                  averageLabel={`Ø ${money(trendAvg)}`}
                  axisLabel={compact}
                  ariaLabel={`${t.analytics.categoryTrend}: ${catName(trendKey)}`}
                />
              </GlassPanel>
            </div>
          )}

          {/* 8 · Budgets (running month) */}
          {budgets.length > 0 && (
            <GlassPanel className="space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <Gauge className="h-4 w-4 text-primary" />
                  <h2 className="text-base font-bold tracking-tight">{t.analytics.budgetsCurrent}</h2>
                </div>
                <Link to="/settings/rules" className="text-xs font-medium text-primary hover:underline">
                  {t.nav.settings}
                </Link>
              </div>
              <div className="grid gap-x-8 gap-y-3 lg:grid-cols-2">
                {budgets.map((b) => (
                  <div key={b.budget_id} className="space-y-1">
                    <div className="flex items-center justify-between gap-2 text-sm">
                      <span className="truncate font-medium">{translateCategoryName(b.category_name, locale)}</span>
                      <span className="shrink-0 font-data text-xs text-muted-foreground">
                        {formatMinor(b.spent_minor, b.currency, locale)} / {formatMinor(b.limit_minor, b.currency, locale)} (
                        {b.percent_used} %)
                      </span>
                    </div>
                    <ProgressMeter
                      percent={b.percent_used}
                      tone={b.status === 'exceeded' ? 'critical' : b.status === 'warning' ? 'warning' : 'positive'}
                    />
                  </div>
                ))}
              </div>
            </GlassPanel>
          )}

          {/* 9 + 10 · Persons (everyone only) and workspaces */}
          <div className="grid gap-6 lg:grid-cols-2">
            {!personFilter && (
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
                        className="space-y-1.5 rounded-md border border-border/70 bg-muted/25 p-3"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <PersonBadge name={row.person_id ? row.person_name : t.app.unassigned} isShared={row.is_shared} />
                          <span className="font-data text-sm font-bold">
                            {formatMinor(row.net_minor, row.currency, locale, { showSign: true })}
                          </span>
                        </div>
                        <div className="flex items-center justify-between font-data text-xs text-muted-foreground">
                          <span className="status-positive">+{formatMinor(row.inflow_minor, row.currency, locale)}</span>
                          <span className="status-critical">-{formatMinor(row.outflow_minor, row.currency, locale)}</span>
                          <span>
                            {t.analytics.balance}: {formatMinor(row.balance_minor, row.currency, locale)}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </GlassPanel>
            )}
            {wsComparison.length > 1 && (
              <GlassPanel className="space-y-4">
                <h2 className="text-base font-bold tracking-tight">{t.analytics.workspaceComparison}</h2>
                <div className="space-y-2.5">
                  {wsComparison.map((row) => (
                    <div
                      key={row.workspace.id}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border/70 bg-muted/25 p-3"
                    >
                      <div className="flex min-w-0 items-center gap-2">
                        <span className="truncate text-sm font-semibold">{row.workspace.name}</span>
                        <WorkspaceKindBadge
                          kind={row.workspace.kind}
                          label={t.workspaceKinds[row.workspace.kind] || row.workspace.kind}
                        />
                      </div>
                      <div className="space-y-0.5 text-right font-data text-xs">
                        <div className="text-sm font-bold">{formatMinor(row.balanceMinor, row.currency, locale)}</div>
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
            )}
          </div>
        </>
      )}
    </div>
  );
}

import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowRight,
  Landmark,
  PiggyBank,
  RefreshCw,
  Repeat,
  SlidersHorizontal,
  LifeBuoy,
} from 'lucide-react';
import {
  api,
  type Account,
  type BudgetStatus,
  type Category,
  type Connection,
  type ConsolidatedNetWorth,
  type Contract,
  type CurrencyForecast,
  type CurrencyNetWorth,
  type PriceIncreaseAlert,
  type Transaction,
  type MonthlyCashflowBucket,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { daysUntil, formatDate, formatMinor } from '../lib/money';
import { alertKey, DISMISSED_ALERTS_PREF } from '../lib/alerts';
import { PriceAlertCard } from '../components/PriceAlertCard';
import { ActivePersonChip } from '../components/Layout';
import { useAccess } from '../lib/access';
import { translateCategoryName } from '../lib/formatters';
import { isFoldedAccount } from '../lib/accounts';
import { countsForTotals, isIncome, monthlyMinor } from '../lib/contracts';
import { avgMonthlyOutflow, daysToMonthEnd, emergencyFundTenths, emergencyLevel } from '../lib/wealth';
import { AccountsPanel } from '../components/AccountsPanel';
import { TxRow } from '../components/TxRow';
import { isTransactionUnread, markTransactionRead, useTxSeen } from '../lib/txSeen';
import { CustomizeDashboard } from '../components/CustomizeDashboard';
import { usePersistentState } from '../lib/usePersistentState';
import {
  DEFAULT_DASH_LAYOUT,
  normaliseLayout,
  sectionRows,
  type DashCardId,
  type DashLayout,
  type DashSectionId,
} from '../lib/dashboardLayout';
import {
  ActionMenu, cn,
  Button,
  EmptyState,
  GlassPanel,
  ProgressMeter,
  SkeletonRows,
  StatCard,
  WorkspaceKindBadge,
} from '../components/ui';


export function DashboardPage() {
  const { activeWorkspace, persons, personFilter } = useAuth();
  const { edit, manage, share } = useAccess();
  const { locale, t } = useI18n();
  const navigate = useNavigate();

  const horizonDays = daysToMonthEnd(new Date());
  const [monthly, setMonthly] = useState<MonthlyCashflowBucket[]>([]);
  const [loading, setLoading] = useState(true);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [forecasts, setForecasts] = useState<CurrencyForecast[]>([]);
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [connections, setConnections] = useState<Connection[]>([]);
  const [priceAlerts, setPriceAlerts] = useState<PriceIncreaseAlert[]>([]);
  const [recentTxs, setRecentTxs] = useState<Transaction[]>([]);
  const [budgetStatuses, setBudgetStatuses] = useState<BudgetStatus[]>([]);
  const [netWorthList, setNetWorthList] = useState<CurrencyNetWorth[]>([]);
  const [consolidatedNW, setConsolidatedNW] = useState<ConsolidatedNetWorth | null>(null);
  const [refreshingFX, setRefreshingFX] = useState(false);
  const [mergeCount, setMergeCount] = useState(0);
  const [storedLayout, setLayout] = usePersistentState<DashLayout>('dashboard.layout', DEFAULT_DASH_LAYOUT);
  const layout = useMemo(() => normaliseLayout(storedLayout), [storedLayout]);
  const [customizing, setCustomizing] = useState(false);
  const txSeen = useTxSeen(activeWorkspace?.id);
  const [categories, setCategories] = useState<Category[]>([]);

  const loadData = useCallback(async () => {
    if (!activeWorkspace) return;
    setLoading(true);
    try {
      const wsId = activeWorkspace.id;
      const pid = personFilter || undefined;
      const [acctRes, fcRes, cRes, connRes, paRes, txRes, budRes, nwRes] = await Promise.all([
        api.listAccounts(wsId, pid),
        api.cashflowForecast(wsId, { horizon_days: horizonDays, person_id: pid }),
        api.listContracts(wsId, pid),
        share ? { connections: [] } : api.listConnections(wsId),
        api.priceIncreases(wsId, pid),
        api.listTransactions(wsId, { person_id: pid, limit: 8, offset: 0 }),
        share ? { statuses: [] } : api.budgetStatus(wsId, { person_id: pid }).catch(() => ({ statuses: [] })),
        api
          .netWorth(wsId, pid, activeWorkspace.default_currency || 'EUR')
          .catch(() => ({ net_worth: [], consolidated: undefined })),
      ]);
      api
        .cashflowAnalytics(wsId, { months: 4, person_id: pid })
        .then((r) => setMonthly(r.monthly || []))
        .catch(() => setMonthly([]));
      api
        .listCategories(wsId)
        .then((r) => setCategories(r.categories || []))
        .catch(() => setCategories([]));
      if (manage) {
        api
          .listMergeSuggestions(wsId)
          .then((r) => setMergeCount((r.suggestions || []).length))
          .catch(() => setMergeCount(0));
      } else setMergeCount(0);
      setAccounts(acctRes.accounts || []);
      setForecasts(fcRes.forecasts || []);
      setContracts(cRes.contracts || []);
      setConnections(connRes.connections || []);
      setPriceAlerts(paRes.alerts || []);
      setRecentTxs(txRes.transactions || []);
      setBudgetStatuses(budRes.statuses || []);
      setNetWorthList(nwRes.net_worth || []);
      setConsolidatedNW(nwRes.consolidated || null);
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace, horizonDays, personFilter, manage, share]);

  async function handleRefreshFX() {
    setRefreshingFX(true);
    try {
      await api.refreshFXRates();
      await loadData();
    } finally {
      setRefreshingFX(false);
    }
  }

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const [dismissedAlerts, setDismissedAlerts] = usePersistentState<string[]>(DISMISSED_ALERTS_PREF, []);
  const visibleAlerts = useMemo(
    () => priceAlerts.filter((a) => !dismissedAlerts.includes(alertKey(a))),
    [priceAlerts, dismissedAlerts]
  );

  const activeAccounts = useMemo(() => accounts.filter((a) => !isFoldedAccount(a)), [accounts]);
  const accountById = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const categoryById = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);

  const primaryForecast = forecasts[0];
  const cur = activeWorkspace?.default_currency || 'EUR';
  const activeContracts = useMemo(
    () => contracts.filter((c) => countsForTotals(c) && !isIncome(c)),
    [contracts]
  );
  const contractsMonthly = useMemo(
    () => activeContracts.filter((c) => c.currency === cur).reduce((s, c) => s + monthlyMinor(c), 0),
    [activeContracts, cur]
  );
  const ownNW = netWorthList.find((n) => n.currency === cur);
  const wealthMinor = consolidatedNW?.total_net_worth_minor ?? ownNW?.total_net_worth_minor ?? 0;
  const cashMinor = consolidatedNW?.cash_balance_minor ?? ownNW?.cash_balance_minor ?? 0;
  const depotMinor = consolidatedNW?.portfolio_market_minor ?? ownNW?.portfolio_market_minor ?? 0;
  const avgOutflow = useMemo(() => avgMonthlyOutflow(monthly, cur, new Date()), [monthly, cur]);
  const fundTenths = emergencyFundTenths(cashMinor, avgOutflow);

  const consentWarnings = useMemo(() => {
    return connections.filter((c) => {
      if (c.status === 'expired') return true;
      const d = daysUntil(c.consent_expires_at);
      return d !== null && d <= 14;
    });
  }, [connections]);

  if (!activeWorkspace) return null;

  const now = new Date();
  const monthKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
  const thisMonth = monthly.find((m) => m.month === monthKey && m.currency === cur);
  const spentMinor = Math.abs(thisMonth?.outflow_minor ?? 0);
  const freeMinor = primaryForecast?.free_to_spend_minor ?? 0;
  const spentRatio = spentMinor + Math.max(freeMinor, 0) === 0 ? 0 : spentMinor / (spentMinor + Math.max(freeMinor, 0));
  const monthLabel = now.toLocaleDateString(locale, { month: 'short' });
  const monthEnd = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  const savingsRate =
    thisMonth && thisMonth.inflow_minor > 0
      ? `${((thisMonth.net_minor / thisMonth.inflow_minor) * 100).toLocaleString(locale, { maximumFractionDigits: 1 })} %`
      : '—';

  const cardNodes: Record<DashCardId, ReactNode> = {
    free: (
      <Link
        to="/transactions"
        className="group block h-full rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <GlassPanel variant="featured" className="flex h-full flex-col justify-between gap-4 transition-colors group-hover:border-primary/50">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              {t.dashboard.freeUntil.replace('{date}', formatDate(monthEnd.toISOString(), locale))}
            </span>
            <span
              className={`rounded-full border px-2.5 py-0.5 text-xs font-semibold ${
                freeMinor >= 0 ? 'border-status-positive/40 status-positive' : 'border-status-critical/40 status-critical'
              }`}
            >
              {t.dashboard.daysLeft.replace('{n}', String(horizonDays))}
            </span>
          </div>
          <div className={`font-data text-4xl font-bold tracking-tight lg:text-5xl ${freeMinor < 0 ? 'status-critical' : ''}`}>
            {formatMinor(freeMinor, primaryForecast?.currency || cur, locale)}
          </div>
          <div className="space-y-2">
            <ProgressMeter percent={Math.round(spentRatio * 100)} tone="primary" />
            <div className="flex flex-wrap justify-between gap-2 text-xs text-muted-foreground">
              <span>
                {t.dashboard.spent} <span className="font-data text-foreground">{formatMinor(spentMinor, cur, locale)}</span>
              </span>
              <span>
                {t.dashboard.fixedOpen}{' '}
                <span className="font-data text-foreground">
                  {formatMinor(Math.abs(primaryForecast?.upcoming_fixed_minor ?? 0), cur, locale)}
                </span>
              </span>
            </div>
          </div>
        </GlassPanel>
      </Link>
    ),
    month: (
      <StatCard
        to="/analytics"
        label={t.dashboard.monthBalance.replace('{month}', monthLabel)}
        value={formatMinor(thisMonth?.net_minor ?? 0, cur, locale, { showSign: true })}
        subtext={t.dashboard.savingsRate.replace('{p}', savingsRate)}
        icon={<PiggyBank className="h-4 w-4" />}
        // Positive green, negative red, zero neutral: the same rule as the app.
        tone={(thisMonth?.net_minor ?? 0) < 0 ? 'critical' : (thisMonth?.net_minor ?? 0) > 0 ? 'positive' : 'default'}
      />
    ),
    wealth: (
      <StatCard
        to={depotMinor > 0 && !share ? '/portfolio' : '/analytics'}
        label={t.dashboard.wealth}
        value={formatMinor(wealthMinor, cur, locale)}
        subtext={
          depotMinor > 0
            ? t.dashboard.wealthSplit
                .replace('{cash}', formatMinor(cashMinor, cur, locale))
                .replace('{depot}', formatMinor(depotMinor, cur, locale))
            : `${activeAccounts.length} ${t.dashboard.accountsTitle}`
        }
        icon={<Landmark className="h-4 w-4" />}
      />
    ),
    emergency: (
      <StatCard
        to="/analytics"
        label={t.dashboard.emergencyFund}
        infoTip={t.dashboard.emergencyFundTip}
        value={
          fundTenths === null
            ? '—'
            : t.dashboard.emergencyMonths.replace(
                '{n}',
                (fundTenths / 10).toLocaleString(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
              )
        }
        subtext={
          avgOutflow > 0
            ? t.dashboard.emergencyCaption.replace('{avg}', formatMinor(avgOutflow, cur, locale))
            : t.dashboard.emergencyNoData
        }
        icon={<LifeBuoy className="h-4 w-4" />}
        // A number of months is no gain or loss: neutral, warning only when the fund is low (as in the app).
        tone={fundTenths !== null && emergencyLevel(fundTenths) === 'low' ? 'warning' : 'default'}
      />
    ),
    contracts: (
      <StatCard
        to="/contracts"
        label={t.dashboard.activeContracts}
        value={activeContracts.length}
        subtext={t.dashboard.contractsPerMonth.replace('{amount}', formatMinor(contractsMonthly, cur, locale))}
        icon={<Repeat className="h-4 w-4" />}
      />
    ),
  };
  const visibleCards = layout.cards.filter((id) => !layout.hiddenCards.includes(id));

  const budgetsPanel = budgetStatuses.length > 0 ? (
    <GlassPanel variant="compact" className="h-full space-y-3">
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
          {t.phase25.budgetsTitle}
        </span>
        <Link to="/settings/rules" className="text-xs font-medium text-primary hover:underline">
          {t.nav.settings}
        </Link>
      </div>
      <div className="space-y-2.5">
        {budgetStatuses.slice(0, 4).map((bs) => (
          <div key={bs.budget_id} className="space-y-1">
            <div className="flex items-center justify-between text-xs">
              <span className="font-medium truncate">
                {translateCategoryName(bs.category_name, locale)}
              </span>
              <span className="font-data text-muted-foreground">
                {formatMinor(bs.spent_minor, bs.currency, locale)} /{' '}
                {formatMinor(bs.limit_minor, bs.currency, locale)} ({bs.percent_used}%)
              </span>
            </div>
            <ProgressMeter
              percent={bs.percent_used}
              tone={bs.status === 'exceeded' ? 'critical' : bs.status === 'warning' ? 'warning' : 'positive'}
            />
          </div>
        ))}
      </div>
    </GlassPanel>
  ) : null;

  const sectionNodes: Record<DashSectionId, ReactNode> = {
    alerts: (
      (consentWarnings.length > 0 || visibleAlerts.length > 0) && (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {consentWarnings.map((conn) => {
            const left = daysUntil(conn.consent_expires_at);
            const expired = conn.status === 'expired' || (left !== null && left <= 0);
            return (
              <div
                key={conn.id}
                className="flex flex-col justify-between gap-2 rounded-xl border border-status-warning/40 bg-status-warning/10 p-3.5"
              >
                <div className="flex items-start gap-2.5 min-w-0">
                  <AlertTriangle className="h-4 w-4 shrink-0 status-warning mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-sm font-semibold truncate">{conn.name}</div>
                    <div className="text-xs text-muted-foreground">
                      {expired ? t.dashboard.consentExpired : t.dashboard.consentExpiring}
                      {' · '}
                      {!expired && left !== null
                        ? t.dashboard.consentDaysLeft.replace('{n}', String(left))
                        : conn.consent_expires_at
                          ? formatDate(conn.consent_expires_at, locale)
                          : ''}
                    </div>
                  </div>
                </div>
                {manage && <Link to={`/settings/connections?renew=${conn.id}`} className="self-start">
                  <Button size="sm" variant="outline" className="whitespace-nowrap border-status-warning/60 bg-status-warning/15 status-warning hover:bg-status-warning/25">
                    {t.dashboard.renewConsent}
                  </Button>
                </Link>}
              </div>
            );
          })}
          {visibleAlerts.slice(0, 2).map((a) => (
            <PriceAlertCard
              key={alertKey(a)}
              alert={a}
              onIgnore={() => setDismissedAlerts((prev) => [...prev, alertKey(a)])}
            />
          ))}
          {visibleAlerts.length > 2 && (
            <Link to="/contracts" className="text-xs font-medium text-primary hover:underline md:col-span-2 xl:col-span-3">
              {t.contracts.alertMore.replace('{n}', String(visibleAlerts.length - 2))}
            </Link>
          )}
        </div>
      )
    ),
    kpis: loading ? <SkeletonRows count={2} /> : (
      <div className="space-y-4">
        {/* Free to spend next to the budgets, the other cards in one row below */}
        {(visibleCards.includes('free') || budgetsPanel) && (
          <div className="grid gap-4 lg:grid-cols-2">
            {visibleCards.includes('free') && (
              <div className={budgetsPanel ? undefined : 'lg:col-span-2'}>{cardNodes.free}</div>
            )}
            {budgetsPanel && (
              <div className={visibleCards.includes('free') ? undefined : 'lg:col-span-2'}>{budgetsPanel}</div>
            )}
          </div>
        )}
        {visibleCards.some((id) => id !== 'free') && (
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {visibleCards
              .filter((id) => id !== 'free')
              .map((id) => (
                <div key={id}>{cardNodes[id]}</div>
              ))}
          </div>
        )}
      </div>
    ),
    wealth: (
      netWorthList.length > 1 && (
        <div className="grid gap-4">
          {netWorthList.length > 1 && (
            <GlassPanel variant="compact" className="space-y-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t.phase25.totalNetWorth}
                </span>
                <div className="flex items-center gap-2">
                  {netWorthList.length > 1 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={refreshingFX}
                      onClick={() => void handleRefreshFX()}
                      className="h-7 px-2 text-xs"
                    >
                      <RefreshCw className={`h-3 w-3 ${refreshingFX ? 'animate-spin' : ''}`} />
                      <span>{t.phase25.refreshFx}</span>
                    </Button>
                  )}
                  {!share && <Link to="/portfolio" className="text-xs font-medium text-primary hover:underline">
                    {t.nav.portfolio}
                  </Link>}
                </div>
              </div>
              {netWorthList.length > 1 && consolidatedNW && (
                <div className="rounded-md border border-primary/25 bg-primary/10 px-3 py-2 flex items-baseline justify-between gap-2">
                  <div>
                    <div className="text-[11px] font-semibold uppercase tracking-wider text-primary">
                      {t.phase25.consolidatedNetWorth}
                    </div>
                    <div className="font-data text-xl font-bold">
                      {formatMinor(consolidatedNW.total_net_worth_minor, consolidatedNW.target_currency, locale)}
                    </div>
                  </div>
                  {consolidatedNW.as_of_date && (
                    <span className="font-data text-[11px] text-muted-foreground">
                      ECB {consolidatedNW.as_of_date}
                    </span>
                  )}
                </div>
              )}
              {netWorthList.map((nw) => (
                <div key={nw.currency} className="flex items-baseline justify-between gap-2">
                  <span className="font-data text-xl font-bold">
                    {formatMinor(nw.total_net_worth_minor, nw.currency, locale)}
                  </span>
                  <span className="font-data text-xs text-muted-foreground">
                    Cash {formatMinor(nw.cash_balance_minor, nw.currency, locale)} + Depot{' '}
                    {formatMinor(nw.portfolio_market_minor, nw.currency, locale)}
                  </span>
                </div>
              ))}
            </GlassPanel>
          )}

        </div>
      )
    ),
    accounts: (
      <div className="space-y-3">
        {!loading && accounts.length === 0 ? (
            <EmptyState
              icon={<Landmark className="h-6 w-6" />}
              title={t.dashboard.accountsTitle}
              description={t.dashboard.noAccounts}
              action={
                manage && <div className="flex gap-2">
                  <Link to="/settings/connections">
                    <Button size="sm">{t.settings.tabs.connections}</Button>
                  </Link>
                  <Link to="/import">
                    <Button size="sm" variant="outline">
                      {t.nav.importMerge}
                    </Button>
                  </Link>
                </div>
              }
            />
          ) : (
            <AccountsPanel
              workspaceId={activeWorkspace.id}
              homeCurrency={activeWorkspace.default_currency || 'EUR'}
              accounts={accounts}
              persons={persons}
              mergeCount={mergeCount}
              onChanged={loadData}
            />
          )}
      </div>
    ),
    upcoming: (
      <div className="space-y-3">
        <div className="flex items-center justify-between">
            <h2 className="text-base font-bold tracking-tight">{t.dashboard.upcomingObligations}</h2>
            <Link to="/contracts" className="text-xs font-medium text-primary hover:underline">
              {t.dashboard.viewAll}
            </Link>
          </div>

          <GlassPanel className="space-y-3">
            {!primaryForecast || (primaryForecast.upcoming_obligations || []).length === 0 ? (
              <p className="text-sm text-muted-foreground">{t.dashboard.noObligations}</p>
            ) : (
              <ul className="divide-y divide-border">
                {primaryForecast.upcoming_obligations.slice(0, 8).map((ob, idx) => (
                  <li key={`${ob.contract_id || ob.provider_name}-${idx}`} className="py-2.5 first:pt-0 last:pb-0 flex items-center justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <div className="text-sm font-medium truncate">{ob.provider_name}</div>
                      <div className="text-xs font-data text-muted-foreground">
                        {formatDate(ob.due_date, locale)}
                      </div>
                    </div>
                    <span className="font-data text-sm font-semibold shrink-0">
                      -{formatMinor(ob.amount_minor, ob.currency, locale)}
                    </span>
                    {edit && ob.contract_id && activeWorkspace && (
                      <ActionMenu
                        label={`${ob.provider_name}: ${t.accounts.menu}`}
                        items={[
                          {
                            label: t.transactions.forecastWrong,
                            destructive: true,
                            onClick: () => {
                              void api
                                .updateContract(activeWorkspace.id, ob.contract_id!, { status: 'dismissed' })
                                .then(() => loadData());
                            },
                          },
                          {
                            label: t.transactions.forecastPause,
                            onClick: () => {
                              void api
                                .updateContract(activeWorkspace.id, ob.contract_id!, { status: 'paused' })
                                .then(() => loadData());
                            },
                          },
                          {
                            label: t.transactions.forecastOpenContract,
                            onClick: () => navigate('/contracts'),
                          },
                        ]}
                      />
                    )}
                  </li>
                ))}
              </ul>
            )}
          </GlassPanel>
      </div>
    ),
    recent: (
      <GlassPanel className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-bold tracking-tight">{t.dashboard.recentTransactions}</h2>
          <Link to="/transactions" className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline">
            <span>{t.dashboard.viewAll}</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </div>
        {recentTxs.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t.transactions.empty}</p>
        ) : (
          <ul className="divide-y divide-border/50">
            {recentTxs.map((tx) => {
              const unread = isTransactionUnread(tx, txSeen);
              return (
                <TxRow
                  key={tx.id}
                  tx={tx}
                  category={tx.category_id ? categoryById.get(tx.category_id) : undefined}
                  account={accountById.get(tx.account_id)}
                  unread={unread}
                  onClick={
                    activeWorkspace && unread
                      ? () => markTransactionRead(activeWorkspace.id, tx)
                      : undefined
                  }
                />
              );
            })}
          </ul>
        )}
      </GlassPanel>
    ),
  };
  const visibleSections = layout.order.filter((id) => !layout.hidden.includes(id) && Boolean(sectionNodes[id]));

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1 min-w-0">
          <div className="flex items-center gap-2.5 flex-wrap">
            <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{activeWorkspace.name}</h1>
            {!share && <WorkspaceKindBadge
              kind={activeWorkspace.kind}
              label={t.workspaceKinds[activeWorkspace.kind] || activeWorkspace.kind}
            />}
            <ActivePersonChip />
          </div>
          <p className="text-sm text-muted-foreground">{t.dashboard.title}</p>
        </div>

        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void loadData()} aria-label={t.app.refresh}>
            <RefreshCw className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">{t.app.refresh}</span>
          </Button>
          <Button variant="outline" size="sm" onClick={() => setCustomizing(true)} aria-label={t.dashboard.customize}>
            <SlidersHorizontal className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">{t.dashboard.customize}</span>
          </Button>
        </div>
      </div>

      {sectionRows(visibleSections).map((row) =>
        row.length === 2 ? (
          <div
            key={row.join('+')}
            className={`grid gap-6 ${row.includes('accounts') ? 'lg:grid-cols-5' : 'lg:grid-cols-2'}`}
          >
            {row.map((id) => (
              <div key={id} className={cn('min-w-0', row.includes('accounts') && (id === 'accounts' ? 'lg:col-span-3' : 'lg:col-span-2'))}>
                {sectionNodes[id]}
              </div>
            ))}
          </div>
        ) : (
          <div key={row[0]}>{sectionNodes[row[0]]}</div>
        )
      )}

      <CustomizeDashboard open={customizing} onClose={() => setCustomizing(false)} layout={layout} onChange={setLayout} />
    </div>
  );
}

import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertTriangle,
  ArrowRight,
  CalendarClock,
  CreditCard,
  Landmark,
  RefreshCw,
  Repeat,
  TrendingUp,
  Wallet,
} from 'lucide-react';
import {
  api,
  type Account,
  type BudgetStatus,
  type Connection,
  type ConsolidatedNetWorth,
  type Contract,
  type CurrencyForecast,
  type CurrencyNetWorth,
  type PriceIncreaseAlert,
  type Transaction,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { daysUntil, formatBpsPercent, formatDate, formatMinor } from '../lib/money';
import { translateCategoryName } from '../lib/formatters';
import {
  Button,
  EmptyState,
  GlassPanel,
  PersonBadge,
  ProgressMeter,
  Select,
  SkeletonRows,
  StatCard,
  StatusPill,
  WorkspaceKindBadge,
} from '../components/ui';

const HORIZONS = [7, 14, 30, 60, 90] as const;

export function DashboardPage() {
  const { activeWorkspace, persons } = useAuth();
  const { locale, t } = useI18n();

  const [horizonDays, setHorizonDays] = useState<number>(30);
  const [personFilter, setPersonFilter] = useState<string>('');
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
        api.listConnections(wsId),
        api.priceIncreases(wsId, pid),
        api.listTransactions(wsId, { person_id: pid, limit: 8, offset: 0 }),
        api.budgetStatus(wsId, { person_id: pid }).catch(() => ({ statuses: [] })),
        api
          .netWorth(wsId, pid, activeWorkspace.default_currency || 'EUR')
          .catch(() => ({ net_worth: [], consolidated: undefined })),
      ]);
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
  }, [activeWorkspace, horizonDays, personFilter]);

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

  // Reset person filter when switching workspaces.
  useEffect(() => {
    setPersonFilter('');
  }, [activeWorkspace?.id]);

  const personById = useMemo(() => {
    const m = new Map<string, { name: string; is_shared: boolean }>();
    for (const p of persons) m.set(p.id, { name: p.name, is_shared: p.is_shared });
    return m;
  }, [persons]);

  const primaryForecast = forecasts[0];
  const activeContractsCount = useMemo(
    () => contracts.filter((c) => c.status === 'active').length,
    [contracts]
  );

  const consentWarnings = useMemo(() => {
    return connections.filter((c) => {
      if (c.status === 'expired') return true;
      const d = daysUntil(c.consent_expires_at);
      return d !== null && d <= 14;
    });
  }, [connections]);

  async function handleAssignAccountPerson(accountId: string, newPersonId: string) {
    if (!activeWorkspace) return;
    await api.patchAccount(activeWorkspace.id, accountId, { person_id: newPersonId });
    await loadData();
  }

  if (!activeWorkspace) return null;

  return (
    <div className="space-y-6">
      {/* Page Header + Workspace & Person Filters */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
        <div className="space-y-1">
          <div className="flex items-center gap-2.5 flex-wrap">
            <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{activeWorkspace.name}</h1>
            <WorkspaceKindBadge
              kind={activeWorkspace.kind}
              label={t.workspaceKinds[activeWorkspace.kind] || activeWorkspace.kind}
            />
          </div>
          <p className="text-sm text-muted-foreground">{t.dashboard.title}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Horizon selector */}
          <div className="flex items-center rounded-md border border-border bg-card p-0.5">
            {HORIZONS.map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => setHorizonDays(d)}
                className={`rounded px-2.5 py-1 text-xs font-data font-semibold transition-colors ${
                  horizonDays === d
                    ? 'bg-primary text-primary-foreground'
                    : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {d}d
              </button>
            ))}
          </div>

          <Button variant="outline" size="sm" onClick={() => void loadData()} aria-label={t.app.refresh}>
            <RefreshCw className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">{t.app.refresh}</span>
          </Button>
        </div>
      </div>

      {/* Person Filter Pills */}
      {persons.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            {t.dashboard.personFilter}:
          </span>
          <button
            type="button"
            onClick={() => setPersonFilter('')}
            className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
              personFilter === ''
                ? 'border-primary bg-primary/15 text-primary'
                : 'border-border bg-card text-muted-foreground hover:text-foreground'
            }`}
          >
            {t.app.all}
          </button>
          {persons.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => setPersonFilter(p.id)}
              className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                personFilter === p.id
                  ? 'border-primary bg-primary/15 text-primary'
                  : 'border-border bg-card text-muted-foreground hover:text-foreground'
              }`}
            >
              {p.name}
            </button>
          ))}
        </div>
      )}

      {/* Alerts Strip: Consent Expiry & Price Hikes */}
      {(consentWarnings.length > 0 || priceAlerts.length > 0) && (
        <div className="grid gap-3 md:grid-cols-2">
          {consentWarnings.map((conn) => {
            const left = daysUntil(conn.consent_expires_at);
            const expired = conn.status === 'expired' || (left !== null && left <= 0);
            return (
              <GlassPanel
                key={conn.id}
                variant="compact"
                className="flex items-center justify-between gap-3 border-status-warning/40"
              >
                <div className="flex items-start gap-2.5 min-w-0">
                  <AlertTriangle className="h-4 w-4 shrink-0 status-warning mt-0.5" />
                  <div className="min-w-0">
                    <div className="text-sm font-semibold truncate">
                      {conn.name} — {expired ? t.dashboard.consentExpired : t.dashboard.consentExpiring}
                    </div>
                    <div className="text-xs text-muted-foreground font-data">
                      {conn.consent_expires_at ? formatDate(conn.consent_expires_at, locale) : ''}
                    </div>
                  </div>
                </div>
                <Link to={`/settings/connections?renew=${conn.id}`}>
                  <Button size="sm" variant="secondary">
                    {t.dashboard.renewConsent}
                  </Button>
                </Link>
              </GlassPanel>
            );
          })}

          {priceAlerts.length > 0 && (
            <GlassPanel
              variant="compact"
              className="flex items-center justify-between gap-3 border-status-critical/40"
            >
              <div className="flex items-start gap-2.5 min-w-0">
                <TrendingUp className="h-4 w-4 shrink-0 status-critical mt-0.5" />
                <div className="min-w-0">
                  <div className="text-sm font-semibold">
                    {t.dashboard.priceHikeBanner} ({priceAlerts.length})
                  </div>
                  <div className="text-xs text-muted-foreground font-data truncate">
                    {priceAlerts[0].provider_name}: {formatBpsPercent(priceAlerts[0].increase_bps, locale)} (
                    {formatMinor(priceAlerts[0].delta_minor, priceAlerts[0].currency, locale, { showSign: true })})
                  </div>
                </div>
              </div>
              <Link to="/contracts">
                <Button size="sm" variant="outline">
                  {t.dashboard.inspectContracts}
                </Button>
              </Link>
            </GlassPanel>
          )}
        </div>
      )}

      {/* KPI Cards */}
      {loading ? (
        <SkeletonRows count={2} />
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <StatCard
            featured
            label={t.dashboard.freeToSpend}
            value={
              primaryForecast
                ? formatMinor(primaryForecast.free_to_spend_minor, primaryForecast.currency, locale)
                : formatMinor(0, activeWorkspace.default_currency, locale)
            }
            subtext={`${t.dashboard.horizonLabel}: ${horizonDays} ${t.dashboard.days}`}
            icon={<Wallet className="h-4 w-4" />}
            tone={primaryForecast && primaryForecast.free_to_spend_minor < 0 ? 'critical' : 'positive'}
          />

          <StatCard
            label={t.dashboard.netLiquidity}
            value={
              forecasts.length > 0 ? (
                <div className="space-y-0.5">
                  {forecasts.map((f) => (
                    <div key={f.currency}>{formatMinor(f.current_balance_minor, f.currency, locale)}</div>
                  ))}
                </div>
              ) : (
                formatMinor(0, activeWorkspace.default_currency, locale)
              )
            }
            subtext={`${accounts.length} ${t.dashboard.accountsTitle}`}
            icon={<Landmark className="h-4 w-4" />}
          />

          <StatCard
            label={t.dashboard.upcomingFixed}
            value={
              primaryForecast
                ? formatMinor(primaryForecast.upcoming_fixed_minor, primaryForecast.currency, locale)
                : formatMinor(0, activeWorkspace.default_currency, locale)
            }
            subtext={`${primaryForecast?.upcoming_obligations?.length || 0} / ${horizonDays} ${t.dashboard.days}`}
            icon={<CalendarClock className="h-4 w-4" />}
            tone="warning"
          />

          <StatCard
            label={t.dashboard.activeContracts}
            value={activeContractsCount}
            subtext={`${connections.filter((c) => c.status === 'active').length} ${t.dashboard.syncStatus}`}
            icon={<Repeat className="h-4 w-4" />}
          />
        </div>
      )}

      {/* Optional Total Net Worth (Cash + Depot + Multi-Currency ECB FX) & Category Budgets Strip */}
      {(netWorthList.some((n) => n.holdings_count > 0) || netWorthList.length > 1 || budgetStatuses.length > 0) && (
        <div className="grid gap-4 lg:grid-cols-2">
          {(netWorthList.some((n) => n.holdings_count > 0) || netWorthList.length > 1) && (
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
                  <Link to="/portfolio" className="text-xs font-medium text-primary hover:underline">
                    {t.nav.portfolio}
                  </Link>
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

          {budgetStatuses.length > 0 && (
            <GlassPanel variant="compact" className="space-y-3">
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
          )}
        </div>
      )}

      {/* Accounts & Upcoming Obligations */}
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-base font-bold tracking-tight">{t.dashboard.accountsTitle}</h2>
            <Link to="/settings/connections" className="text-xs font-medium text-primary hover:underline">
              {t.nav.settings}
            </Link>
          </div>

          {!loading && accounts.length === 0 ? (
            <EmptyState
              icon={<Landmark className="h-6 w-6" />}
              title={t.dashboard.accountsTitle}
              description={t.dashboard.noAccounts}
              action={
                <div className="flex gap-2">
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
            <div className="grid gap-3 sm:grid-cols-2">
              {accounts.map((acc) => {
                const person = acc.person_id ? personById.get(acc.person_id) : null;
                return (
                  <GlassPanel key={acc.id} variant="compact" className="flex flex-col justify-between gap-3">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5">
                          <CreditCard className="h-3.5 w-3.5 text-primary shrink-0" />
                          <span className="font-semibold text-sm truncate">{acc.name}</span>
                        </div>
                        <div className="mt-0.5 font-data text-xs text-muted-foreground">
                          {acc.iban_masked || acc.account_type}
                        </div>
                      </div>
                      <StatusPill tone="neutral">{acc.account_type}</StatusPill>
                    </div>

                    <div className="flex items-end justify-between gap-2">
                      <div className="font-data text-xl font-bold">
                        {formatMinor(acc.balance_minor, acc.currency, locale)}
                      </div>
                      {persons.length > 0 && (
                        <Select
                          aria-label={t.dashboard.assignPerson}
                          value={acc.person_id || ''}
                          onChange={(e) => void handleAssignAccountPerson(acc.id, e.target.value)}
                          className="h-7 text-xs px-2"
                        >
                          <option value="">{t.app.unassigned}</option>
                          {persons.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                            </option>
                          ))}
                        </Select>
                      )}
                      {persons.length === 0 && person && (
                        <PersonBadge name={person.name} isShared={person.is_shared} />
                      )}
                    </div>
                  </GlassPanel>
                );
              })}
            </div>
          )}
        </div>

        {/* Upcoming Obligations */}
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
                    <div className="min-w-0">
                      <div className="text-sm font-medium truncate">{ob.provider_name}</div>
                      <div className="text-xs font-data text-muted-foreground">
                        {formatDate(ob.due_date, locale)}
                      </div>
                    </div>
                    <span className="font-data text-sm font-semibold status-warning shrink-0">
                      -{formatMinor(ob.amount_minor, ob.currency, locale)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </GlassPanel>
        </div>
      </div>

      {/* Recent Transactions */}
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
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border text-left text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                  <th className="py-2 pr-3">Date</th>
                  <th className="py-2 pr-3">Counterparty</th>
                  <th className="py-2 text-right">Amount</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border/60">
                {recentTxs.map((tx) => (
                  <tr key={tx.id} className="hover:bg-muted/40 transition-colors">
                    <td className="py-2.5 pr-3 font-data text-xs text-muted-foreground whitespace-nowrap">
                      {formatDate(tx.booking_date, locale)}
                    </td>
                    <td className="py-2.5 pr-3 min-w-0">
                      <div className="font-medium truncate max-w-[320px]">
                        {tx.counterparty_name || tx.remittance_info || '—'}
                      </div>
                      {tx.remittance_info && tx.counterparty_name && (
                        <div className="text-xs text-muted-foreground truncate max-w-[320px]">
                          {tx.remittance_info}
                        </div>
                      )}
                    </td>
                    <td
                      className={`py-2.5 text-right font-data font-semibold whitespace-nowrap ${
                        tx.amount_minor >= 0 ? 'status-positive' : 'text-foreground'
                      }`}
                    >
                      {formatMinor(tx.amount_minor, tx.currency, locale, { showSign: true })}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </GlassPanel>
    </div>
  );
}

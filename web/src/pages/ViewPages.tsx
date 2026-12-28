import { type ReactNode, useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ArrowLeftRight, CalendarClock, ExternalLink, Eye, Landmark, Layers, Pencil, Repeat, TrendingDown, TrendingUp } from 'lucide-react';
import {
  api,
  type Account,
  type CombinedView,
  type Transaction,
  type ViewAccount,
  type ViewContractList,
  type ViewSource,
  type ViewSummary,
  type ViewTransaction,
} from '../lib/api';
import { balanceSeries, monthKey } from '../lib/analytics';
import { accountTitle } from '../lib/accounts';
import { useAuth } from '../lib/auth';
import { translateCategoryName } from '../lib/formatters';
import { formatDate, formatMinor } from '../lib/money';
import { setPreference } from '../lib/preferences';
import { asCategory, sourceKind, sourceName, viewName } from '../lib/views';
import { useI18n } from '../i18n/context';
import { BankAvatar } from '../components/AccountsPanel';
import { FormError } from '../components/AuthShell';
import { CashflowBars, TrendChart } from '../components/charts';
import { SourceMark } from '../components/SourceMark';
import { TxIcon } from '../components/TxIcon';
import { TxRow } from '../components/TxRow';
import { ViewEditor } from '../components/ViewEditor';
import { ViewTransfers } from '../components/ViewTransfers';
import { Button, cn, EmptyState, GlassPanel, Input, Select, SkeletonRows, StatCard, StatusPill } from '../components/ui';

const PAGE_SIZE = 50;

/** Loads something for a view and forgets answers that arrive after the view changed. */
function useViewData<T>(load: () => Promise<T>, deps: unknown[]): { data: T | null; error: string; reload: () => void } {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  const [rev, setRev] = useState(0);
  useEffect(() => {
    let stale = false;
    setError('');
    load().then(
      (d) => !stale && setData(d),
      (err) => {
        if (stale) return;
        // Never keep showing what the server no longer answers.
        setData(null);
        setError(err instanceof Error ? err.message : String(err));
      }
    );
    return () => {
      stale = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, rev]);
  return { data, error, reload: useCallback(() => setRev((n) => n + 1), []) };
}

/** Title, read-only hint and the edit button, the same on every page of a view. */
function ViewFrame({ view, title, error, children }: { view: CombinedView; title: string; error?: string; children: ReactNode }) {
  const { t } = useI18n();
  const [editing, setEditing] = useState(false);
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <h1 className="truncate text-2xl font-bold tracking-tight">{title}</h1>
          <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
            <Eye className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            {t.view.readOnly}
          </p>
        </div>
        <Button variant="outline" onClick={() => setEditing(true)}>
          <Pencil className="h-4 w-4" />
          {t.view.edit}
        </Button>
      </div>
      <FormError>{error}</FormError>
      {view.sources.length === 0 ? (
        <EmptyState icon={<Layers className="h-5 w-5" />} title={t.view.empty} description={t.view.emptyHint} />
      ) : (
        children
      )}
      {editing && <ViewEditor view={view} onClose={() => setEditing(false)} />}
    </div>
  );
}

/** Which source a row comes from. */
function SourceLabel({ source }: { source?: ViewSource }) {
  const { t } = useI18n();
  if (!source) return null;
  const name = sourceName(source, t);
  return (
    <span className="inline-flex min-w-0 items-center gap-1" title={name}>
      <SourceMark kind={sourceKind(source)} size="xs" />
      <span className="truncate">{name}</span>
    </span>
  );
}

function useSources(view: CombinedView) {
  return useMemo(() => new Map(view.sources.map((s) => [s.id, s])), [view]);
}

/** What is left after the contracts due in the next 30 days. */
function ViewForecastCard({ view }: { view: CombinedView }) {
  const { t, locale } = useI18n();
  const { data, error } = useViewData(() => api.viewForecast(view.id, 30), [view]);
  const f = data?.forecast;
  const due = f?.upcoming_obligations ?? [];
  return (
    <GlassPanel className="space-y-3">
      <h2 className="flex items-center gap-2 text-base font-bold tracking-tight">
        <CalendarClock className="h-4 w-4 text-primary" aria-hidden="true" />
        {t.view.forecast}
      </h2>
      <FormError>{error}</FormError>
      {!f ? (
        !error && <SkeletonRows count={3} />
      ) : (
        <>
          <div>
            <p className="text-xs text-muted-foreground">{t.view.forecastFree}</p>
            <p className="font-data text-xl font-bold">{formatMinor(f.free_to_spend_minor, f.currency, locale)}</p>
            <p className="text-xs text-muted-foreground">{t.view.forecastHint}</p>
          </div>
          {due.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t.view.forecastNone}</p>
          ) : (
            <ul className="divide-y divide-border/50">
              {due.slice(0, 8).map((o, i) => (
                <li key={`${o.contract_id}-${i}`} className="flex min-h-10 items-center gap-3 text-sm">
                  <span className="min-w-0 flex-1 truncate">{o.provider_name}</span>
                  <span className="text-xs text-muted-foreground">{formatDate(o.due_date, locale)}</span>
                  <span className="font-data font-semibold">{formatMinor(-o.amount_minor, o.currency, locale)}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </GlassPanel>
  );
}

export function ViewOverviewPage({ view }: { view: CombinedView }) {
  const { t, locale } = useI18n();
  const [reviewing, setReviewing] = useState(false);
  const { data, error, reload } = useViewData<[ViewSummary, ViewAccount[]]>(
    async () => {
      const [s, a] = await Promise.all([api.viewSummary(view.id, 12), api.viewAccounts(view.id)]);
      return [s, a.accounts];
    },
    [view]
  );
  const cur = view.target_currency;
  const money = (minor: number) => formatMinor(minor, cur, locale);
  const compact = (minor: number) =>
    new Intl.NumberFormat(locale, { style: 'currency', currency: cur, maximumFractionDigits: 0 }).format(minor / 100);
  const monthName = (key: string, style: 'short' | 'long') =>
    new Date(Number(key.slice(0, 4)), Number(key.slice(5, 7)) - 1, 1).toLocaleDateString(locale, {
      month: style,
      ...(style === 'long' ? { year: 'numeric' } : {}),
    });
  const [summary, accounts] = data ?? [];
  // The summary was checked against the rights of this very moment, the saved view earlier.
  const now = summary ? { ...view, sources: summary.view.sources } : view;
  const month = monthKey(new Date());
  const current = summary?.monthly.find((m) => m.month === month);
  const bars = [...(summary?.monthly ?? [])]
    .sort((a, b) => a.month.localeCompare(b.month))
    .map((m) => ({
      key: m.month,
      label: monthName(m.month, 'short'),
      inflow: m.inflow_minor,
      outflow: m.outflow_minor,
      title: monthName(m.month, 'long'),
      active: true,
    }));
  const points = (summary ? balanceSeries(summary.balance_history, summary.monthly, cur) : []).map((p) => ({
    label: monthName(p.month, 'short'),
    value: p.minor,
    title: `${monthName(p.month, 'long')}: ${money(p.minor)}`,
  }));
  const spend = (summary?.by_category ?? []).filter((c) => c.month === month).sort((a, b) => b.outflow_minor - a.outflow_minor);
  const suggested = summary?.transfers.suggested ?? 0;

  return (
    <ViewFrame view={now} title={viewName(view, t)} error={error}>
      {!summary || !accounts ? (
        !error && <SkeletonRows count={6} />
      ) : (
        <>
          {suggested > 0 && (
            <div role="note" className="flex flex-wrap items-center gap-3 rounded-md border border-status-info/40 bg-status-info/10 px-3 py-2 text-sm">
              <ArrowLeftRight className="h-4 w-4 shrink-0 status-info" />
              <span className="min-w-0 flex-1">{suggested === 1 ? t.view.suggestOne : t.view.suggestMany.replace('{n}', String(suggested))}</span>
              <Button size="sm" onClick={() => setReviewing(true)}>
                {t.view.review}
              </Button>
            </div>
          )}
          <div className="grid gap-4 sm:grid-cols-3">
            <StatCard
              featured
              label={t.view.wealth}
              value={money(summary.net_worth.total_net_worth_minor)}
              subtext={summary.missing_currencies.length > 0 ? t.view.missing.replace('{list}', summary.missing_currencies.join(', ')) : undefined}
              icon={<Landmark className="h-4 w-4" />}
            />
            <StatCard
              label={t.analytics.inflow}
              value={money(current?.inflow_minor ?? 0)}
              subtext={t.view.thisMonth}
              tone="positive"
              icon={<TrendingUp className="h-4 w-4" />}
              to="/transactions?flow=income"
            />
            <StatCard
              label={t.analytics.outflow}
              value={money(current?.outflow_minor ?? 0)}
              subtext={t.view.thisMonth}
              icon={<TrendingDown className="h-4 w-4" />}
              to="/transactions?flow=expenses"
            />
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <GlassPanel className="space-y-4">
              <h2 className="text-base font-bold tracking-tight">{t.view.perSource}</h2>
              {summary.by_source.map((b) => {
                const src = now.sources.find((s) => s.id === b.source_id);
                return (
                  <section key={b.source_id} aria-label={sourceName(src, t)}>
                    <div className="flex items-center gap-3">
                      {src && <SourceMark kind={sourceKind(src)} size="sm" />}
                      <span className="min-w-0 flex-1 truncate text-sm font-bold">{sourceName(src, t)}</span>
                      <span className="font-data text-sm font-bold">{money(b.total_minor)}</span>
                    </div>
                    <ul className="mt-1 divide-y divide-border/50 pl-11">
                      {accounts
                        .filter((a) => a.source_id === b.source_id && !a.account.hidden)
                        .map(({ account: a }) => (
                          <li key={a.id}>
                            <Link to={`/transactions?account_id=${a.id}`} className="flex min-h-10 items-center gap-2 rounded-md text-sm hover:bg-muted/40">
                              <BankAvatar account={a} size="sm" />
                              <span className="min-w-0 flex-1 truncate">{accountTitle(a, t.accountTypes)}</span>
                              <span className="font-data">{formatMinor(a.balance_minor, a.currency, locale)}</span>
                            </Link>
                          </li>
                        ))}
                    </ul>
                  </section>
                );
              })}
            </GlassPanel>
            <GlassPanel className="space-y-3">
              <h2 className="text-base font-bold tracking-tight">{t.view.topCategories}</h2>
              {spend.length === 0 && <p className="text-sm text-muted-foreground">{t.analytics.noData}</p>}
              <ul className="divide-y divide-border/50">
                {spend.slice(0, 8).map((c) => (
                  <li key={c.category_id ?? ''}>
                    <Link
                      to={`/transactions?category=${encodeURIComponent(c.category_id ?? 'uncategorized')}`}
                      className="flex min-h-10 items-center gap-3 rounded-md text-sm hover:bg-muted/40"
                    >
                      <span className="min-w-0 flex-1 truncate">{c.category_id ? translateCategoryName(c.category_name, locale) : t.app.uncategorized}</span>
                      <span className="font-data font-semibold">{money(c.outflow_minor)}</span>
                    </Link>
                  </li>
                ))}
              </ul>
            </GlassPanel>
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <GlassPanel className="space-y-3">
              <h2 className="text-base font-bold tracking-tight">{t.analytics.monthlyCashflow}</h2>
              <CashflowBars
                bars={bars}
                axisLabel={compact}
                ariaLabel={t.analytics.monthlyCashflow}
                inflowLabel={t.analytics.inflow}
                outflowLabel={t.analytics.outflow}
              />
            </GlassPanel>
            <GlassPanel className="space-y-3">
              <h2 className="text-base font-bold tracking-tight">{t.view.overTime}</h2>
              {points.length > 1 ? (
                <TrendChart kind="line" points={points} axisLabel={compact} ariaLabel={t.view.overTime} />
              ) : (
                <p className="text-sm text-muted-foreground">{t.analytics.noData}</p>
              )}
            </GlassPanel>
          </div>
          <ViewForecastCard view={now} />
          <Button variant="ghost" onClick={() => setReviewing(true)}>
            <ArrowLeftRight className="h-4 w-4" />
            {t.view.transfers}
          </Button>
        </>
      )}
      {reviewing && <ViewTransfers view={now} onClose={() => setReviewing(false)} onChanged={reload} />}
    </ViewFrame>
  );
}

export function ViewTransactionsPage({ view }: { view: CombinedView }) {
  const { t, locale } = useI18n();
  const { setActiveWorkspaceId } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const sources = useSources(view);
  const [search, setSearch] = useState(params.get('search') ?? '');
  const [query, setQuery] = useState(search);
  const [sourceId, setSourceId] = useState('');
  const [accountId, setAccountId] = useState(params.get('account_id') ?? '');
  const [category, setCategory] = useState(params.get('category') ?? '');
  const [flow, setFlow] = useState(params.get('flow') ?? '');
  const [noTransfers, setNoTransfers] = useState(false);
  const [limit, setLimit] = useState(PAGE_SIZE);
  const [expanded, setExpanded] = useState('');
  useEffect(() => {
    const id = setTimeout(() => setQuery(search), 250);
    return () => clearTimeout(id);
  }, [search]);
  useEffect(() => setLimit(PAGE_SIZE), [query, sourceId, accountId, category, flow, noTransfers]);

  const { data: accounts } = useViewData(async () => (await api.viewAccounts(view.id)).accounts, [view]);
  const { data: summary } = useViewData(() => api.viewSummary(view.id, 24), [view]);
  // Pages are fetched one by one, but always all of them again: no gaps when access changes.
  const { data, error } = useViewData(async () => {
    const out: ViewTransaction[] = [];
    let total = 0;
    do {
      const page = await api.viewTransactions(view.id, {
        search: query || undefined,
        source_id: sourceId || undefined,
        account_id: accountId || undefined,
        category: category || undefined,
        flow: flow || undefined,
        exclude_transfers: noTransfers || undefined,
        limit: Math.min(500, limit - out.length),
        offset: out.length,
      });
      out.push(...page.transactions);
      total = page.total;
      if (page.transactions.length === 0) break;
    } while (out.length < limit && out.length < total);
    return { list: out, total };
  }, [view, query, sourceId, accountId, category, flow, noTransfers, limit]);

  const accountMap = useMemo(() => new Map<string, Account>((accounts ?? []).map((a) => [a.account.id, a.account])), [accounts]);
  const categories = useMemo(() => {
    const m = new Map<string, string>();
    for (const c of summary?.by_category ?? []) if (c.category_id) m.set(c.category_id, translateCategoryName(c.category_name, locale));
    if (category && category !== 'uncategorized' && !m.has(category)) m.set(category, category);
    return [...m].sort((a, b) => a[1].localeCompare(b[1], locale));
  }, [summary, locale, category]);

  /** Editing happens where the booking lives. */
  function openInSource(tx: Transaction, source: ViewSource) {
    const text = tx.counterparty_name || tx.remittance_info || '';
    setActiveWorkspaceId(source.id);
    // A person filter remembered there could hide the very booking.
    setPreference(`person.${source.id}`, '');
    navigate(`/transactions?${new URLSearchParams({ account_id: tx.account_id, search: text })}`);
  }

  return (
    <ViewFrame view={view} title={t.nav.transactions} error={error}>
      <GlassPanel variant="compact" className="flex flex-wrap items-center gap-2">
        <Input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={t.app.search}
          aria-label={t.app.search}
          className="min-w-40 flex-1"
        />
        <Select
          value={accountId ? `a:${accountId}` : sourceId}
          aria-label={t.view.source}
          onChange={(e) => {
            const v = e.target.value;
            setAccountId(v.startsWith('a:') ? v.slice(2) : '');
            setSourceId(v.startsWith('a:') ? '' : v);
          }}
        >
          <option value="">{t.view.allSources}</option>
          {view.sources.map((s) => (
            <optgroup key={s.id} label={sourceName(s, t)}>
              <option value={s.id}>{sourceName(s, t)}</option>
              {(accounts ?? [])
                .filter((a) => a.source_id === s.id)
                .map(({ account: a }) => (
                  <option key={a.id} value={`a:${a.id}`}>
                    {accountTitle(a, t.accountTypes)}
                  </option>
                ))}
            </optgroup>
          ))}
        </Select>
        <Select value={category} aria-label={t.view.allCategories} onChange={(e) => setCategory(e.target.value)}>
          <option value="">{t.view.allCategories}</option>
          <option value="uncategorized">{t.app.uncategorized}</option>
          {categories.map(([key, name]) => (
            <option key={key} value={key}>
              {name}
            </option>
          ))}
        </Select>
        <Select value={flow} aria-label={t.app.all} onChange={(e) => setFlow(e.target.value)}>
          <option value="">{t.app.all}</option>
          <option value="income">{t.analytics.inflow}</option>
          <option value="expenses">{t.analytics.outflow}</option>
        </Select>
        <label className="flex min-h-9 cursor-pointer items-center gap-2 text-sm">
          <input type="checkbox" className="h-4 w-4 accent-primary" checked={noTransfers} onChange={(e) => setNoTransfers(e.target.checked)} />
          {t.view.withoutTransfers}
        </label>
      </GlassPanel>
      {!data ? (
        !error && <SkeletonRows count={8} />
      ) : data.list.length === 0 ? (
        <EmptyState icon={<ArrowLeftRight className="h-5 w-5" />} title={t.view.noBookings} />
      ) : (
        <GlassPanel variant="compact">
          <p className="px-1 pb-1 text-xs text-muted-foreground">{t.view.bookings.replace('{n}', data.total.toLocaleString(locale))}</p>
          <ul className="divide-y divide-border/50">
            {data.list.map((x) => {
              const src = sources.get(x.source_id);
              const partner = x.partner && sources.get(x.partner.source_id);
              return (
                <TxRow
                  key={x.transaction.id}
                  tx={{ ...x.transaction, is_internal_transfer: x.transfer }}
                  category={asCategory(x.category)}
                  account={accountMap.get(x.transaction.account_id)}
                  mark={<SourceLabel source={src} />}
                  expanded={expanded === x.transaction.id}
                  onClick={() => setExpanded((id) => (id === x.transaction.id ? '' : x.transaction.id))}
                >
                  <div className="space-y-2 px-1 pb-3 pl-14 text-sm">
                    {x.transaction.remittance_info && <p className="break-words text-muted-foreground">{x.transaction.remittance_info}</p>}
                    {partner && (
                      <p className="flex flex-wrap items-center gap-1.5 text-xs">
                        <ArrowLeftRight className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                        {t.view.transfer}: <SourceLabel source={partner} />
                        <span className="text-muted-foreground">({t.view.reason[x.partner!.reason]})</span>
                      </p>
                    )}
                    {src && (
                      <Button size="sm" variant="outline" onClick={() => openInSource(x.transaction, src)}>
                        <ExternalLink className="h-3.5 w-3.5" />
                        {t.view.openIn.replace('{name}', sourceName(src, t))}
                      </Button>
                    )}
                  </div>
                </TxRow>
              );
            })}
          </ul>
          {data.list.length < data.total && (
            <Button variant="outline" className="mt-3 w-full" onClick={() => setLimit((n) => n + PAGE_SIZE)}>
              {t.view.more}
            </Button>
          )}
        </GlassPanel>
      )}
    </ViewFrame>
  );
}

export function ViewContractsPage({ view }: { view: CombinedView }) {
  const { t, locale } = useI18n();
  const sources = useSources(view);
  const { data, error } = useViewData<ViewContractList>(() => api.viewContracts(view.id), [view]);
  const money = (minor: number) => formatMinor(minor, view.target_currency, locale);
  const list = (data?.contracts ?? [])
    .filter((c) => c.contract.status !== 'dismissed' && c.contract.status !== 'cancelled')
    .sort((a, b) => Number(a.transfer) - Number(b.transfer) || b.monthly_minor - a.monthly_minor);
  return (
    <ViewFrame view={view} title={t.nav.contracts} error={error}>
      {!data ? (
        !error && <SkeletonRows count={6} />
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <StatCard
              label={t.view.monthlyCosts}
              value={money(data.monthly_expenses_minor)}
              subtext={data.missing_currencies.length > 0 ? t.view.missing.replace('{list}', data.missing_currencies.join(', ')) : undefined}
              icon={<Repeat className="h-4 w-4" />}
            />
            <StatCard label={t.view.monthlyIncome} value={money(data.monthly_income_minor)} tone="positive" icon={<TrendingUp className="h-4 w-4" />} />
          </div>
          {list.length === 0 ? (
            <EmptyState icon={<Repeat className="h-5 w-5" />} title={t.view.noContracts} />
          ) : (
            <GlassPanel variant="compact">
              <ul className="divide-y divide-border/50">
                {list.map(({ source_id, contract: c, category, monthly_minor, transfer }) => (
                  <li key={c.id} className="flex items-center gap-3 py-2.5">
                    <TxIcon
                      tx={{
                        amount_minor: c.kind === 'income' ? 1 : -1,
                        is_internal_transfer: transfer,
                        remittance_info: '',
                        counterparty_name: c.provider_name,
                        merchant_logo: c.merchant_logo,
                      }}
                      category={asCategory(category)}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-sm font-semibold">{c.name}</span>
                        {transfer && <StatusPill tone="info">{t.view.transfer}</StatusPill>}
                        {c.status === 'paused' && <StatusPill tone="warning">{t.contracts.statusPaused}</StatusPill>}
                        {c.lapsed && <StatusPill tone="neutral">{t.contracts.lapsed}</StatusPill>}
                      </div>
                      <div className="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
                        <SourceLabel source={sources.get(source_id)} />
                        {category && <span className="truncate">{translateCategoryName(category.name, locale)}</span>}
                        {c.next_due_date && <span className="font-data">{formatDate(c.next_due_date, locale)}</span>}
                      </div>
                    </div>
                    <div className="shrink-0 text-right font-data">
                      <div className={cn('text-sm font-bold', c.kind === 'income' && 'status-positive')}>
                        {formatMinor(c.amount_minor, c.currency, locale)}
                      </div>
                      <div className="text-[11px] text-muted-foreground">{t.view.perMonth.replace('{amount}', money(monthly_minor))}</div>
                    </div>
                  </li>
                ))}
              </ul>
            </GlassPanel>
          )}
        </>
      )}
    </ViewFrame>
  );
}

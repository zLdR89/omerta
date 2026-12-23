import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowLeftRight,
  CheckCheck,
  Search,
  Sparkles,
  StickyNote,
  Wand2,
  Repeat,
  X,
} from 'lucide-react';
import {
  api,
  type Account,
  type BatchCategorySuggestion,
  type Category,
  type CurrencyForecast,
  type Transaction,
} from '../lib/api';
import { useAccess } from '../lib/access';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatDate, formatMinor } from '../lib/money';
import { formatAccountLabel, translateCategoryName } from '../lib/formatters';
import { accountTitle } from '../lib/accounts';
import { BankAvatar } from '../components/AccountsPanel';
import { TxIcon } from '../components/TxIcon';
import { ContractFromTxModal } from '../components/ContractFromTxModal';
import { DuplicateActions, DuplicatePill, TxNote, TxRow } from '../components/TxRow';
import { ActivePersonChip } from '../components/Layout';
import { buildTxSections, forecastItems, horizonDaysFor, type TxSection } from '../lib/txSections';
import {
  ensureTxSeenInitialized,
  isTransactionUnread,
  markAllTransactionsRead,
  markTransactionRead,
  useTxSeen,
} from '../lib/txSeen';
import {
  ActionMenu,
  Button,
  EmptyState,
  GlassPanel,
  Input,
  Modal,
  Select,
  SkeletonRows,
  StatusPill,
  Textarea,
} from '../components/ui';

const PAGE_SIZE = 50;

export function TransactionsPage() {
  const { activeWorkspace, persons, systemStatus, personFilter } = useAuth();
  const { edit, editBooking } = useAccess();
  const { locale, t } = useI18n();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const [forecastRev, setForecastRev] = useState(0);

  const [searchInput, setSearchInput] = useState(searchParams.get('search') || '');
  const [debouncedSearch, setDebouncedSearch] = useState(searchInput);
  const [accountId, setAccountId] = useState(searchParams.get('account_id') || '');
  const [categoryId, setCategoryId] = useState(searchParams.get('category_id') || '');
  const [contractId] = useState(searchParams.get('contract_id') || '');
  // Hidden duplicates view (?duplicates=only): bookings another source already holds.
  const [dupMode, setDupMode] = useState(searchParams.get('duplicates') === 'only');
  const personId = personFilter;
  const [fromDate, setFromDate] = useState('');
  const [toDate, setToDate] = useState('');
  const [excludeTransfers, setExcludeTransfers] = useState(false);
  // Quick filters like the app: all, expenses, income, uncategorized (one at a time).
  const [flow, setFlow] = useState<'' | 'income' | 'expenses'>(() => {
    const f = searchParams.get('flow');
    return f === 'income' || f === 'expenses' ? f : '';
  });
  const [uncategorizedCount, setUncategorizedCount] = useState(0);
  const [page, setPage] = useState(0);

  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [forecastMonths, setForecastMonths] = useState(0);
  const [forecast, setForecast] = useState<CurrencyForecast | undefined>(undefined);
  const sentinel = useRef<HTMLDivElement>(null);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [total, setTotal] = useState(0);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [aiBusyTx, setAiBusyTx] = useState<string | null>(null);
  const [batchOpen, setBatchOpen] = useState(false);
  const [batchLoading, setBatchLoading] = useState(false);
  const [batchItems, setBatchItems] = useState<BatchCategorySuggestion[]>([]);
  const [batchSelected, setBatchSelected] = useState<Record<string, boolean>>({});
  const [banner, setBanner] = useState<string>('');

  // Rule-from-transaction modal state
  const [ruleModalTx, setRuleModalTx] = useState<Transaction | null>(null);
  const [contractTx, setContractTx] = useState<Transaction | null>(null);
  const [noteEdit, setNoteEdit] = useState<{ id: string; text: string } | null>(null);
  const [ruleName, setRuleName] = useState('');
  const [ruleCp, setRuleCp] = useState('');
  const [ruleRemit, setRuleRemit] = useState('');
  const [ruleDirection, setRuleDirection] = useState<'' | 'debit' | 'credit'>('');
  const [ruleCategoryId, setRuleCategoryId] = useState('');
  const [ruleRenameCp, setRuleRenameCp] = useState('');
  const [ruleApplyNow, setRuleApplyNow] = useState(true);
  const [ruleSaving, setRuleSaving] = useState(false);

  useEffect(() => {
    if (!activeWorkspace) return;
    api
      .listTransactions(activeWorkspace.id, { category_id: 'uncategorized', exclude_transfers: true, person_id: personId || undefined, limit: 1 })
      .then((r) => setUncategorizedCount(r.total ?? 0))
      .catch(() => setUncategorizedCount(0));
  }, [activeWorkspace, personId, transactions]);

  useEffect(() => {
    const id = setTimeout(() => {
      setDebouncedSearch(searchInput);
      setPage(0);
    }, 250);
    return () => clearTimeout(id);
  }, [searchInput]);

  // A new person filter starts the list from the top again.
  useEffect(() => setPage(0), [personFilter]);

  useEffect(() => {
    if (!activeWorkspace) return;
    void Promise.all([
      api.listAccounts(activeWorkspace.id),
      api.listCategories(activeWorkspace.id),
    ]).then(([aRes, cRes]) => {
      setAccounts(aRes.accounts || []);
      setCategories(cRes.categories || []);
    });
  }, [activeWorkspace]);

  const loadTransactions = useCallback(async () => {
    if (!activeWorkspace) return;
    if (page === 0) setLoading(true);
    else setLoadingMore(true);
    try {
      const res = await api.listTransactions(activeWorkspace.id, {
        account_id: accountId || undefined,
        category_id: categoryId || undefined,
        contract_id: contractId || undefined,
        person_id: personId || undefined,
        from: fromDate || undefined,
        to: toDate || undefined,
        search: debouncedSearch || undefined,
        exclude_transfers: excludeTransfers || undefined,
        flow: flow || undefined,
        duplicates: dupMode ? 'only' : undefined,
        limit: PAGE_SIZE,
        offset: page * PAGE_SIZE,
      });
      const rows = res.transactions || [];
      // Page 0 replaces the list, later pages append while scrolling.
      setTransactions((prev) => (page === 0 ? rows : [...prev, ...rows.filter((r) => !prev.some((p) => p.id === r.id))]));
      setTotal(res.total ?? rows.length);
    } finally {
      setLoading(false);
      setLoadingMore(false);
    }
  }, [activeWorkspace, accountId, categoryId, contractId, personId, fromDate, toDate, debouncedSearch, excludeTransfers, flow, dupMode, page]);

  useEffect(() => {
    void loadTransactions();
  }, [loadTransactions]);

  // Forecast for the booking list: this month, extendable month by month (up to 12).
  useEffect(() => {
    if (!activeWorkspace) return;
    let cancelled = false;
    void api
      .cashflowForecast(activeWorkspace.id, {
        horizon_days: horizonDaysFor(forecastMonths, new Date()),
        person_id: personFilter || undefined,
      })
      .then((r) => {
        if (cancelled) return;
        const cur = (activeWorkspace.default_currency || 'EUR').toUpperCase();
        setForecast((r.forecasts || []).find((f) => f.currency === cur) || r.forecasts?.[0]);
      })
      .catch(() => !cancelled && setForecast(undefined));
    return () => {
      cancelled = true;
    };
  }, [activeWorkspace, forecastMonths, personFilter, forecastRev]);

  async function handleForecastContractStatus(contractId: string, status: 'dismissed' | 'paused') {
    if (!activeWorkspace) return;
    await api.updateContract(activeWorkspace.id, contractId, { status });
    setForecastRev((n) => n + 1);
  }

  // Next page when the end of the list scrolls into view.
  useEffect(() => {
    const el = sentinel.current;
    if (!el || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(
      ([e]) => {
        if (e.isIntersecting && !loading && !loadingMore && transactions.length < total) setPage((p) => p + 1);
      },
      { rootMargin: '400px' }
    );
    io.observe(el);
    return () => io.disconnect();
  }, [loading, loadingMore, transactions.length, total]);

  const categoryMap = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);
  const [expandedTx, setExpandedTx] = useState<string | null>(null);

  const accountMap = useMemo(() => {
    const m = new Map<string, Account>();
    for (const a of accounts) m.set(a.id, a);
    return m;
  }, [accounts]);

  async function handlePatch(
    txId: string,
    patch: { category_id?: string; person_id?: string; is_internal_transfer?: boolean; note?: string }
  ) {
    if (!activeWorkspace) return;
    try {
      const updated = await api.patchTransaction(activeWorkspace.id, txId, patch);
      markTransactionRead(activeWorkspace.id, updated);
      setTransactions((prev) => prev.map((tx) => (tx.id === txId ? updated : tx)));
    } catch (err) {
      setBanner(err instanceof Error ? err.message : String(err));
    }
  }

  /** Decision on a possible duplicate; a booking that gets hidden leaves the list. */
  async function handleDuplicate(tx: Transaction, action: 'confirm' | 'keep') {
    if (!activeWorkspace) return;
    const updated = await api.decideDuplicate(activeWorkspace.id, tx.id, action);
    const leaves = dupMode ? !updated.duplicate_of : action === 'confirm';
    setTransactions((prev) => (leaves ? prev.filter((x) => x.id !== tx.id) : prev.map((x) => (x.id === tx.id ? updated : x))));
    if (leaves) setTotal((n) => Math.max(0, n - 1));
  }

  async function handleAISuggest(tx: Transaction) {
    if (!activeWorkspace) return;
    setAiBusyTx(tx.id);
    try {
      const sugg = await api.suggestCategory(activeWorkspace.id, tx.id);
      const matched = categories.find((c) => c.name.toLowerCase() === sugg.category_name.toLowerCase());
      const targetCatId = sugg.category_id || matched?.id;
      if (targetCatId) {
        await handlePatch(tx.id, { category_id: targetCatId });
        setBanner(`${translateCategoryName(sugg.category_name, locale)} (${sugg.confidence}%)`);
      }
    } catch (err) {
      setBanner(err instanceof Error ? err.message : 'AI suggestion unavailable');
    } finally {
      setAiBusyTx(null);
    }
  }

  async function openAIBatchModal() {
    if (!activeWorkspace) return;
    setBatchOpen(true);
    setBatchLoading(true);
    try {
      const res = await api.suggestCategoriesBatch(activeWorkspace.id, 15);
      const list = res.suggestions || [];
      setBatchItems(list);
      const sel: Record<string, boolean> = {};
      for (const item of list) {
        if (item.category_id) sel[item.transaction_id] = true;
      }
      setBatchSelected(sel);
    } catch (err) {
      setBatchOpen(false);
      setBanner(err instanceof Error ? err.message : 'AI suggestion unavailable');
    } finally {
      setBatchLoading(false);
    }
  }

  async function applyBatchSuggestions() {
    if (!activeWorkspace) return;
    let applied = 0;
    for (const item of batchItems) {
      if (batchSelected[item.transaction_id] && item.category_id) {
        await api.patchTransaction(activeWorkspace.id, item.transaction_id, { category_id: item.category_id });
        applied++;
      }
    }
    setBatchOpen(false);
    setBanner(`${applied} transactions categorized.`);
    await loadTransactions();
  }

  function openRuleModal(tx: Transaction) {
    setRuleModalTx(tx);
    const cp = tx.counterparty_name || '';
    setRuleName(cp ? `Rule: ${cp}` : 'New Transaction Rule');
    setRuleCp(cp);
    setRuleRemit(cp ? '' : (tx.remittance_info || '').slice(0, 40));
    setRuleDirection(tx.amount_minor < 0 ? 'debit' : tx.amount_minor > 0 ? 'credit' : '');
    setRuleCategoryId(tx.category_id || '');
    setRuleRenameCp('');
    setRuleApplyNow(true);
  }

  async function handleSaveRule(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace) return;
    setRuleSaving(true);
    try {
      await api.createRule(activeWorkspace.id, {
        name: ruleName.trim() || 'Transaction Rule',
        priority: 50,
        enabled: true,
        match_conditions: {
          ...(ruleCp.trim() ? { counterparty_contains: ruleCp.trim() } : {}),
          ...(ruleRemit.trim() ? { remittance_contains: ruleRemit.trim() } : {}),
          ...(ruleDirection ? { direction: ruleDirection } : {}),
        },
        actions: {
          ...(ruleCategoryId ? { assign_category_id: ruleCategoryId } : {}),
          ...(ruleRenameCp.trim() ? { rename_counterparty: ruleRenameCp.trim() } : {}),
        },
      });
      if (ruleApplyNow) {
        const res = await api.applyRules(activeWorkspace.id);
        setBanner(`${t.settings.rules.appliedResult} ${res.transactions_updated}`);
      }
      setRuleModalTx(null);
      await loadTransactions();
    } finally {
      setRuleSaving(false);
    }
  }

  const now = new Date();
  // A running balance and the forecast only make sense for the complete list of one currency.
  const unfiltered = !debouncedSearch && !categoryId && !contractId && !fromDate && !toDate && !excludeTransfers && !flow && !dupMode;
  const scope = accountId ? accounts.filter((a) => a.id === accountId) : accounts;
  const currencies = new Set(scope.map((a) => a.currency.toUpperCase()));
  const balanceOk =
    unfiltered &&
    !personFilter &&
    scope.length > 0 &&
    currencies.size === 1 &&
    transactions.every((tx) => currencies.has(tx.currency.toUpperCase()));
  const balance = balanceOk ? scope.reduce((s, a) => s + a.balance_minor, 0) : null;
  const showForecast = unfiltered && !accountId;
  const items = showForecast ? forecastItems(forecast, now, forecastMonths) : [];
  const sections = buildTxSections(transactions, balance, items);
  const listCurrency = [...currencies][0] || activeWorkspace?.default_currency || 'EUR';
  const monthLong = (key: string) =>
    new Date(Number(key.slice(0, 4)), Number(key.slice(5, 7)) - 1, 1).toLocaleDateString(locale, { month: 'long', year: 'numeric' });
  const nextForecastMonth = new Date(now.getFullYear(), now.getMonth() + 1 + forecastMonths, 1);
  const sectionTitle = (sec: TxSection) => {
    if (sec.kind === 'pending') return t.transactions.pendingSection;
    if (sec.kind === 'forecast') {
      const thisMonth = sec.month === `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
      return thisMonth
        ? t.transactions.forecastUntil.replace(
            '{date}',
            formatDate(new Date(now.getFullYear(), now.getMonth() + 1, 0).toISOString(), locale)
          )
        : t.transactions.forecastMonth.replace('{month}', monthLong(sec.month));
    }
    return formatDate(`${sec.day}T12:00:00Z`, locale);
  };
  const sectionKey = (sec: TxSection) => (sec.kind === 'forecast' ? `f-${sec.month}` : sec.kind === 'pending' ? 'pending' : `d-${sec.day}`);
  const colCount = persons.length > 0 ? 6 : 5;
  // Day balances make no sense for hidden duplicates (they never moved the balance).
  const balanceText = (v: number | null) => (v === null || dupMode ? '' : formatMinor(v, listCurrency, locale));

  const txSeen = useTxSeen(activeWorkspace?.id);
  useEffect(() => {
    if (activeWorkspace && !loading && transactions.length > 0 && !txSeen) {
      ensureTxSeenInitialized(activeWorkspace.id, transactions);
    }
  }, [activeWorkspace, loading, transactions, txSeen]);
  const unreadCount = useMemo(
    () => (txSeen ? transactions.filter((tx) => isTransactionUnread(tx, txSeen)).length : 0),
    [transactions, txSeen]
  );

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.transactions.title}</h1>
            <ActivePersonChip />
          </div>
          <p className="text-sm text-muted-foreground">{t.transactions.subtitle}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {unreadCount > 0 && activeWorkspace && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                markAllTransactionsRead(activeWorkspace.id, transactions);
                setBanner(t.transactions.markedAllRead);
              }}
            >
              <CheckCheck className="h-4 w-4 text-primary" />
              <span>{t.transactions.markAllRead}</span>
            </Button>
          )}
          {edit && systemStatus?.ai_enabled && (
            <Button variant="secondary" size="sm" onClick={() => void openAIBatchModal()}>
              <Sparkles className="h-4 w-4" />
              <span>{t.phase25.aiBatchSuggest}</span>
            </Button>
          )}
        </div>
      </div>

      {banner && (
        <div className="flex items-center justify-between rounded-md border border-status-positive/30 bg-status-positive/10 px-4 py-2 text-sm status-positive">
          <span>{banner}</span>
          <button type="button" onClick={() => setBanner('')} className="text-xs underline">
            {t.app.close}
          </button>
        </div>
      )}

      {dupMode && (
        <GlassPanel variant="compact" className="flex flex-wrap items-center gap-3">
          <div className="min-w-0 flex-1">
            <div className="text-sm font-semibold">{t.transactions.duplicatesTitle}</div>
            <div className="text-xs text-muted-foreground">{t.transactions.duplicatesHint}</div>
          </div>
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setDupMode(false);
              setPage(0);
            }}
          >
            {t.transactions.allBookings}
          </Button>
        </GlassPanel>
      )}

      {accountId && accountMap.get(accountId) && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">{t.accounts.filteredBy}:</span>
          <button
            type="button"
            onClick={() => {
              setAccountId('');
              setPage(0);
            }}
            aria-label={t.accounts.clearFilter}
            className="inline-flex items-center gap-2 rounded-full border border-primary/40 bg-primary/10 py-1 pl-1 pr-3 text-xs font-semibold hover:bg-primary/20"
          >
            <BankAvatar account={accountMap.get(accountId)!} size="sm" />
            <span>{formatAccountLabel(accountMap.get(accountId)!, t.accountTypes)}</span>
            <X className="h-3.5 w-3.5" />
          </button>
          {(() => {
            const hidden = (accountMap.get(accountId)!.linked_sources || []).reduce((n, src) => n + src.hidden_duplicates, 0);
            return hidden > 0 && !dupMode ? (
              <button
                type="button"
                onClick={() => {
                  setDupMode(true);
                  setPage(0);
                }}
                className="text-xs font-medium text-primary hover:underline"
              >
                {t.accounts.hiddenDuplicates.replace('{count}', String(hidden))}
              </button>
            ) : null;
          })()}
        </div>
      )}

      {/* Filter Bar */}
      <GlassPanel variant="compact" className="space-y-3">
        <div role="group" aria-label={t.transactions.quickFilters} className="flex flex-wrap gap-2">
          {(['all', 'expenses', 'income', 'uncategorized'] as const).map((k) => {
            const active =
              k === 'uncategorized'
                ? categoryId === 'uncategorized'
                : k === 'all'
                  ? !flow && categoryId !== 'uncategorized'
                  : flow === k && categoryId !== 'uncategorized';
            const label = {
              all: t.transactions.quickAll,
              expenses: t.transactions.quickExpenses,
              income: t.transactions.quickIncome,
              uncategorized: t.transactions.quickUncategorized,
            }[k];
            return (
              <button
                key={k}
                type="button"
                aria-pressed={active}
                onClick={() => {
                  setFlow(k === 'expenses' || k === 'income' ? k : '');
                  if (k === 'uncategorized') setCategoryId('uncategorized');
                  else if (categoryId === 'uncategorized') setCategoryId('');
                  setPage(0);
                }}
                className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-semibold transition-colors ${
                  active
                    ? 'border-primary bg-primary text-primary-foreground'
                    : 'border-border text-muted-foreground hover:border-primary/50 hover:text-foreground'
                }`}
              >
                {label}
                {k === 'uncategorized' && uncategorizedCount > 0 && (
                  <span className={`font-data ${active ? '' : 'status-warning'}`}>{uncategorizedCount}</span>
                )}
              </button>
            );
          })}
        </div>
        <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-6">
          <div className="relative sm:col-span-2">
            <Search className="pointer-events-none absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
            <Input
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder={t.transactions.searchPlaceholder}
              className="pl-9"
            />
          </div>

          <Select
            aria-label={t.transactions.allAccounts}
            value={accountId}
            onChange={(e) => {
              setAccountId(e.target.value);
              setPage(0);
            }}
            className="w-full"
          >
            <option value="">{t.transactions.allAccounts}</option>
            {accounts.map((a) => (
              <option key={a.id} value={a.id}>
                {formatAccountLabel(a, t.accountTypes)}
              </option>
            ))}
          </Select>

          <Select
            aria-label={t.transactions.allCategories}
            value={categoryId}
            onChange={(e) => {
              setCategoryId(e.target.value);
              setPage(0);
            }}
            className="w-full"
          >
            <option value="">{t.transactions.allCategories}</option>
            <option value="uncategorized">{t.app.uncategorized}</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {translateCategoryName(c, locale)}
              </option>
            ))}
          </Select>



          <label className="flex items-center gap-2 text-xs font-medium text-muted-foreground px-1">
            <input
              type="checkbox"
              checked={excludeTransfers}
              onChange={(e) => {
                setExcludeTransfers(e.target.checked);
                setPage(0);
              }}
              className="h-4 w-4 accent-primary"
            />
            <span>{t.transactions.hideTransfers}</span>
          </label>
        </div>

        <div className="flex flex-wrap items-center gap-3 text-xs">
          <div className="flex items-center gap-1.5">
            <span className="text-muted-foreground">{t.transactions.fromDate}:</span>
            <Input
              type="date"
              value={fromDate}
              onChange={(e) => {
                setFromDate(e.target.value);
                setPage(0);
              }}
              className="h-8 w-auto font-data text-xs"
            />
          </div>
          <div className="flex items-center gap-1.5">
            <span className="text-muted-foreground">{t.transactions.toDate}:</span>
            <Input
              type="date"
              value={toDate}
              onChange={(e) => {
                setToDate(e.target.value);
                setPage(0);
              }}
              className="h-8 w-auto font-data text-xs"
            />
          </div>
          <div className="ml-auto font-data text-muted-foreground">
            {t.transactions.showingCount.replace('{shown}', String(transactions.length)).replace('{total}', String(total))}
          </div>
        </div>
      </GlassPanel>

      {/* Transactions List */}
      {loading ? (
        <SkeletonRows count={8} />
      ) : transactions.length === 0 ? (
        <EmptyState icon={<ArrowLeftRight className="h-6 w-6" />} title={t.transactions.empty} />
      ) : (
        <>
        {/* Phones and tablets: list rows, tap to edit category, person and flags */}
        <GlassPanel variant="compact" className="lg:hidden">
          {showForecast && forecastMonths < 11 && (
            <button
              type="button"
              onClick={() => setForecastMonths((m) => Math.min(11, m + 1))}
              className="mb-1 w-full rounded-md py-2 text-xs font-semibold text-primary hover:bg-muted/40"
            >
              ↑ {t.transactions.moreForecast.replace('{month}', nextForecastMonth.toLocaleDateString(locale, { month: 'long' }))}
            </button>
          )}
          <ul>
            {sections.flatMap((sec) => [
              <li
                key={`h-${sectionKey(sec)}`}
                className={`sticky top-16 z-10 -mx-1 flex items-center justify-between border-b border-border bg-card/95 px-1 py-1.5 text-[11px] font-semibold uppercase tracking-wider backdrop-blur ${
                  sec.kind === 'forecast' ? 'text-primary' : 'text-muted-foreground'
                }`}
              >
                <span>{sectionTitle(sec)}</span>
                <span className="font-data normal-case tracking-normal">{balanceText(sec.balanceAfter)}</span>
              </li>,
              ...(sec.kind === 'forecast'
                ? sec.items.map((f) => (
                    <li
                      key={f.key}
                      className="my-1 flex items-center justify-between gap-2 rounded-lg border border-dashed border-border/80 bg-muted/30 px-2.5 py-2 text-sm opacity-70"
                    >
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium">{f.name}</span>
                        <span className="block text-xs text-muted-foreground">
                          {formatDate(`${f.date}T12:00:00Z`, locale)} · {t.transactions.forecastBadge}
                        </span>
                      </span>
                      <span
                        className={`shrink-0 font-data font-medium ${
                          f.amountMinor > 0 ? 'status-positive' : f.amountMinor < 0 ? 'status-critical' : 'text-foreground'
                        }`}
                      >
                        {formatMinor(f.amountMinor, listCurrency, locale, { showSign: true })}
                      </span>
                      {edit && f.contractId && (
                        <ActionMenu
                          label={`${f.name}: ${t.accounts.menu}`}
                          items={[
                            {
                              label: t.transactions.forecastWrong,
                              destructive: true,
                              onClick: () => void handleForecastContractStatus(f.contractId!, 'dismissed'),
                            },
                            {
                              label: t.transactions.forecastPause,
                              onClick: () => void handleForecastContractStatus(f.contractId!, 'paused'),
                            },
                            {
                              label: t.transactions.forecastOpenContract,
                              onClick: () => navigate('/contracts'),
                            },
                          ]}
                        />
                      )}
                    </li>
                  ))
                : sec.txs.map((tx) => {
              const acct = accountMap.get(tx.account_id);
              const effectivePersonId = tx.person_id ?? acct?.person_id ?? '';
              const open = expandedTx === tx.id;
              const unread = isTransactionUnread(tx, txSeen);
              return (
                <TxRow
                  key={tx.id}
                  tx={tx}
                  category={tx.category_id ? categoryMap.get(tx.category_id) : undefined}
                  account={acct}
                  unread={unread}
                  expanded={open}
                  onClick={() => {
                    if (activeWorkspace && unread) markTransactionRead(activeWorkspace.id, tx);
                    setExpandedTx(open ? null : tx.id);
                  }}
                >
                  <div className="space-y-2 rounded-md bg-muted/30 p-3 mb-2">
                    {edit && <DuplicateActions tx={tx} onDecide={(a) => handleDuplicate(tx, a)} />}
                    {tx.remittance_info && tx.counterparty_name && (
                      <p className="text-xs text-muted-foreground break-words">{tx.remittance_info}</p>
                    )}
                    <div className="grid gap-2 sm:grid-cols-2">
                      <Select
                        aria-label={t.transactions.allCategories}
                        value={tx.category_id || ''}
                        disabled={!editBooking(tx.account_id)}
                        onChange={(e) => void handlePatch(tx.id, { category_id: e.target.value })}
                        className="h-9 text-sm"
                      >
                        <option value="">{t.app.uncategorized}</option>
                        {categories.map((c) => (
                          <option key={c.id} value={c.id}>
                            {translateCategoryName(c, locale)}
                          </option>
                        ))}
                      </Select>
                      {persons.length > 0 && (
                        <Select
                          aria-label={t.transactions.allPersons}
                          value={effectivePersonId}
                          disabled={!edit}
                          onChange={(e) => void handlePatch(tx.id, { person_id: e.target.value })}
                          className="h-9 text-sm"
                        >
                          <option value="">{t.app.unassigned}</option>
                          {persons.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                            </option>
                          ))}
                        </Select>
                      )}
                    </div>
                    {editBooking(tx.account_id) && <div className="flex flex-wrap gap-2">
                      <Button size="sm" variant="outline" onClick={() => setNoteEdit({ id: tx.id, text: tx.note || '' })}>
                        <StickyNote className="h-3.5 w-3.5" />
                        <span>{tx.note ? t.sharing.note.edit : t.sharing.note.add}</span>
                      </Button>
                      {edit && <Button size="sm" variant="outline" onClick={() => openRuleModal(tx)}>
                        <Wand2 className="h-3.5 w-3.5" />
                        <span>{t.transactions.createRuleTitle}</span>
                      </Button>}
                      {edit && !tx.contract_id && !tx.is_internal_transfer && (
                        <Button size="sm" variant="outline" onClick={() => setContractTx(tx)}>
                          <Repeat className="h-3.5 w-3.5" />
                          <span>{t.transactions.makeContract}</span>
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => void handlePatch(tx.id, { is_internal_transfer: !tx.is_internal_transfer })}
                      >
                        <ArrowLeftRight className="h-3.5 w-3.5" />
                        <span>
                          {tx.is_internal_transfer ? `${t.transactions.internalTransfer} ✓` : t.transactions.markTransfer}
                        </span>
                      </Button>
                      {edit && systemStatus?.ai_enabled && (
                        <Button size="sm" variant="outline" disabled={aiBusyTx === tx.id} onClick={() => void handleAISuggest(tx)}>
                          <Sparkles className="h-3.5 w-3.5" />
                          <span>{t.transactions.aiSuggest}</span>
                        </Button>
                      )}
                    </div>}
                  </div>
                </TxRow>
              );
            })),
            ])}
          </ul>
        </GlassPanel>

        <GlassPanel variant="compact" className="hidden overflow-x-auto p-0 lg:block">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border text-left text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                <th className="py-3 px-4">{t.transactions.colDate}</th>
                <th className="py-3 px-3">{t.transactions.colCounterparty}</th>
                <th className="py-3 px-3">{t.transactions.colCategory}</th>
                {persons.length > 0 && <th className="py-3 px-3">{t.transactions.colPerson}</th>}
                <th className="py-3 px-3 text-right">{t.transactions.colAmount}</th>
                <th className="py-3 px-4 text-right">{t.transactions.colActions}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/60">
              {showForecast && forecastMonths < 11 && (
                <tr>
                  <td colSpan={colCount} className="px-4 py-2">
                    <button
                      type="button"
                      onClick={() => setForecastMonths((m) => Math.min(11, m + 1))}
                      className="text-xs font-semibold text-primary hover:underline"
                    >
                      ↑ {t.transactions.moreForecast.replace('{month}', nextForecastMonth.toLocaleDateString(locale, { month: 'long' }))}
                    </button>
                  </td>
                </tr>
              )}
              {sections.flatMap((sec) => [
                <tr key={`h-${sectionKey(sec)}`} className="bg-muted/40">
                  <td
                    colSpan={colCount - 2}
                    className={`px-4 py-2 text-[11px] font-semibold uppercase tracking-wider ${
                      sec.kind === 'forecast' ? 'text-primary' : 'text-muted-foreground'
                    }`}
                  >
                    {sectionTitle(sec)}
                  </td>
                  <td className="px-3 py-2 text-right font-data text-xs font-semibold">{balanceText(sec.balanceAfter)}</td>
                  <td />
                </tr>,
                ...(sec.kind === 'forecast'
                  ? sec.items.map((f) => (
                      <tr key={f.key} className="bg-muted/20 text-muted-foreground opacity-70">
                        <td className="px-4 py-2.5 font-data text-xs">{formatDate(`${f.date}T12:00:00Z`, locale)}</td>
                        <td className="px-3 py-2.5" colSpan={colCount - 3}>
                          <span className="font-medium text-foreground">{f.name}</span>{' '}
                          <span className="ml-1 rounded-full border border-dashed border-border px-2 py-0.5 text-[10px]">
                            {t.transactions.forecastBadge}
                          </span>
                        </td>
                        <td
                          className={`px-3 py-2.5 text-right font-data font-medium ${
                            f.amountMinor > 0 ? 'status-positive' : f.amountMinor < 0 ? 'status-critical' : 'text-foreground'
                          }`}
                        >
                          {formatMinor(f.amountMinor, listCurrency, locale, { showSign: true })}
                        </td>
                        <td className="px-2 py-2 text-right">
                          {edit && f.contractId && (
                            <ActionMenu
                              label={`${f.name}: ${t.accounts.menu}`}
                              items={[
                                {
                                  label: t.transactions.forecastWrong,
                                  destructive: true,
                                  onClick: () => void handleForecastContractStatus(f.contractId!, 'dismissed'),
                                },
                                {
                                  label: t.transactions.forecastPause,
                                  onClick: () => void handleForecastContractStatus(f.contractId!, 'paused'),
                                },
                                {
                                  label: t.transactions.forecastOpenContract,
                                  onClick: () => navigate('/contracts'),
                                },
                              ]}
                            />
                          )}
                        </td>
                      </tr>
                    ))
                  : sec.txs.map((tx) => {
                const acct = accountMap.get(tx.account_id);
                const effectivePersonId = tx.person_id ?? acct?.person_id ?? '';
                const unread = isTransactionUnread(tx, txSeen);
                const pending = tx.status === 'pending';
                const amountTone =
                  tx.amount_minor > 0 ? 'status-positive' : tx.amount_minor < 0 ? 'status-critical' : 'text-foreground';
                return (
                  <tr
                    key={tx.id}
                    onClick={() => {
                      if (activeWorkspace && unread) markTransactionRead(activeWorkspace.id, tx);
                    }}
                    className={`hover:bg-muted/35 transition-colors ${pending ? 'opacity-75' : ''}`}
                  >
                    <td
                      className={`py-3 px-4 align-top whitespace-nowrap ${
                        pending ? 'border-l-2 border-status-info/70' : ''
                      }`}
                    >
                      <div className="flex items-center gap-1.5 font-data text-xs">
                        {unread && (
                          <span
                            aria-label={t.transactions.unread}
                            title={t.transactions.unread}
                            className="inline-block h-2 w-2 shrink-0 rounded-full bg-primary"
                          />
                        )}
                        <span>{formatDate(tx.booking_date, locale)}</span>
                      </div>
                      {acct && (
                        <div className="mt-1 flex items-center gap-1.5 text-[11px] text-muted-foreground max-w-[180px]">
                          <BankAvatar account={acct} size="sm" />
                          <span className="truncate">{accountTitle(acct, t.accountTypes)}</span>
                        </div>
                      )}
                    </td>

                    <td className="py-3 px-3 align-top min-w-[200px] max-w-[360px]">
                      <div className="flex items-start gap-2.5">
                      <TxIcon
                        tx={tx}
                        category={tx.category_id ? categoryMap.get(tx.category_id) : undefined}
                        size="sm"
                      />
                      <div className="min-w-0">
                      <div className="flex items-center gap-1.5 flex-wrap">
                        <span className="font-medium truncate">
                          {tx.counterparty_name || tx.remittance_info || '—'}
                        </span>
                        {tx.is_internal_transfer && (
                          <StatusPill tone="neutral">{t.transactions.internalTransfer}</StatusPill>
                        )}
                        {tx.status === 'pending' && <StatusPill tone="warning">{t.transactions.pending}</StatusPill>}
                        <DuplicatePill tx={tx} />
                      </div>
                      {tx.remittance_info && (
                        <div className="mt-0.5 text-xs text-muted-foreground line-clamp-2">
                          {tx.remittance_info}
                        </div>
                      )}
                      {tx.note && <TxNote note={tx.note} />}
                      {edit && (tx.duplicate_of || tx.duplicate_state === 'suspect') && (
                        <div className="mt-1.5" title={t.transactions.suspectHint}>
                          <DuplicateActions tx={tx} compact onDecide={(a) => handleDuplicate(tx, a)} />
                        </div>
                      )}
                      </div>
                      </div>
                    </td>

                    <td className="py-3 px-3 align-top">
                      <Select
                        aria-label="Category"
                        value={tx.category_id || ''}
                        disabled={!editBooking(tx.account_id)}
                        onChange={(e) => void handlePatch(tx.id, { category_id: e.target.value })}
                        className="h-8 text-xs max-w-[160px]"
                      >
                        <option value="">{t.app.uncategorized}</option>
                        {categories.map((c) => (
                          <option key={c.id} value={c.id}>
                            {translateCategoryName(c, locale)}
                          </option>
                        ))}
                      </Select>
                    </td>

                    {persons.length > 0 && (
                      <td className="py-3 px-3 align-top">
                        <Select
                          aria-label="Person"
                          value={effectivePersonId}
                          disabled={!edit}
                          onChange={(e) => void handlePatch(tx.id, { person_id: e.target.value })}
                          className="h-8 text-xs max-w-[130px]"
                        >
                          <option value="">{t.app.unassigned}</option>
                          {persons.map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                            </option>
                          ))}
                        </Select>
                      </td>
                    )}

                    <td
                      className={`py-3 px-3 align-top text-right font-data whitespace-nowrap ${
                        pending ? 'font-medium' : 'font-semibold'
                      } ${amountTone}`}
                    >
                      {formatMinor(tx.amount_minor, tx.currency, locale, { showSign: true })}
                    </td>

                    <td className="py-3 px-4 align-top text-right whitespace-nowrap">
                      {editBooking(tx.account_id) && <ActionMenu
                        items={[
                          {
                            label: tx.note ? t.sharing.note.edit : t.sharing.note.add,
                            icon: <StickyNote className="h-3.5 w-3.5 text-primary" />,
                            onClick: () => setNoteEdit({ id: tx.id, text: tx.note || '' }),
                          },
                          ...(edit ? [{
                            label: t.transactions.createRuleTitle,
                            icon: <Wand2 className="h-3.5 w-3.5 text-primary" />,
                            onClick: () => openRuleModal(tx),
                          }] : []),
                          ...(edit && !tx.contract_id && !tx.is_internal_transfer
                            ? [
                                {
                                  label: t.transactions.makeContract,
                                  icon: <Repeat className="h-3.5 w-3.5" />,
                                  onClick: () => setContractTx(tx),
                                },
                              ]
                            : []),
                          {
                            label: tx.is_internal_transfer
                              ? `${t.transactions.internalTransfer} ✓`
                              : t.transactions.markTransfer,
                            icon: <ArrowLeftRight className="h-3.5 w-3.5" />,
                            onClick: () => void handlePatch(tx.id, { is_internal_transfer: !tx.is_internal_transfer }),
                          },
                          ...(edit && systemStatus?.ai_enabled
                            ? [
                                {
                                  label: t.transactions.aiSuggest,
                                  icon: <Sparkles className="h-3.5 w-3.5 text-primary" />,
                                  disabled: aiBusyTx === tx.id,
                                  onClick: () => void handleAISuggest(tx),
                                },
                              ]
                            : []),
                        ]}
                      />}
                    </td>
                  </tr>
                );
              })),
              ])}
            </tbody>
          </table>
        </GlassPanel>
        </>
      )}

      {/* Infinite loading: the sentinel asks for the next page when it scrolls into view */}
      {!loading && transactions.length < total && (
        <div ref={sentinel} className="py-4 text-center text-xs text-muted-foreground">
          {loadingMore ? t.transactions.loadingMore : ''}
        </div>
      )}

      <Modal open={!!noteEdit} title={t.sharing.note.label} onClose={() => setNoteEdit(null)} maxWidth="max-w-md">
        {noteEdit && (
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              const { id, text } = noteEdit;
              setNoteEdit(null);
              void handlePatch(id, { note: text.trim() });
            }}
          >
            <Textarea
              autoFocus
              rows={3}
              maxLength={500}
              aria-label={t.sharing.note.label}
              placeholder={t.sharing.note.placeholder}
              value={noteEdit.text}
              onChange={(e) => setNoteEdit({ ...noteEdit, text: e.target.value })}
            />
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setNoteEdit(null)}>
                {t.app.cancel}
              </Button>
              <Button type="submit">{t.app.save}</Button>
            </div>
          </form>
        )}
      </Modal>

      {activeWorkspace && (
        <ContractFromTxModal workspaceId={activeWorkspace.id} tx={contractTx} onClose={() => setContractTx(null)} />
      )}

      {/* 1-Click Create Rule Modal */}
      <Modal open={!!ruleModalTx} title={t.transactions.createRuleTitle} onClose={() => setRuleModalTx(null)}>
        <form onSubmit={handleSaveRule} className="space-y-4">
          <div className="space-y-1">
            <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              {t.transactions.ruleName}
            </label>
            <Input value={ruleName} onChange={(e) => setRuleName(e.target.value)} required />
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.transactions.counterpartyContains}
              </label>
              <Input value={ruleCp} onChange={(e) => setRuleCp(e.target.value)} />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.transactions.remittanceContains}
              </label>
              <Input value={ruleRemit} onChange={(e) => setRuleRemit(e.target.value)} />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.transactions.direction}
              </label>
              <Select
                value={ruleDirection}
                onChange={(e) => setRuleDirection(e.target.value as '' | 'debit' | 'credit')}
                className="w-full"
              >
                <option value="">{t.transactions.directionAny}</option>
                <option value="debit">{t.transactions.directionDebit}</option>
                <option value="credit">{t.transactions.directionCredit}</option>
              </Select>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.transactions.assignCategory}
              </label>
              <Select value={ruleCategoryId} onChange={(e) => setRuleCategoryId(e.target.value)} className="w-full">
                <option value="">{t.app.none}</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {translateCategoryName(c, locale)}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          <div className="space-y-1">
            <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              {t.transactions.renameCounterparty}
            </label>
            <Input value={ruleRenameCp} onChange={(e) => setRuleRenameCp(e.target.value)} />
          </div>

          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={ruleApplyNow}
              onChange={(e) => setRuleApplyNow(e.target.checked)}
              className="h-4 w-4 accent-primary"
            />
            <span>{t.transactions.applyAfterSave}</span>
          </label>

          <div className="flex justify-end gap-2 pt-2">
            <Button variant="outline" onClick={() => setRuleModalTx(null)}>
              {t.app.cancel}
            </Button>
            <Button type="submit" disabled={ruleSaving}>
              {ruleSaving ? t.app.loading : t.app.save}
            </Button>
          </div>
        </form>
      </Modal>

      {/* AI Batch Categorization Review Modal */}
      <Modal open={batchOpen} title={t.phase25.aiBatchTitle} onClose={() => setBatchOpen(false)} maxWidth="max-w-2xl">
        {batchLoading ? (
          <SkeletonRows count={4} />
        ) : batchItems.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t.transactions.empty}</p>
        ) : (
          <div className="space-y-4">
            <div className="space-y-2 max-h-80 overflow-y-auto">
              {batchItems.map((item) => (
                <label
                  key={item.transaction_id}
                  className="flex items-center justify-between gap-3 rounded-md border border-border bg-muted/25 p-3 text-xs cursor-pointer"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <input
                      type="checkbox"
                      checked={!!batchSelected[item.transaction_id]}
                      onChange={(e) =>
                        setBatchSelected((prev) => ({ ...prev, [item.transaction_id]: e.target.checked }))
                      }
                      className="h-4 w-4 accent-primary"
                    />
                    <div className="min-w-0">
                      <div className="font-semibold truncate">{item.counterparty_name}</div>
                      <div className="text-muted-foreground">
                        → {translateCategoryName(item.category_name, locale)} ({item.confidence}%)
                      </div>
                    </div>
                  </div>
                  <span className="font-data font-semibold shrink-0">
                    {formatMinor(item.amount_minor, item.currency, locale)}
                  </span>
                </label>
              ))}
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => setBatchOpen(false)}>
                {t.app.cancel}
              </Button>
              <Button onClick={() => void applyBatchSuggestions()}>{t.phase25.aiBatchApply}</Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}

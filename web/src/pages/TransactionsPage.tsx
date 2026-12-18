import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  ArrowLeftRight,
  ChevronLeft,
  ChevronRight,
  Search,
  Sparkles,
  Wand2,
} from 'lucide-react';
import {
  api,
  type Account,
  type BatchCategorySuggestion,
  type Category,
  type Transaction,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatDate, formatMinor } from '../lib/money';
import { formatAccountLabel, translateCategoryName } from '../lib/formatters';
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
} from '../components/ui';

const PAGE_SIZE = 50;

export function TransactionsPage() {
  const { activeWorkspace, persons, systemStatus } = useAuth();
  const { locale, t } = useI18n();
  const [searchParams] = useSearchParams();

  const [searchInput, setSearchInput] = useState(searchParams.get('search') || '');
  const [debouncedSearch, setDebouncedSearch] = useState(searchInput);
  const [accountId, setAccountId] = useState(searchParams.get('account_id') || '');
  const [categoryId, setCategoryId] = useState(searchParams.get('category_id') || '');
  const [contractId] = useState(searchParams.get('contract_id') || '');
  const [personId, setPersonId] = useState(searchParams.get('person_id') || '');
  const [fromDate, setFromDate] = useState('');
  const [toDate, setToDate] = useState('');
  const [excludeTransfers, setExcludeTransfers] = useState(false);
  const [page, setPage] = useState(0);

  const [loading, setLoading] = useState(true);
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
  const [ruleName, setRuleName] = useState('');
  const [ruleCp, setRuleCp] = useState('');
  const [ruleRemit, setRuleRemit] = useState('');
  const [ruleDirection, setRuleDirection] = useState<'' | 'debit' | 'credit'>('');
  const [ruleCategoryId, setRuleCategoryId] = useState('');
  const [ruleRenameCp, setRuleRenameCp] = useState('');
  const [ruleApplyNow, setRuleApplyNow] = useState(true);
  const [ruleSaving, setRuleSaving] = useState(false);

  useEffect(() => {
    const id = setTimeout(() => {
      setDebouncedSearch(searchInput);
      setPage(0);
    }, 250);
    return () => clearTimeout(id);
  }, [searchInput]);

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
    setLoading(true);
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
        limit: PAGE_SIZE,
        offset: page * PAGE_SIZE,
      });
      setTransactions(res.transactions || []);
      setTotal(res.total ?? (res.transactions || []).length);
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace, accountId, categoryId, contractId, personId, fromDate, toDate, debouncedSearch, excludeTransfers, page]);

  useEffect(() => {
    void loadTransactions();
  }, [loadTransactions]);

  const accountMap = useMemo(() => {
    const m = new Map<string, Account>();
    for (const a of accounts) m.set(a.id, a);
    return m;
  }, [accounts]);

  async function handlePatch(
    txId: string,
    patch: { category_id?: string; person_id?: string; is_internal_transfer?: boolean }
  ) {
    if (!activeWorkspace) return;
    const updated = await api.patchTransaction(activeWorkspace.id, txId, patch);
    setTransactions((prev) => prev.map((tx) => (tx.id === txId ? updated : tx)));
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

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const startIdx = total === 0 ? 0 : page * PAGE_SIZE + 1;
  const endIdx = Math.min(total, (page + 1) * PAGE_SIZE);

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.transactions.title}</h1>
          <p className="text-sm text-muted-foreground">{t.transactions.subtitle}</p>
        </div>
        {systemStatus?.ai_enabled && (
          <Button variant="secondary" size="sm" onClick={() => void openAIBatchModal()}>
            <Sparkles className="h-4 w-4" />
            <span>{t.phase25.aiBatchSuggest}</span>
          </Button>
        )}
      </div>

      {banner && (
        <div className="flex items-center justify-between rounded-md border border-status-positive/30 bg-status-positive/10 px-4 py-2 text-sm status-positive">
          <span>{banner}</span>
          <button type="button" onClick={() => setBanner('')} className="text-xs underline">
            {t.app.close}
          </button>
        </div>
      )}

      {/* Filter Bar */}
      <GlassPanel variant="compact" className="space-y-3">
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
                {formatAccountLabel(a)}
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

          <Select
            aria-label={t.transactions.allPersons}
            value={personId}
            onChange={(e) => {
              setPersonId(e.target.value);
              setPage(0);
            }}
            className="w-full"
          >
            <option value="">{t.transactions.allPersons}</option>
            {persons.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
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
            {t.transactions.showing} {startIdx}–{endIdx} {t.transactions.of} {total}
          </div>
        </div>
      </GlassPanel>

      {/* Transactions List */}
      {loading ? (
        <SkeletonRows count={8} />
      ) : transactions.length === 0 ? (
        <EmptyState icon={<ArrowLeftRight className="h-6 w-6" />} title={t.transactions.empty} />
      ) : (
        <GlassPanel variant="compact" className="overflow-x-auto p-0">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border text-left text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
                <th className="py-3 px-4">Date</th>
                <th className="py-3 px-3">Counterparty &amp; Memo</th>
                <th className="py-3 px-3">Category</th>
                {persons.length > 0 && <th className="py-3 px-3">Person</th>}
                <th className="py-3 px-3 text-right">Amount</th>
                <th className="py-3 px-4 text-right">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/60">
              {transactions.map((tx) => {
                const acct = accountMap.get(tx.account_id);
                const effectivePersonId = tx.person_id ?? acct?.person_id ?? '';
                return (
                  <tr key={tx.id} className="hover:bg-muted/35 transition-colors">
                    <td className="py-3 px-4 align-top whitespace-nowrap">
                      <div className="font-data text-xs">{formatDate(tx.booking_date, locale)}</div>
                      {acct && (
                        <div className="text-[11px] text-muted-foreground truncate max-w-[165px]">
                          {formatAccountLabel(acct)}
                        </div>
                      )}
                    </td>

                    <td className="py-3 px-3 align-top min-w-[200px] max-w-[360px]">
                      <div className="flex items-center gap-1.5 flex-wrap">
                        <span className="font-medium truncate">
                          {tx.counterparty_name || tx.remittance_info || '—'}
                        </span>
                        {tx.is_internal_transfer && (
                          <StatusPill tone="neutral">{t.transactions.internalTransfer}</StatusPill>
                        )}
                        {tx.status === 'pending' && <StatusPill tone="warning">pending</StatusPill>}
                      </div>
                      {tx.remittance_info && (
                        <div className="mt-0.5 text-xs text-muted-foreground line-clamp-2">
                          {tx.remittance_info}
                        </div>
                      )}
                    </td>

                    <td className="py-3 px-3 align-top">
                      <Select
                        aria-label="Category"
                        value={tx.category_id || ''}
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
                      className={`py-3 px-3 align-top text-right font-data font-semibold whitespace-nowrap ${
                        tx.amount_minor >= 0 ? 'status-positive' : 'text-foreground'
                      }`}
                    >
                      {formatMinor(tx.amount_minor, tx.currency, locale, { showSign: true })}
                    </td>

                    <td className="py-3 px-4 align-top text-right whitespace-nowrap">
                      <ActionMenu
                        items={[
                          {
                            label: t.transactions.createRuleTitle,
                            icon: <Wand2 className="h-3.5 w-3.5 text-primary" />,
                            onClick: () => openRuleModal(tx),
                          },
                          {
                            label: tx.is_internal_transfer
                              ? `${t.transactions.internalTransfer} ✓`
                              : t.transactions.markTransfer,
                            icon: <ArrowLeftRight className="h-3.5 w-3.5" />,
                            onClick: () => void handlePatch(tx.id, { is_internal_transfer: !tx.is_internal_transfer }),
                          },
                          ...(systemStatus?.ai_enabled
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
                      />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </GlassPanel>
      )}

      {/* Pagination */}
      {total > PAGE_SIZE && (
        <div className="flex items-center justify-between">
          <Button
            variant="outline"
            size="sm"
            disabled={page === 0}
            onClick={() => setPage((p) => Math.max(0, p - 1))}
          >
            <ChevronLeft className="h-4 w-4" />
            <span>{t.transactions.previous}</span>
          </Button>
          <span className="font-data text-xs text-muted-foreground">
            {page + 1} / {totalPages}
          </span>
          <Button
            variant="outline"
            size="sm"
            disabled={page + 1 >= totalPages}
            onClick={() => setPage((p) => p + 1)}
          >
            <span>{t.transactions.next}</span>
            <ChevronRight className="h-4 w-4" />
          </Button>
        </div>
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

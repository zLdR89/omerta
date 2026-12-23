import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowUpRight,
  CalendarClock,
  Check,
  ChevronDown,
  ChevronRight,
  Pencil,
  Pause,
  Play,
  Plus,
  Repeat,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react';
import {
  api,
  type Category,
  type Contract,
  type PriceIncreaseAlert,
} from '../lib/api';
import { useAccess } from '../lib/access';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatDate, formatMinor, parseMajorToMinor } from '../lib/money';
import { translateCategoryName } from '../lib/formatters';
import { usePersistentState } from '../lib/usePersistentState';
import { alertKey, DISMISSED_ALERTS_PREF } from '../lib/alerts';
import { PriceAlertCard } from '../components/PriceAlertCard';
import { ActivePersonChip } from '../components/Layout';
import {
  countsForTotals,
  groupContracts,
  isIncome,
  monthlyMinor,
  sumByCurrency,
  summariseContracts,
  type ContractGroupKey,
} from '../lib/contracts';
import { TxIcon } from '../components/TxIcon';
import {
  ActionMenu,
  Button,
  EmptyState,
  GlassPanel,
  Input,
  Modal,
  PersonBadge,
  Select,
  SkeletonRows,
  StatusPill,
  cn,
} from '../components/ui';

export function ContractsPage() {
  const { activeWorkspace, persons, personFilter } = useAuth();
  const { edit: canEdit } = useAccess();
  const [searchParams, setSearchParams] = useSearchParams();
  const { locale, t } = useI18n();
  const navigate = useNavigate();

  const [loading, setLoading] = useState(true);
  const [detecting, setDetecting] = useState(false);
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [alerts, setAlerts] = useState<PriceIncreaseAlert[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [banner, setBanner] = useState('');

  // Modal state
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<Contract | null>(null);
  const [name, setName] = useState('');
  const [providerName, setProviderName] = useState('');
  const [amountInput, setAmountInput] = useState('');
  const [currency, setCurrency] = useState('EUR');
  const [interval, setInterval] = useState<'monthly' | 'quarterly' | 'yearly' | 'custom'>('monthly');
  const [nextDue, setNextDue] = useState('');
  const [noticeDays, setNoticeDays] = useState('30');
  const [categoryId, setCategoryId] = useState('');
  const [personId, setPersonId] = useState('');
  const [status, setStatus] = useState<'active' | 'paused' | 'cancelled'>('active');
  const [kind, setKind] = useState<'expense' | 'income'>('expense');

  const loadData = useCallback(async () => {
    if (!activeWorkspace) return;
    setLoading(true);
    try {
      const pid = personFilter || undefined;
      const [cRes, aRes, catRes] = await Promise.all([
        api.listContracts(activeWorkspace.id, pid),
        api.priceIncreases(activeWorkspace.id, pid),
        api.listCategories(activeWorkspace.id),
      ]);
      setContracts(cRes.contracts || []);
      setAlerts(aRes.alerts || []);
      setCategories(catRes.categories || []);
    } finally {
      setLoading(false);
    }
  }, [activeWorkspace, personFilter]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  // Deep link from an alert elsewhere: /contracts?open=<contractId>
  useEffect(() => {
    const id = searchParams.get('open');
    if (!id || contracts.length === 0) return;
    const c = contracts.find((x) => x.id === id);
    if (c && canEdit) openEdit(c);
    setSearchParams({}, { replace: true });
    // openEdit only fills the form state
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchParams, contracts]);

  const personMap = useMemo(() => {
    const m = new Map<string, { name: string; short_name?: string; is_shared: boolean }>();
    for (const p of persons) m.set(p.id, { name: p.name, short_name: p.short_name, is_shared: p.is_shared });
    return m;
  }, [persons]);

  const [collapsed, setCollapsed] = usePersistentState<string[]>('contracts.folded', ['inactive', 'lapsed']);
  const [dismissedAlerts, setDismissedAlerts] = usePersistentState<string[]>(DISMISSED_ALERTS_PREF, []);
  const visibleAlerts = useMemo(() => alerts.filter((a) => !dismissedAlerts.includes(alertKey(a))), [alerts, dismissedAlerts]);
  const groups = useMemo(() => groupContracts(contracts), [contracts]);
  const counted = useMemo(() => contracts.filter((c) => countsForTotals(c) && !isIncome(c)), [contracts]);
  const homeCurrency = (activeWorkspace?.default_currency || 'EUR').toUpperCase();
  const summary = useMemo(() => summariseContracts(contracts, homeCurrency), [contracts, homeCurrency]);
  const categoryById = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);

  const perLabel = (c: Pick<Contract, 'interval' | 'interval_days'>) => {
    switch (c.interval) {
      case 'monthly':
        return t.contracts.perMonth;
      case 'quarterly':
        return t.contracts.perQuarter;
      case 'yearly':
        return t.contracts.perYear;
      default:
        return t.contracts.perDays.replace('{days}', String(c.interval_days || 30));
    }
  };
  const groupLabel: Record<ContractGroupKey, string> = {
    suggestions: t.contracts.groupSuggestions,
    income: t.contracts.groupIncome,
    lapsed: t.contracts.groupLapsed,
    monthly: t.contracts.groupMonthly,
    quarterly: t.contracts.groupQuarterly,
    yearly: t.contracts.groupYearly,
    custom: t.contracts.groupCustom,
    inactive: t.contracts.groupInactive,
  };

  async function handleDetect() {
    if (!activeWorkspace) return;
    setDetecting(true);
    try {
      const res = await api.detectContracts(activeWorkspace.id);
      setBanner(
        `${t.contracts.detectResult}: ${res.newly_saved?.length || 0} new / ${res.detected?.length || 0} detected`
      );
      await loadData();
    } finally {
      setDetecting(false);
    }
  }

  function openCreate() {
    setEditing(null);
    setName('');
    setProviderName('');
    setAmountInput('');
    setCurrency(activeWorkspace?.default_currency || 'EUR');
    setInterval('monthly');
    setNextDue('');
    setNoticeDays('30');
    setCategoryId('');
    setPersonId('');
    setStatus('active');
    setKind('expense');
    setModalOpen(true);
  }

  function openEdit(c: Contract) {
    setEditing(c);
    setName(c.name);
    setProviderName(c.provider_name);
    const abs = Math.abs(c.amount_minor);
    setAmountInput(`${Math.trunc(abs / 100)}.${String(abs % 100).padStart(2, '0')}`);
    setCurrency(c.currency);
    setInterval(c.interval);
    setNextDue(c.next_due_date ? c.next_due_date.slice(0, 10) : '');
    setNoticeDays(String(c.cancellation_notice_days || 0));
    setCategoryId(c.category_id || '');
    setPersonId(c.person_id || '');
    setStatus(c.status === 'dismissed' ? 'cancelled' : c.status);
    setKind(c.kind === 'income' ? 'income' : 'expense');
    setModalOpen(true);
  }

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace) return;
    const minor = parseMajorToMinor(amountInput);
    if (minor === null || minor <= 0) return;

    const intervalDays = interval === 'yearly' ? 365 : interval === 'quarterly' ? 90 : 30;
    const payload: Partial<Contract> = {
      name: name.trim(),
      provider_name: providerName.trim() || name.trim(),
      amount_minor: minor,
      currency: currency.toUpperCase(),
      interval,
      interval_days: intervalDays,
      next_due_date: nextDue ? `${nextDue}T00:00:00Z` : null,
      cancellation_notice_days: parseInt(noticeDays, 10) || 0,
      category_id: categoryId || null,
      person_id: personId || null,
      status,
      kind,
      detection_source: editing?.detection_source || 'manual',
      confidence_score: editing?.confidence_score ?? 100,
    };

    if (editing) {
      await api.updateContract(activeWorkspace.id, editing.id, payload);
    } else {
      await api.createContract(activeWorkspace.id, payload);
    }
    setModalOpen(false);
    await loadData();
  }

  async function handleTogglePause(c: Contract) {
    if (!activeWorkspace) return;
    const nextStatus = c.status === 'active' ? 'paused' : 'active';
    await api.updateContract(activeWorkspace.id, c.id, { ...c, status: nextStatus });
    await loadData();
  }

  /** Confirms a detected suggestion: it then counts for the totals. */
  async function handleAccept(c: Contract) {
    if (!activeWorkspace) return;
    await api.updateContract(activeWorkspace.id, c.id, { ...c, confidence_score: 100, detection_source: 'manual' });
    await loadData();
  }

  /** Dismisses a suggestion; it stays as ended so detection does not bring it back. */
  async function handleDismiss(c: Contract) {
    if (!activeWorkspace) return;
    await api.updateContract(activeWorkspace.id, c.id, { ...c, status: 'cancelled' });
    await loadData();
  }

  async function handleDelete(c: Contract) {
    if (!activeWorkspace) return;
    await api.deleteContract(activeWorkspace.id, c.id);
    await loadData();
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.contracts.title}</h1>
            <ActivePersonChip />
          </div>
          <p className="text-sm text-muted-foreground">{t.contracts.subtitle}</p>
        </div>
        {canEdit && <div className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" onClick={() => void handleDetect()} disabled={detecting}>
            <Sparkles className="h-4 w-4" />
            <span>{detecting ? t.app.loading : t.contracts.detectButton}</span>
          </Button>
          <Button onClick={openCreate}>
            <Plus className="h-4 w-4" />
            <span>{t.contracts.addContract}</span>
          </Button>
        </div>}
      </div>

      {banner && (
        <div className="flex items-center justify-between rounded-md border border-status-positive/30 bg-status-positive/10 px-4 py-2 text-sm status-positive">
          <span>{banner}</span>
          <button type="button" onClick={() => setBanner('')} className="text-xs underline">
            {t.app.close}
          </button>
        </div>
      )}

      {/* Price increase alerts: same card as on the overview and in the app */}
      {visibleAlerts.length > 0 && (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {visibleAlerts.map((a) => {
            const c = a.contract_id ? contracts.find((x) => x.id === a.contract_id) : undefined;
            return (
              <PriceAlertCard
                key={alertKey(a)}
                alert={a}
                onOpenContract={c && canEdit ? () => openEdit(c) : undefined}
                onIgnore={() => setDismissedAlerts((prev) => [...prev, alertKey(a)])}
              />
            );
          })}
        </div>
      )}

      {/* Summary tiles (same as in the app) */}
      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <GlassPanel variant="compact" className="space-y-1">
          <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.contracts.avgPerMonth}</div>
          <div className="font-data text-2xl font-bold text-primary">{formatMinor(summary.monthlyCostMinor, homeCurrency, locale)}</div>
          <div className="text-xs text-muted-foreground">
            {counted.length === 1 ? t.contracts.countOne : t.contracts.countLabel.replace('{count}', String(counted.length))}
          </div>
        </GlassPanel>
        <GlassPanel variant="compact" className="space-y-1">
          <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.contracts.totalPerYear}</div>
          <div className="font-data text-2xl font-bold">{formatMinor(summary.yearlyCostMinor, homeCurrency, locale)}</div>
          <div className="text-xs text-muted-foreground">{t.contracts.perYearValue.replace('{amount}', '').trim()}</div>
        </GlassPanel>
        {summary.monthlyIncomeMinor > 0 && (
          <GlassPanel variant="compact" className="space-y-1">
            <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.contracts.incomePerMonth}</div>
            <div className="font-data text-2xl font-bold status-positive">
              +{formatMinor(summary.monthlyIncomeMinor, homeCurrency, locale)}
            </div>
            <div className="text-xs text-muted-foreground">
              {t.contracts.leftOverValue.replace(
                '{amount}',
                formatMinor(summary.monthlyIncomeMinor - summary.monthlyCostMinor, homeCurrency, locale)
              )}
            </div>
          </GlassPanel>
        )}
        <div className="flex flex-wrap content-start gap-2 sm:col-span-2 xl:col-span-1">
          {summary.byInterval.map((x) => (
            <span key={x.interval} className="rounded-md border border-border bg-muted/40 px-2 py-1 text-xs">
              <span className="text-muted-foreground">{groupLabel[x.interval]}</span>{' '}
              <span className="font-data font-semibold">{formatMinor(x.minor, homeCurrency, locale)}</span>{' '}
              <span className="text-muted-foreground">
                {x.interval === 'custom' ? t.contracts.perMonth : perLabel({ interval: x.interval, interval_days: 0 })}
              </span>
            </span>
          ))}
        </div>
      </div>

      {/* Contracts List */}
      {loading ? (
        <SkeletonRows count={5} />
      ) : contracts.length === 0 ? (
        <EmptyState
          icon={<Repeat className="h-6 w-6" />}
          title={t.contracts.title}
          description={t.contracts.empty}
        />
      ) : (
        <div className="space-y-3">
          {groups.map((g) => {
            const closed = collapsed.includes(g.key);
            const nativeTotals = sumByCurrency(g.contracts, (c) => c.amount_minor);
            const normTotals = sumByCurrency(g.contracts, monthlyMinor);
            const byInterval = g.key === 'monthly' || g.key === 'quarterly' || g.key === 'yearly';
            return (
              <GlassPanel key={g.key} variant="compact" className="space-y-1">
                <button
                  type="button"
                  aria-expanded={!closed}
                  onClick={() =>
                    setCollapsed((prev) => (prev.includes(g.key) ? prev.filter((k) => k !== g.key) : [...prev, g.key]))
                  }
                  className="flex w-full items-center gap-2 rounded-md py-1 text-left hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {closed ? <ChevronRight className="h-4 w-4 shrink-0" /> : <ChevronDown className="h-4 w-4 shrink-0" />}
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-bold">{groupLabel[g.key]}</span>
                    <span className="block text-[11px] text-muted-foreground">
                      {g.contracts.length === 1 ? t.contracts.countOne : t.contracts.countLabel.replace('{count}', String(g.contracts.length))}
                    </span>
                  </span>
                  <span className="shrink-0 text-right font-data">
                    {byInterval && nativeTotals[0] && (
                      <span className="block text-sm font-semibold">
                        {formatMinor(nativeTotals[0].minor, nativeTotals[0].currency, locale)}{' '}
                        <span className="text-xs font-normal text-muted-foreground">{perLabel(g.contracts[0])}</span>
                      </span>
                    )}
                    {(g.key === 'custom' || g.key === 'income' || (byInterval && g.key !== 'monthly')) && normTotals[0] && (
                      <span className={cn('block', g.key === 'income' ? 'text-sm font-semibold status-positive' : 'text-[11px] text-muted-foreground')}>
                        {g.key === 'income' ? '+' : t.contracts.equivalent.replace('{amount}', '')}
                        {formatMinor(normTotals[0].minor, normTotals[0].currency, locale)} {t.contracts.perMonth}
                      </span>
                    )}
                    {(g.key === 'lapsed' || g.key === 'suggestions') && (
                      <span className="block max-w-[14rem] text-[11px] font-sans text-muted-foreground">
                        {g.key === 'lapsed' ? t.contracts.lapsedHint : t.contracts.suggestionsHint}
                      </span>
                    )}
                  </span>
                </button>
                {!closed && (
                  <ul className="divide-y divide-border/50">
                    {g.contracts.map((c) => {
                      const person = c.person_id ? personMap.get(c.person_id) : null;
                      const hike =
                        c.previous_amount_minor != null && c.amount_minor > c.previous_amount_minor
                          ? c.amount_minor - c.previous_amount_minor
                          : 0;
                      return (
                        <li key={c.id} className="flex items-center gap-3 py-2.5">
                          <TxIcon
                            tx={{
                              amount_minor: c.kind === 'income' ? 1 : -1,
                              is_internal_transfer: false,
                              remittance_info: '',
                              counterparty_name: c.provider_name,
                              merchant_logo: c.merchant_logo,
                            }}
                            category={c.category_id ? categoryById.get(c.category_id) : undefined}
                          />
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="truncate text-sm font-semibold">{c.name}</span>
                              {c.status !== 'active' && (
                                <StatusPill tone={c.status === 'paused' ? 'warning' : 'neutral'}>
                                  {c.status === 'paused' ? t.contracts.statusPaused : t.contracts.statusCancelled}
                                </StatusPill>
                              )}
                              {c.lapsed && <StatusPill tone="neutral">{t.contracts.lapsed}</StatusPill>}
                              {hike > 0 && (
                                <StatusPill tone="warning">+{formatMinor(hike, c.currency, locale)}</StatusPill>
                              )}
                            </div>
                            <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                              {c.category_id && categoryById.get(c.category_id) && (
                                <span className="truncate">{translateCategoryName(categoryById.get(c.category_id)!, locale)}</span>
                              )}
                              {c.provider_name && c.provider_name !== c.name && <span className="hidden truncate sm:inline">{c.provider_name}</span>}
                              {c.next_due_date && (
                                <span className="inline-flex items-center gap-1 font-data">
                                  <CalendarClock className="h-3 w-3" />
                                  {formatDate(c.next_due_date, locale)}
                                </span>
                              )}
                              {c.cancellation_notice_days > 0 && (
                                <span className="hidden sm:inline">
                                  {t.contracts.noticeDays}: {c.cancellation_notice_days} {t.contracts.daysUnit}
                                </span>
                              )}
                              {person && (
                                <PersonBadge name={person.name} shortName={person.short_name} isShared={person.is_shared} compact />
                              )}
                            </div>
                          </div>
                          <div className="shrink-0 text-right font-data">
                            <div className={cn('text-sm font-bold', c.kind === 'income' && 'status-positive')}>
                              {c.kind === 'income' ? '+' : ''}
                              {formatMinor(c.amount_minor, c.currency, locale)}
                            </div>
                            <div className="text-[11px] text-muted-foreground">{perLabel(c)}</div>
                          </div>
                          <ActionMenu
                            label={`${c.name}: ${t.accounts.menu}`}
                            items={[
                              ...(canEdit && g.key === 'suggestions'
                                ? [
                                    {
                                      label: t.contracts.accept,
                                      icon: <Check className="h-3.5 w-3.5" />,
                                      onClick: () => void handleAccept(c),
                                    },
                                    {
                                      label: t.contracts.dismiss,
                                      icon: <X className="h-3.5 w-3.5" />,
                                      onClick: () => void handleDismiss(c),
                                    },
                                  ]
                                : []),
                              {
                                label: t.phase25.viewContractTxs,
                                icon: <ArrowUpRight className="h-3.5 w-3.5" />,
                                onClick: () => navigate(`/transactions?contract_id=${c.id}`),
                              },
                              ...(canEdit ? [
                              { label: t.app.edit, icon: <Pencil className="h-3.5 w-3.5" />, onClick: () => openEdit(c) },
                              {
                                label: c.status === 'active' ? t.contracts.pause : t.contracts.resume,
                                icon: c.status === 'active' ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />,
                                onClick: () => void handleTogglePause(c),
                              },
                              {
                                label: t.app.delete,
                                icon: <Trash2 className="h-3.5 w-3.5" />,
                                destructive: true,
                                onClick: () => void handleDelete(c),
                              },
                              ] : []),
                            ]}
                          />
                        </li>
                      );
                    })}
                  </ul>
                )}
              </GlassPanel>
            );
          })}
        </div>
      )}

      {/* Create / Edit Contract Modal */}
      <Modal
        open={modalOpen}
        title={editing ? `${t.app.edit}: ${editing.name}` : t.contracts.addContract}
        onClose={() => setModalOpen(false)}
      >
        <form onSubmit={handleSave} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.name}
              </label>
              <Input value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.provider}
              </label>
              <Input value={providerName} onChange={(e) => setProviderName(e.target.value)} required />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.amount}
              </label>
              <Input
                value={amountInput}
                onChange={(e) => setAmountInput(e.target.value)}
                placeholder="14.99"
                className="font-data"
                required
              />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.auth.currency}
              </label>
              <Input value={currency} onChange={(e) => setCurrency(e.target.value.toUpperCase())} maxLength={3} />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.interval}
              </label>
              <Select
                value={interval}
                onChange={(e) => setInterval(e.target.value as 'monthly' | 'quarterly' | 'yearly' | 'custom')}
                className="w-full"
              >
                <option value="monthly">{t.contracts.intervalMonthly}</option>
                <option value="quarterly">{t.contracts.intervalQuarterly}</option>
                <option value="yearly">{t.contracts.intervalYearly}</option>
                <option value="custom">{t.contracts.intervalCustom}</option>
              </Select>
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.nextDueDate}
              </label>
              <Input type="date" value={nextDue} onChange={(e) => setNextDue(e.target.value)} className="font-data" />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.cancellationNoticeDays}
              </label>
              <Input type="number" min={0} value={noticeDays} onChange={(e) => setNoticeDays(e.target.value)} className="font-data" />
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.category}
              </label>
              <Select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} className="w-full">
                <option value="">{t.app.none}</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {translateCategoryName(c, locale)}
                  </option>
                ))}
              </Select>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.person}
              </label>
              <Select value={personId} onChange={(e) => setPersonId(e.target.value)} className="w-full">
                <option value="">{t.app.unassigned}</option>
                {persons.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">Status</label>
              <Select
                value={status}
                onChange={(e) => setStatus(e.target.value as 'active' | 'paused' | 'cancelled')}
                className="w-full"
              >
                <option value="active">{t.contracts.statusActive}</option>
                <option value="paused">{t.contracts.statusPaused}</option>
                <option value="cancelled">{t.contracts.statusCancelled}</option>
              </Select>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.kind}
              </label>
              <Select value={kind} onChange={(e) => setKind(e.target.value as 'expense' | 'income')} className="w-full">
                <option value="expense">{t.contracts.kindExpense}</option>
                <option value="income">{t.contracts.kindIncome}</option>
              </Select>
            </div>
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

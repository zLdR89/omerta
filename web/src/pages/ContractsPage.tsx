import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowUpRight,
  CalendarClock,
  Pause,
  Play,
  Plus,
  Repeat,
  Sparkles,
  Trash2,
  TrendingUp,
} from 'lucide-react';
import {
  api,
  type Category,
  type Contract,
  type PriceIncreaseAlert,
} from '../lib/api';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { formatBpsPercent, formatDate, formatMinor, parseMajorToMinor } from '../lib/money';
import { translateCategoryName } from '../lib/formatters';
import {
  Button,
  EmptyState,
  GlassPanel,
  Input,
  Modal,
  PersonBadge,
  Select,
  SkeletonRows,
  StatusPill,
} from '../components/ui';

export function ContractsPage() {
  const { activeWorkspace, persons } = useAuth();
  const { locale, t } = useI18n();

  const [loading, setLoading] = useState(true);
  const [detecting, setDetecting] = useState(false);
  const [contracts, setContracts] = useState<Contract[]>([]);
  const [alerts, setAlerts] = useState<PriceIncreaseAlert[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [personFilter, setPersonFilter] = useState('');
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

  const personMap = useMemo(() => {
    const m = new Map<string, { name: string; is_shared: boolean }>();
    for (const p of persons) m.set(p.id, { name: p.name, is_shared: p.is_shared });
    return m;
  }, [persons]);

  const monthlyTotalsByCurrency = useMemo(() => {
    const map = new Map<string, number>();
    for (const c of contracts) {
      if (c.status !== 'active') continue;
      // Integer approximation to monthly minor units (no floats).
      let monthlyMinor = c.amount_minor;
      if (c.interval === 'quarterly') monthlyMinor = Math.round(c.amount_minor / 3);
      else if (c.interval === 'yearly') monthlyMinor = Math.round(c.amount_minor / 12);
      else if (c.interval === 'custom' && c.interval_days > 0) {
        monthlyMinor = Math.round((c.amount_minor * 30) / c.interval_days);
      }
      map.set(c.currency, (map.get(c.currency) || 0) + monthlyMinor);
    }
    return Array.from(map.entries());
  }, [contracts]);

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
    setStatus(c.status);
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

  async function handleDelete(c: Contract) {
    if (!activeWorkspace) return;
    await api.deleteContract(activeWorkspace.id, c.id);
    await loadData();
  }

  const intervalLabel = (i: string) => {
    switch (i) {
      case 'monthly':
        return t.contracts.intervalMonthly;
      case 'quarterly':
        return t.contracts.intervalQuarterly;
      case 'yearly':
        return t.contracts.intervalYearly;
      default:
        return t.contracts.intervalCustom;
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.contracts.title}</h1>
          <p className="text-sm text-muted-foreground">{t.contracts.subtitle}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" onClick={() => void handleDetect()} disabled={detecting}>
            <Sparkles className="h-4 w-4" />
            <span>{detecting ? t.app.loading : t.contracts.detectButton}</span>
          </Button>
          <Button onClick={openCreate}>
            <Plus className="h-4 w-4" />
            <span>{t.contracts.addContract}</span>
          </Button>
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

      {/* Price Increase Alerts (Prominent) */}
      {alerts.length > 0 && (
        <GlassPanel variant="highlight" className="border-l-status-critical space-y-3">
          <div className="flex items-center gap-2">
            <TrendingUp className="h-5 w-5 status-critical" />
            <h2 className="text-base font-bold status-critical">
              {t.contracts.priceAlertsTitle} ({alerts.length})
            </h2>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {alerts.map((a, idx) => (
              <div
                key={`${a.provider_name}-${idx}`}
                className="rounded-md border border-status-critical/30 bg-status-critical/10 p-3 space-y-1"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-sm truncate">{a.provider_name}</span>
                  <StatusPill tone="critical">{formatBpsPercent(a.increase_bps, locale)}</StatusPill>
                </div>
                <div className="font-data text-xs text-muted-foreground">
                  {t.contracts.previousPrice}: {formatMinor(a.previous_amount_minor, a.currency, locale)} →{' '}
                  <span className="text-foreground font-semibold">
                    {formatMinor(a.current_amount_minor, a.currency, locale)}
                  </span>
                </div>
                <div className="font-data text-xs status-critical">
                  {t.contracts.increase}: {formatMinor(a.delta_minor, a.currency, locale, { showSign: true })}
                </div>
              </div>
            ))}
          </div>
        </GlassPanel>
      )}

      {/* Summary & Person Filter */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          {monthlyTotalsByCurrency.map(([cur, amt]) => (
            <GlassPanel key={cur} variant="compact" className="flex items-center gap-3">
              <span className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.contracts.monthlyTotal}
              </span>
              <span className="font-data text-lg font-bold text-primary">
                {formatMinor(amt, cur, locale)}
              </span>
            </GlassPanel>
          ))}
        </div>

        {persons.length > 0 && (
          <Select value={personFilter} onChange={(e) => setPersonFilter(e.target.value)} aria-label={t.contracts.person}>
            <option value="">{t.transactions.allPersons}</option>
            {persons.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </Select>
        )}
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
        <div className="grid gap-3 md:grid-cols-2">
          {contracts.map((c) => {
            const person = c.person_id ? personMap.get(c.person_id) : null;
            const hasPriceHike =
              c.previous_amount_minor != null && c.amount_minor > c.previous_amount_minor;
            return (
              <GlassPanel key={c.id} variant="compact" className="flex flex-col justify-between gap-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-semibold text-base truncate">{c.name}</span>
                      <StatusPill
                        tone={
                          c.status === 'active'
                            ? 'positive'
                            : c.status === 'paused'
                              ? 'warning'
                              : 'neutral'
                        }
                      >
                        {c.status === 'active'
                          ? t.contracts.statusActive
                          : c.status === 'paused'
                            ? t.contracts.statusPaused
                            : t.contracts.statusCancelled}
                      </StatusPill>
                      {hasPriceHike && <StatusPill tone="critical">+{formatMinor(c.amount_minor - (c.previous_amount_minor || 0), c.currency, locale)}</StatusPill>}
                    </div>
                    <div className="mt-1 flex items-center gap-2 flex-wrap text-xs text-muted-foreground">
                      <span>{c.provider_name}</span>
                      <span>•</span>
                      <span>{intervalLabel(c.interval)}</span>
                      {person && <PersonBadge name={person.name} isShared={person.is_shared} />}
                    </div>
                  </div>
                  <div className="text-right shrink-0">
                    <div className="font-data text-lg font-bold">
                      {formatMinor(c.amount_minor, c.currency, locale)}
                    </div>
                    <div className="font-data text-[11px] text-muted-foreground">
                      {c.detection_source} ({c.confidence_score}%)
                    </div>
                  </div>
                </div>

                <div className="flex items-center justify-between gap-2 border-t border-border/60 pt-2.5 text-xs">
                  <div className="flex items-center gap-3 text-muted-foreground font-data">
                    <span className="inline-flex items-center gap-1">
                      <CalendarClock className="h-3.5 w-3.5" />
                      {t.contracts.nextDue}: {formatDate(c.next_due_date, locale)}
                    </span>
                    {c.cancellation_notice_days > 0 && (
                      <span>
                        {t.contracts.noticeDays}: {c.cancellation_notice_days}
                        {t.contracts.daysUnit}
                      </span>
                    )}
                  </div>
                  <div className="flex items-center gap-1">
                    <Link to={`/transactions?contract_id=${c.id}`} title={t.phase25.viewContractTxs}>
                      <Button variant="ghost" size="sm">
                        <ArrowUpRight className="h-3.5 w-3.5" />
                      </Button>
                    </Link>
                    <Button variant="ghost" size="sm" onClick={() => openEdit(c)}>
                      {t.app.edit}
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => void handleTogglePause(c)}
                      title={c.status === 'active' ? t.contracts.pause : t.contracts.resume}
                    >
                      {c.status === 'active' ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => void handleDelete(c)} aria-label={t.app.delete}>
                      <Trash2 className="h-3.5 w-3.5 status-critical" />
                    </Button>
                  </div>
                </div>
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

import React, { useCallback, useEffect, useState } from 'react';
import { PiggyBank, Play, Plus, Tag, Trash2, Wand2 } from 'lucide-react';
import { api, type BudgetStatus, type Category, type Rule } from '../../lib/api';
import { useAccess } from '../../lib/access';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { formatMinor, parseMajorToMinor } from '../../lib/money';
import { translateCategoryName } from '../../lib/formatters';
import {
  Button,
  GlassPanel,
  InfoTip,
  Input,
  ProgressMeter,
  Select,
  StatusPill,
} from '../../components/ui';

export function RulesCategoriesTab() {
  const { activeWorkspace } = useAuth();
  const { locale, t } = useI18n();
  const { edit } = useAccess();

  const [rules, setRules] = useState<Rule[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [budgets, setBudgets] = useState<BudgetStatus[]>([]);
  const [applying, setApplying] = useState(false);
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  // New rule state
  const [rName, setRName] = useState('');
  const [rCp, setRCp] = useState('');
  const [rRemit, setRRemit] = useState('');
  const [rCat, setRCat] = useState('');
  const [rPriority, setRPriority] = useState('50');

  // New category state
  const [catName, setCatName] = useState('');

  // New budget state
  const [bCat, setBCat] = useState('');
  const [bPeriod, setBPeriod] = useState<'monthly' | 'yearly'>('monthly');
  const [bLimit, setBLimit] = useState('400.00');
  const [bThreshold, setBThreshold] = useState('80');

  const loadAll = useCallback(async () => {
    if (!activeWorkspace) return;
    const [rRes, cRes, bRes] = await Promise.all([
      api.listRules(activeWorkspace.id),
      api.listCategories(activeWorkspace.id),
      api.budgetStatus(activeWorkspace.id).catch(() => ({ statuses: [] })),
    ]);
    setRules(rRes.rules || []);
    setCategories(cRes.categories || []);
    setBudgets(bRes.statuses || []);
  }, [activeWorkspace]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  async function handleCreateRule(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !rName.trim()) return;
    setError('');
    try {
      await api.createRule(activeWorkspace.id, {
        name: rName.trim(),
        priority: parseInt(rPriority, 10) || 50,
        enabled: true,
        match_conditions: {
          ...(rCp.trim() ? { counterparty_contains: rCp.trim() } : {}),
          ...(rRemit.trim() ? { remittance_contains: rRemit.trim() } : {}),
        },
        actions: {
          ...(rCat ? { assign_category_id: rCat } : {}),
        },
      });
      setRName('');
      setRCp('');
      setRRemit('');
      setRCat('');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create rule');
    }
  }

  async function handleToggleRule(rule: Rule) {
    if (!activeWorkspace) return;
    await api.updateRule(activeWorkspace.id, rule.id, {
      name: rule.name,
      priority: rule.priority,
      enabled: !rule.enabled,
      match_conditions: rule.match_conditions,
      actions: rule.actions,
    });
    await loadAll();
  }

  async function handleDeleteRule(ruleId: string) {
    if (!activeWorkspace) return;
    await api.deleteRule(activeWorkspace.id, ruleId);
    await loadAll();
  }

  async function handleApplyRules() {
    if (!activeWorkspace) return;
    setApplying(true);
    try {
      const res = await api.applyRules(activeWorkspace.id);
      setBanner(`${t.settings.rules.appliedResult} ${res.transactions_updated}`);
      await loadAll();
    } finally {
      setApplying(false);
    }
  }

  async function handleCreateCategory(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !catName.trim()) return;
    await api.createCategory(activeWorkspace.id, { name: catName.trim() });
    setCatName('');
    await loadAll();
  }

  async function handleCreateBudget(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !bCat) return;
    const limitMinor = parseMajorToMinor(bLimit);
    if (limitMinor === null || limitMinor <= 0) {
      setError('Invalid budget limit');
      return;
    }
    setError('');
    try {
      await api.createBudget(activeWorkspace.id, {
        category_id: bCat,
        period: bPeriod,
        limit_minor: limitMinor,
        currency: activeWorkspace.default_currency || 'EUR',
        alert_threshold_pct: parseInt(bThreshold, 10) || 80,
      });
      setBCat('');
      setBLimit('400.00');
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create budget');
    }
  }

  async function handleDeleteBudget(budgetId: string) {
    if (!activeWorkspace) return;
    await api.deleteBudget(activeWorkspace.id, budgetId);
    await loadAll();
  }

  const catLabelById = (id?: string | null) => {
    const raw = categories.find((c) => c.id === id)?.name;
    return raw ? translateCategoryName(raw, locale) : id;
  };

  return (
    <div className="space-y-6">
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

      {/* Category Budgets */}
      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <PiggyBank className="h-4 w-4 text-primary" />
          <h2 className="text-base font-bold">{t.phase25.budgetsTitle}</h2>
          <InfoTip title={t.phase25.tips.budgetTitle} text={t.phase25.tips.budget} />
        </div>

        {budgets.length > 0 && (
          <div className="grid gap-3 sm:grid-cols-2">
            {budgets.map((b) => {
              const tone =
                b.status === 'exceeded' ? 'critical' : b.status === 'warning' ? 'warning' : 'positive';
              return (
                <div
                  key={b.budget_id}
                  className="rounded-md border border-border bg-muted/25 p-3 space-y-2"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2 min-w-0">
                      <span className="font-semibold text-sm truncate">
                        {translateCategoryName(b.category_name, locale)}
                      </span>
                      <StatusPill tone={tone}>{b.percent_used}%</StatusPill>
                      <span className="text-[11px] font-data text-muted-foreground">{b.period_label}</span>
                    </div>
                    {edit && <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => void handleDeleteBudget(b.budget_id)}
                      aria-label={t.app.delete}
                    >
                      <Trash2 className="h-3.5 w-3.5 status-critical" />
                    </Button>}
                  </div>
                  <ProgressMeter percent={Math.min(100, b.percent_used)} tone={tone} />
                  <div className="flex items-center justify-between text-xs font-data text-muted-foreground">
                    <span>
                      {formatMinor(b.spent_minor, b.currency, locale)} /{' '}
                      {formatMinor(b.limit_minor, b.currency, locale)}
                    </span>
                    <span>
                      {t.phase25.budgetThreshold}: {b.alert_threshold_pct}%
                    </span>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {edit && <form onSubmit={handleCreateBudget} className="grid gap-2.5 sm:grid-cols-5 border-t border-border pt-4">
          <Select value={bCat} onChange={(e) => setBCat(e.target.value)} required>
            <option value="">{t.transactions.assignCategory}</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {translateCategoryName(c.name, locale)}
              </option>
            ))}
          </Select>
          <Select value={bPeriod} onChange={(e) => setBPeriod(e.target.value as 'monthly' | 'yearly')}>
            <option value="monthly">{t.phase25.budgetMonthly}</option>
            <option value="yearly">{t.phase25.budgetYearly}</option>
          </Select>
          <Input
            value={bLimit}
            onChange={(e) => setBLimit(e.target.value)}
            placeholder={t.phase25.budgetLimit}
            className="font-data"
            required
          />
          <Input
            type="number"
            min={1}
            max={100}
            value={bThreshold}
            onChange={(e) => setBThreshold(e.target.value)}
            placeholder={t.phase25.budgetThreshold}
            title={t.phase25.budgetThreshold}
            className="font-data"
          />
          <Button type="submit">
            <Plus className="h-4 w-4" />
            <span>{t.phase25.addBudget}</span>
          </Button>
        </form>}
      </GlassPanel>

      {/* Deterministic Rules */}
      <GlassPanel className="space-y-4">
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <div className="flex items-center gap-2">
            <Wand2 className="h-4 w-4 text-primary" />
            <h2 className="text-base font-bold">{t.settings.rules.title}</h2>
          </div>
          {edit && <Button size="sm" variant="secondary" disabled={applying} onClick={() => void handleApplyRules()}>
            <Play className="h-3.5 w-3.5" />
            <span>{applying ? t.app.loading : t.settings.rules.applyNow}</span>
          </Button>}
        </div>

        <div className="space-y-2">
          {rules.map((r) => (
            <div
              key={r.id}
              className="rounded-md border border-border bg-muted/25 p-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="space-y-1 min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-semibold text-sm">{r.name}</span>
                  <StatusPill tone={r.enabled ? 'positive' : 'neutral'}>
                    {r.enabled ? t.settings.rules.enabled : t.settings.rules.disabled}
                  </StatusPill>
                  <span className="font-data text-xs text-muted-foreground">P{r.priority}</span>
                </div>
                <div className="font-data text-xs text-muted-foreground">
                  {r.match_conditions.counterparty_contains && `cp~"${r.match_conditions.counterparty_contains}" `}
                  {r.match_conditions.remittance_contains && `memo~"${r.match_conditions.remittance_contains}" `}
                  {r.actions.assign_category_id && `→ ${catLabelById(r.actions.assign_category_id)}`}
                </div>
              </div>
              <div className="flex items-center gap-1.5">
                {edit && <Button size="sm" variant="outline" onClick={() => void handleToggleRule(r)}>
                  {r.enabled ? t.settings.rules.disabled : t.settings.rules.enabled}
                </Button>}
                {edit && <Button size="sm" variant="ghost" onClick={() => void handleDeleteRule(r.id)} aria-label={t.app.delete}>
                  <Trash2 className="h-3.5 w-3.5 status-critical" />
                </Button>}
              </div>
            </div>
          ))}
        </div>

        {edit && <form onSubmit={handleCreateRule} className="grid gap-2.5 sm:grid-cols-5 border-t border-border pt-4">
          <Input placeholder={t.transactions.ruleName} value={rName} onChange={(e) => setRName(e.target.value)} required />
          <Input placeholder={t.transactions.counterpartyContains} value={rCp} onChange={(e) => setRCp(e.target.value)} />
          <Input placeholder={t.transactions.remittanceContains} value={rRemit} onChange={(e) => setRRemit(e.target.value)} />
          <Select value={rCat} onChange={(e) => setRCat(e.target.value)}>
            <option value="">{t.transactions.assignCategory}</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {translateCategoryName(c.name, locale)}
              </option>
            ))}
          </Select>
          <div className="flex gap-2">
            <Input
              type="number"
              value={rPriority}
              onChange={(e) => setRPriority(e.target.value)}
              className="w-16 font-data"
              title={t.settings.rules.priority}
            />
            <Button type="submit" className="flex-1">
              <Plus className="h-4 w-4" />
              <span>{t.app.create}</span>
            </Button>
          </div>
        </form>}
      </GlassPanel>

      {/* Categories */}
      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <Tag className="h-4 w-4 text-primary" />
          <h2 className="text-base font-bold">{t.settings.rules.categoriesTitle}</h2>
        </div>

        <div className="flex flex-wrap gap-2">
          {categories.map((c) => (
            <StatusPill key={c.id} tone={c.is_system ? 'neutral' : 'primary'}>
              <span>{translateCategoryName(c.name, locale)}</span>
              {c.is_system && <span className="opacity-70">• {t.settings.rules.systemTag}</span>}
            </StatusPill>
          ))}
        </div>

        {edit && <form onSubmit={handleCreateCategory} className="flex gap-2 border-t border-border pt-4">
          <Input
            placeholder={t.settings.rules.categoryName}
            value={catName}
            onChange={(e) => setCatName(e.target.value)}
            className="max-w-xs"
            required
          />
          <Button type="submit" size="sm">
            <Plus className="h-3.5 w-3.5" />
            <span>{t.settings.rules.addCategory}</span>
          </Button>
        </form>}
      </GlassPanel>
    </div>
  );
}

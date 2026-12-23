import type { Account, MonthlyBalance, MonthlyCashflowBucket, MonthlyCategorySpend } from './api';
import { accountGroupOf, typePurpose, type AccountPurpose } from './accounts';

export function monthKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

/** The last `count` month keys up to and including the month of `now`, oldest first. */
export function monthList(count: number, now: Date): string[] {
  const out: string[] = [];
  for (let i = count - 1; i >= 0; i--) out.push(monthKey(new Date(now.getFullYear(), now.getMonth() - i, 1)));
  return out;
}

export interface MonthAverages {
  months: number;
  inflowMinor: number;
  outflowMinor: number;
  netMinor: number;
  /** Share of income kept, in basis points (2500 = 25 %), or null without income. */
  savingsRateBps: number | null;
}

/** Averages over the complete months (the running month left out) that have bookings. */
export function completeMonthAverages(monthly: MonthlyCashflowBucket[], currency: string, now: Date): MonthAverages {
  const current = monthKey(now);
  const done = monthly.filter((m) => m.currency === currency && m.month < current && m.tx_count > 0);
  const n = done.length;
  if (n === 0) return { months: 0, inflowMinor: 0, outflowMinor: 0, netMinor: 0, savingsRateBps: null };
  const inflow = done.reduce((s, m) => s + m.inflow_minor, 0);
  const outflow = done.reduce((s, m) => s + Math.abs(m.outflow_minor), 0);
  return {
    months: n,
    inflowMinor: Math.round(inflow / n),
    outflowMinor: Math.round(outflow / n),
    netMinor: Math.round((inflow - outflow) / n),
    savingsRateBps: inflow > 0 ? Math.round(((inflow - outflow) * 10000) / inflow) : null,
  };
}

/**
 * Month-end balances in one currency from the first month with bookings, leading
 * unchanged months dropped, so months before any data do not show as a flat line.
 */
export function balanceSeries(
  history: MonthlyBalance[],
  monthly: MonthlyCashflowBucket[],
  currency: string
): { month: string; minor: number }[] {
  const first = monthly
    .filter((m) => m.currency === currency && m.tx_count > 0)
    .map((m) => m.month)
    .sort()[0];
  const out = history
    .filter((h) => h.currency === currency && (!first || h.month >= first))
    .map((h) => ({ month: h.month, minor: h.balance_minor }));
  // Months before the tracked accounts moved at all say nothing; start one before the first change.
  while (out.length > 2 && out[0].minor === out[1].minor) out.shift();
  return out;
}

export interface WealthPart {
  key: AccountPurpose;
  minor: number;
}

/**
 * Where the money sits: accounts by purpose (custom groups by their type), the depot
 * counted as invested. Card debt nets against everyday money.
 */
export function wealthSplit(accounts: Account[], currency: string, depotMinor: number): WealthPart[] {
  const sums: Record<AccountPurpose, number> = { everyday: 0, savings: 0, invest: depotMinor, other: 0 };
  for (const a of accounts) {
    if (a.currency !== currency) continue;
    const g = accountGroupOf(a);
    const purpose = 'purpose' in g ? g.purpose : typePurpose(a.account_type);
    sums[a.account_type === 'card' || a.account_type === 'credit_card' ? 'everyday' : purpose] += a.balance_minor;
  }
  return (['everyday', 'savings', 'invest', 'other'] as AccountPurpose[]).map((key) => ({ key, minor: sums[key] }));
}

/** Key for spending without a category (never a real id). */
export const UNCATEGORISED = '_none';

export function categoryKey(c: Pick<MonthlyCategorySpend, 'category_id' | 'category_name'>): string {
  return c.category_id || UNCATEGORISED;
}

/** Categories by total spending in the window, largest first. */
export function topCategories(
  rows: MonthlyCategorySpend[],
  currency: string
): { key: string; name: string; totalMinor: number }[] {
  const totals = new Map<string, { key: string; name: string; totalMinor: number }>();
  for (const r of rows) {
    if (r.currency !== currency) continue;
    const k = categoryKey(r);
    const e = totals.get(k) || { key: k, name: r.category_name, totalMinor: 0 };
    e.totalMinor += r.outflow_minor;
    totals.set(k, e);
  }
  return [...totals.values()].sort((a, b) => b.totalMinor - a.totalMinor);
}

/** One category's spending per month, with zero for months without any. */
export function categorySeries(
  rows: MonthlyCategorySpend[],
  currency: string,
  key: string,
  months: string[]
): { month: string; minor: number }[] {
  const by = new Map<string, number>();
  for (const r of rows) if (r.currency === currency && categoryKey(r) === key) by.set(r.month, r.outflow_minor);
  return months.map((m) => ({ month: m, minor: by.get(m) || 0 }));
}

/** Analysis period sizes in months. */
export const PERIODS = [1, 3, 6, 12] as const;
export type PeriodMonths = (typeof PERIODS)[number];
/** Months of history fetched once; the period can be stepped back inside it. */
export const HISTORY_MONTHS = 24;

/**
 * Month keys of a period: `size` months ending `offset` periods before the running month
 * (offset 0 = the period that contains today), oldest first.
 */
export function periodWindow(size: number, offset: number, now: Date): string[] {
  const end = new Date(now.getFullYear(), now.getMonth() - offset * size, 1);
  return monthList(size, end);
}

/** Whether the period one step further back still lies inside the fetched history. */
export function canStepBack(size: number, offset: number, now: Date): boolean {
  const earliest = monthList(HISTORY_MONTHS, now)[0];
  return periodWindow(size, offset + 1, now)[0] >= earliest;
}

export interface PeriodTotals {
  inflowMinor: number;
  outflowMinor: number;
  netMinor: number;
  savingsRateBps: number | null;
}

/** Income, spending and net for exactly the months of the period (transfers excluded server-side). */
export function periodTotals(monthly: MonthlyCashflowBucket[], currency: string, months: string[]): PeriodTotals {
  const set = new Set(months);
  let inflow = 0;
  let outflow = 0;
  for (const m of monthly) {
    if (m.currency !== currency || !set.has(m.month)) continue;
    inflow += m.inflow_minor;
    outflow += Math.abs(m.outflow_minor);
  }
  return {
    inflowMinor: inflow,
    outflowMinor: outflow,
    netMinor: inflow - outflow,
    savingsRateBps: inflow > 0 ? Math.round(((inflow - outflow) * 10000) / inflow) : null,
  };
}

/**
 * Monthly averages for a period: over its complete months (the running month left out).
 * A one-month period averages the six complete months up to it, so the figure means something.
 */
export function periodAverages(
  monthly: MonthlyCashflowBucket[],
  currency: string,
  months: string[],
  now: Date
): MonthAverages {
  const last = months[months.length - 1];
  const basis =
    months.length === 1
      ? monthList(7, new Date(Number(last.slice(0, 4)), Number(last.slice(5, 7)) - 1, 1))
      : months;
  const current = monthKey(now);
  const set = new Set(basis.filter((m) => m < current));
  if (months.length === 1 && set.size > 6) set.delete([...set].sort()[0]);
  const scoped = monthly.filter((m) => set.has(m.month));
  return completeMonthAverages(scoped, currency, now);
}

/** Spending per category inside the period, largest first. */
export function periodCategories(
  rows: MonthlyCategorySpend[],
  currency: string,
  months: string[]
): { key: string; categoryId?: string; name: string; totalMinor: number }[] {
  const set = new Set(months);
  const totals = new Map<string, { key: string; categoryId?: string; name: string; totalMinor: number }>();
  for (const r of rows) {
    if (r.currency !== currency || !set.has(r.month) || r.outflow_minor <= 0) continue;
    const k = categoryKey(r);
    const e = totals.get(k) || { key: k, categoryId: r.category_id, name: r.category_name, totalMinor: 0 };
    e.totalMinor += r.outflow_minor;
    totals.set(k, e);
  }
  return [...totals.values()].sort((a, b) => b.totalMinor - a.totalMinor);
}

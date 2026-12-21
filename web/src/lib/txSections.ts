import type { CurrencyForecast, Transaction } from './api';

/** One expected booking from a contract (expenses negative, income positive). */
export interface ForecastItem {
  key: string;
  name: string;
  /** YYYY-MM-DD */
  date: string;
  amountMinor: number;
  contractId?: string;
}

export type TxSection =
  | { kind: 'forecast'; month: string; items: ForecastItem[]; balanceAfter: number | null }
  | { kind: 'pending'; txs: Transaction[]; balanceAfter: number | null }
  | { kind: 'day'; day: string; txs: Transaction[]; balanceAfter: number | null };

function ymd(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** Days from today to the last day of the month `monthsAhead` after the current one (inclusive). */
export function horizonDaysFor(monthsAhead: number, now: Date): number {
  const end = new Date(now.getFullYear(), now.getMonth() + 1 + monthsAhead, 0);
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.round((end.getTime() - today.getTime()) / 86_400_000) + 1;
}

/** Expected expenses and income from today up to the end of the month `monthsAhead` ahead. */
export function forecastItems(fc: CurrencyForecast | undefined, now: Date, monthsAhead: number): ForecastItem[] {
  if (!fc) return [];
  const today = ymd(now);
  const end = ymd(new Date(now.getFullYear(), now.getMonth() + 1 + monthsAhead, 0));
  const out: ForecastItem[] = [];
  const add = (o: CurrencyForecast['upcoming_obligations'][number], sign: 1 | -1) => {
    const date = o.due_date.slice(0, 10);
    if (date < today || date > end) return;
    out.push({
      key: `${o.contract_id || o.provider_name}@${date}`,
      name: o.provider_name,
      date,
      amountMinor: sign * Math.abs(o.amount_minor),
      contractId: o.contract_id,
    });
  };
  for (const o of fc.upcoming_obligations || []) add(o, -1);
  for (const o of fc.upcoming_income || []) add(o, 1);
  return out.sort((a, b) => (a.date === b.date ? a.amountMinor - b.amountMinor : a.date < b.date ? -1 : 1));
}

/**
 * Splits the booking list into forecast months (furthest first), pending bookings and
 * days, each with the balance after it. `balanceMinor` is today's booked balance, or null
 * when the list is filtered and a running balance would be wrong.
 */
export function buildTxSections(txs: Transaction[], balanceMinor: number | null, forecast: ForecastItem[]): TxSection[] {
  const pending = txs.filter((t) => t.status === 'pending');
  const booked = txs.filter((t) => t.status !== 'pending').sort((a, b) => (a.booking_date < b.booking_date ? 1 : -1));
  const pendingSum = pending.reduce((s, t) => s + t.amount_minor, 0);
  const afterPending = balanceMinor === null ? null : balanceMinor + pendingSum;
  const out: TxSection[] = [];

  const months = [...new Set(forecast.map((f) => f.date.slice(0, 7)))].sort();
  const monthSections: TxSection[] = [];
  let running = afterPending;
  for (const m of months) {
    const items = forecast.filter((f) => f.date.slice(0, 7) === m);
    if (running !== null) running += items.reduce((s, f) => s + f.amountMinor, 0);
    monthSections.push({ kind: 'forecast', month: m, items: [...items].reverse(), balanceAfter: running });
  }
  out.push(...monthSections.reverse());

  if (pending.length > 0) out.push({ kind: 'pending', txs: pending, balanceAfter: afterPending });

  let bal = balanceMinor;
  let day: string | null = null;
  let bucket: Transaction[] = [];
  const flush = () => {
    if (day === null) return;
    out.push({ kind: 'day', day, txs: bucket, balanceAfter: bal });
    if (bal !== null) bal -= bucket.reduce((s, t) => s + t.amount_minor, 0);
  };
  for (const t of booked) {
    const d = t.booking_date.slice(0, 10);
    if (d !== day) {
      flush();
      day = d;
      bucket = [];
    }
    bucket.push(t);
  }
  flush();
  return out;
}

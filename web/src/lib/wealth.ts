import type { MonthlyCashflowBucket } from './api';

/** Days from today to the end of the month, today included. */
export function daysToMonthEnd(now: Date): number {
  const end = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  return end.getDate() - now.getDate() + 1;
}

function monthKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

/**
 * Average monthly spending over the last `months` complete months that have bookings
 * (the running month is left out). Internal transfers are already excluded server-side.
 */
export function avgMonthlyOutflow(
  monthly: MonthlyCashflowBucket[],
  currency: string,
  now: Date,
  months = 3
): number {
  const current = monthKey(now);
  const past = monthly
    .filter((m) => m.currency === currency && m.month < current && m.outflow_minor !== 0)
    .sort((a, b) => b.month.localeCompare(a.month))
    .slice(0, months);
  if (past.length === 0) return 0;
  const sum = past.reduce((s, m) => s + Math.abs(m.outflow_minor), 0);
  return Math.round(sum / past.length);
}

/** Months of average spending that liquid money covers, in tenths (42 = 4.2), or null. */
export function emergencyFundTenths(liquidMinor: number, avgOutflowMinor: number): number | null {
  if (avgOutflowMinor <= 0) return null;
  return Math.max(0, Math.floor((liquidMinor * 10) / avgOutflowMinor));
}

export type EmergencyLevel = 'low' | 'ok' | 'good';

/** Common guidance: below 3 months is thin, 3-6 is fine, 6+ is comfortable. */
export function emergencyLevel(tenths: number): EmergencyLevel {
  if (tenths < 30) return 'low';
  if (tenths < 60) return 'ok';
  return 'good';
}

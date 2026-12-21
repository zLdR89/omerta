import { describe, expect, it } from 'vitest';
import type { CurrencyForecast, Transaction } from './api';
import { buildTxSections, forecastItems, horizonDaysFor } from './txSections';

const tx = (id: string, date: string, amount: number, status: 'booked' | 'pending' = 'booked') =>
  ({ id, booking_date: `${date}T00:00:00Z`, amount_minor: amount, currency: 'EUR', status }) as Transaction;

describe('transaction sections', () => {
  const now = new Date(2026, 11, 19);

  it('computes horizons to month ends', () => {
    expect(horizonDaysFor(0, now)).toBe(13);
    expect(horizonDaysFor(1, now)).toBe(44);
  });

  it('collects expenses and income inside the horizon', () => {
    const fc = {
      currency: 'EUR',
      upcoming_obligations: [
        { provider_name: 'Rent', due_date: '2026-12-24T00:00:00Z', amount_minor: 1000, currency: 'EUR' },
        { provider_name: 'Late', due_date: '2027-02-01T00:00:00Z', amount_minor: 5, currency: 'EUR' },
      ],
      upcoming_income: [{ provider_name: 'Salary', due_date: '2027-01-01T00:00:00Z', amount_minor: 3000, currency: 'EUR' }],
    } as unknown as CurrencyForecast;
    expect(forecastItems(fc, now, 0).map((f) => f.amountMinor)).toEqual([-1000]);
    expect(forecastItems(fc, now, 1).map((f) => f.amountMinor)).toEqual([-1000, 3000]);
  });

  it('runs the balance through forecast, pending and days', () => {
    const txs = [tx('p', '2026-12-19', -50, 'pending'), tx('a', '2026-12-18', -20), tx('b', '2026-12-18', -30), tx('c', '2026-12-17', 100)];
    const fc = [
      { key: 'r', name: 'Rent', date: '2026-12-24', amountMinor: -1000 },
      { key: 's', name: 'Salary', date: '2027-01-01', amountMinor: 3000 },
    ];
    const s = buildTxSections(txs, 5000, fc);
    expect(s.map((x) => x.kind)).toEqual(['forecast', 'forecast', 'pending', 'day', 'day']);
    expect(s.map((x) => x.balanceAfter)).toEqual([6950, 3950, 4950, 5000, 5050]);
    expect(s[0].kind === 'forecast' && s[0].month).toBe('2027-01');
    expect(buildTxSections(txs, null, []).every((x) => x.balanceAfter === null)).toBe(true);
  });
});

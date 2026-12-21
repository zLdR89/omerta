import { describe, expect, it } from 'vitest';
import type { Account, MonthlyCashflowBucket, MonthlyCategorySpend } from './api';
import {
  balanceSeries,
  canStepBack,
  categorySeries,
  completeMonthAverages,
  monthList,
  periodAverages,
  periodCategories,
  periodTotals,
  periodWindow,
  topCategories,
  wealthSplit,
} from './analytics';

const m = (month: string, inflow: number, outflow: number, tx = 3): MonthlyCashflowBucket => ({
  month,
  currency: 'EUR',
  inflow_minor: inflow,
  outflow_minor: outflow,
  net_minor: inflow - outflow,
  tx_count: tx,
});

describe('analytics helpers', () => {
  const now = new Date(2026, 11, 19);

  it('lists months up to now', () => {
    expect(monthList(3, now)).toEqual(['2026-10', '2026-11', '2026-12']);
  });

  it('averages complete months only and derives the savings rate', () => {
    const a = completeMonthAverages([m('2026-10', 4000, 3000), m('2026-11', 6000, 3000), m('2026-12', 9000, 10), m('2026-09', 0, 0, 0)], 'EUR', now);
    expect(a).toEqual({ months: 2, inflowMinor: 5000, outflowMinor: 3000, netMinor: 2000, savingsRateBps: 4000 });
    expect(completeMonthAverages([], 'EUR', now).savingsRateBps).toBeNull();
  });

  it('starts the balance series at the first month with bookings', () => {
    const s = balanceSeries(
      [
        { month: '2026-09', currency: 'EUR', balance_minor: 1 },
        { month: '2026-10', currency: 'EUR', balance_minor: 2 },
        { month: '2026-10', currency: 'USD', balance_minor: 9 },
      ],
      [m('2026-09', 0, 0, 0), m('2026-10', 1, 1)],
      'EUR'
    );
    expect(s).toEqual([{ month: '2026-10', minor: 2 }]);
    const flat = balanceSeries(
      ['2026-08', '2026-09', '2026-10', '2026-11'].map((month, i) => ({ month, currency: 'EUR', balance_minor: i < 3 ? 5 : 9 })),
      [m('2026-08', 1, 1)],
      'EUR'
    );
    expect(flat.map((p) => p.month)).toEqual(['2026-10', '2026-11']);
  });

  it('splits wealth by purpose with card debt netted into everyday money', () => {
    const acc = (account_type: string, balance_minor: number, group_name = ''): Account =>
      ({ id: account_type + balance_minor, currency: 'EUR', account_type, balance_minor, group_name }) as Account;
    const parts = wealthSplit(
      [acc('checking', 1000), acc('card', -200), acc('savings', 5000), acc('checking', 700, '@savings'), acc('checking', 50, 'Holiday')],
      'EUR',
      3000
    );
    expect(parts).toEqual([
      { key: 'everyday', minor: 850 },
      { key: 'savings', minor: 5700 },
      { key: 'invest', minor: 3000 },
      { key: 'other', minor: 0 },
    ]);
  });

  it('ranks categories and fills missing months with zero', () => {
    const rows: MonthlyCategorySpend[] = [
      { month: '2026-10', currency: 'EUR', category_id: 'h', category_name: 'Housing', outflow_minor: 100 },
      { month: '2026-12', currency: 'EUR', category_id: 'h', category_name: 'Housing', outflow_minor: 120 },
      { month: '2026-11', currency: 'EUR', category_id: 'f', category_name: 'Groceries', outflow_minor: 300 },
    ];
    expect(topCategories(rows, 'EUR').map((c) => c.key)).toEqual(['f', 'h']);
    expect(categorySeries(rows, 'EUR', 'h', monthList(3, now)).map((p) => p.minor)).toEqual([100, 0, 120]);
  });
});

describe("analysis periods", () => {
  const now = new Date(2026, 11, 19);
  const bucket = (month: string, inflow: number, outflow: number) => ({
    month,
    currency: "EUR",
    inflow_minor: inflow,
    outflow_minor: outflow,
    net_minor: inflow - outflow,
    tx_count: 3,
  });
  const monthly = [
    bucket("2026-06", 100, 50),
    bucket("2026-07", 100, 60),
    bucket("2026-08", 100, 70),
    bucket("2026-09", 100, 80),
    bucket("2026-10", 100, 90),
    bucket("2026-11", 100, 40),
    bucket("2026-12", 100, 10),
  ];

  it("builds and steps windows", () => {
    expect(periodWindow(1, 0, now)).toEqual(["2026-12"]);
    expect(periodWindow(3, 1, now)).toEqual(["2026-07", "2026-08", "2026-09"]);
    expect(canStepBack(12, 0, now)).toBe(true);
    expect(canStepBack(12, 1, now)).toBe(false);
  });

  it("totals exactly the window", () => {
    const t = periodTotals(monthly, "EUR", ["2026-11", "2026-12"]);
    expect(t).toEqual({ inflowMinor: 200, outflowMinor: 50, netMinor: 150, savingsRateBps: 7500 });
  });

  it("averages complete months; one month uses the six before", () => {
    expect(periodAverages(monthly, "EUR", ["2026-10", "2026-11", "2026-12"], now).months).toBe(2);
    const one = periodAverages(monthly, "EUR", ["2026-12"], now);
    expect(one.months).toBe(6);
    expect(one.outflowMinor).toBe(65);
  });

  it("ranks categories inside the window", () => {
    const rows = [
      { month: "2026-12", currency: "EUR", category_id: "a", category_name: "A", outflow_minor: 10 },
      { month: "2026-11", currency: "EUR", category_id: "b", category_name: "B", outflow_minor: 99 },
      { month: "2026-12", currency: "EUR", category_name: "", outflow_minor: 20 },
    ];
    expect(periodCategories(rows, "EUR", ["2026-12"]).map((c) => c.key)).toEqual(["_none", "a"]);
  });
});

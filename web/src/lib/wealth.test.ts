import { describe, expect, it } from 'vitest';
import { avgMonthlyOutflow, daysToMonthEnd, emergencyFundTenths, emergencyLevel } from './wealth';

const m = (month: string, outflow: number, currency = 'EUR') => ({
  month,
  currency,
  inflow_minor: 0,
  outflow_minor: outflow,
  net_minor: -outflow,
  tx_count: 1,
});

describe('wealth helpers', () => {
  it('counts days to month end including today', () => {
    expect(daysToMonthEnd(new Date(2026, 11, 19))).toBe(13);
    expect(daysToMonthEnd(new Date(2026, 1, 28))).toBe(1);
  });

  it('averages the last complete months only', () => {
    const now = new Date(2026, 11, 19);
    const data = [m('2026-12', 99999), m('2026-11', 3000), m('2026-10', 2000), m('2026-09', 1000), m('2026-08', 50000), m('2026-11', 7777, 'USD')];
    expect(avgMonthlyOutflow(data, 'EUR', now)).toBe(2000);
    expect(avgMonthlyOutflow([m('2026-12', 500)], 'EUR', now)).toBe(0);
  });

  it('expresses the emergency fund in months', () => {
    expect(emergencyFundTenths(840000, 200000)).toBe(42);
    expect(emergencyFundTenths(-5, 100)).toBe(0);
    expect(emergencyFundTenths(1000, 0)).toBeNull();
    expect(emergencyLevel(29)).toBe('low');
    expect(emergencyLevel(30)).toBe('ok');
    expect(emergencyLevel(60)).toBe('good');
  });
});

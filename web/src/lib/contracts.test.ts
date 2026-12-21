import { describe, expect, it } from "vitest";
import type { Contract } from "./api";
import { groupContracts, isSuggestion, monthlyMinor, sumByCurrency, yearlyMinor } from "./contracts";

const c = (over: Partial<Contract>): Contract => ({
  id: "c",
  workspace_id: "w",
  name: "Gym",
  provider_name: "Gym",
  amount_minor: 1200,
  currency: "EUR",
  interval: "monthly",
  interval_days: 30,
  cancellation_notice_days: 0,
  confidence_score: 90,
  detection_source: "heuristic",
  status: "active",
  ...over,
});

describe("contracts", () => {
  it("normalises to month and year without floats", () => {
    expect(monthlyMinor(c({ amount_minor: 1000, interval: "quarterly" }))).toBe(333);
    expect(monthlyMinor(c({ amount_minor: 12000, interval: "yearly" }))).toBe(1000);
    expect(monthlyMinor(c({ amount_minor: 1400, interval: "custom", interval_days: 14 }))).toBe(3000);
    expect(yearlyMinor(c({ amount_minor: 1000 }))).toBe(12000);
    expect(yearlyMinor(c({ amount_minor: 3000, interval: "quarterly" }))).toBe(12000);
    expect(yearlyMinor(c({ amount_minor: 100, interval: "custom", interval_days: 7 }))).toBe(5214);
  });

  it("groups by interval with inactive last and sorts by due date", () => {
    const groups = groupContracts([
      c({ id: "y", interval: "yearly" }),
      c({ id: "m2", next_due_date: "2026-12-30T00:00:00Z" }),
      c({ id: "p", status: "paused" }),
      c({ id: "m1", next_due_date: "2026-12-20T00:00:00Z" }),
      c({ id: "q", interval: "quarterly" }),
    ]);
    expect(groups.map((g) => `${g.key}:${g.contracts.map((x) => x.id).join(",")}`)).toEqual([
      "monthly:m1,m2",
      "quarterly:q",
      "yearly:y",
      "inactive:p",
    ]);
  });

  it("flags unconfirmed detections and sums per currency", () => {
    expect(isSuggestion(c({ confidence_score: 60 }))).toBe(true);
    expect(isSuggestion(c({ confidence_score: 60, detection_source: "manual" }))).toBe(false);
    expect(sumByCurrency([c({}), c({ amount_minor: 300 }), c({ currency: "USD", amount_minor: 5 })], (x) => x.amount_minor)).toEqual([
      { currency: "EUR", minor: 1500 },
      { currency: "USD", minor: 5 },
    ]);
  });
});

import { contractGroupOf, summariseContracts as summarise } from "./contracts";

describe("contract groups and summary", () => {
  const mk = (o: Partial<Contract>): Contract =>
    ({
      id: o.name || "c",
      name: "c",
      provider_name: "p",
      amount_minor: 1200,
      currency: "EUR",
      interval: "monthly",
      interval_days: 30,
      status: "active",
      detection_source: "heuristic",
      confidence_score: 95,
      ...o,
    }) as Contract;

  it("puts income, ended and unconfirmed contracts into their own groups", () => {
    expect(contractGroupOf(mk({}))).toBe("monthly");
    expect(contractGroupOf(mk({ kind: "income" }))).toBe("income");
    expect(contractGroupOf(mk({ lapsed: true }))).toBe("lapsed");
    expect(contractGroupOf(mk({ confidence_score: 60 }))).toBe("suggestions");
    expect(contractGroupOf(mk({ status: "paused", lapsed: true }))).toBe("inactive");
  });

  it("averages costs per month and keeps income apart", () => {
    const s = summarise(
      [
        mk({ amount_minor: 1000 }),
        mk({ interval: "quarterly", interval_days: 90, amount_minor: 3000 }),
        mk({ interval: "yearly", interval_days: 365, amount_minor: 12000 }),
        mk({ kind: "income", amount_minor: 300000 }),
        mk({ lapsed: true, amount_minor: 99999 }),
        mk({ confidence_score: 50, amount_minor: 88888 }),
      ],
      "EUR"
    );
    expect(s.monthlyCostMinor).toBe(1000 + 1000 + 1000);
    expect(s.yearlyCostMinor).toBe(12000 + 12000 + 12000);
    expect(s.byInterval).toEqual([
      { interval: "monthly", minor: 1000, count: 1 },
      { interval: "quarterly", minor: 3000, count: 1 },
      { interval: "yearly", minor: 12000, count: 1 },
    ]);
    expect(s.monthlyIncomeMinor).toBe(300000);
  });
});

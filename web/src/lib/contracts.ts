import type { Contract } from "./api";

/** Rounds a / b half away from zero in integers (same as the mobile client). */
function div(a: number, b: number): number {
  const half = Math.trunc(b / 2);
  return Math.trunc((a + (a >= 0 ? half : -half)) / b);
}

/** Monthly equivalent in minor units, integer only. */
export function monthlyMinor(c: Pick<Contract, "amount_minor" | "interval" | "interval_days">): number {
  switch (c.interval) {
    case "quarterly":
      return div(c.amount_minor, 3);
    case "yearly":
      return div(c.amount_minor, 12);
    case "custom":
      return c.interval_days > 0 ? div(c.amount_minor * 30, c.interval_days) : c.amount_minor;
    default:
      return c.amount_minor;
  }
}

/** Yearly equivalent in minor units, integer only. */
export function yearlyMinor(c: Pick<Contract, "amount_minor" | "interval" | "interval_days">): number {
  switch (c.interval) {
    case "monthly":
      return c.amount_minor * 12;
    case "quarterly":
      return c.amount_minor * 4;
    case "yearly":
      return c.amount_minor;
    default:
      return c.interval_days > 0 ? div(c.amount_minor * 365, c.interval_days) : c.amount_minor * 12;
  }
}

/** Detected but not confirmed yet (manual or confident detections count as confirmed). */
export function isSuggestion(c: Pick<Contract, "status" | "detection_source" | "confidence_score">): boolean {
  return c.status !== "cancelled" && c.status !== "dismissed" && c.detection_source !== "manual" && c.confidence_score < 80;
}

export type ContractGroupKey =
  | "suggestions"
  | "monthly"
  | "quarterly"
  | "yearly"
  | "custom"
  | "income"
  | "lapsed"
  | "inactive";

export const CONTRACT_GROUP_ORDER: ContractGroupKey[] = [
  "suggestions",
  "monthly",
  "quarterly",
  "yearly",
  "custom",
  "income",
  "lapsed",
  "inactive",
];

export interface ContractGroup {
  key: ContractGroupKey;
  contracts: Contract[];
}

type Groupable = Pick<Contract, "status" | "interval" | "detection_source" | "confidence_score"> & {
  kind?: string;
  lapsed?: boolean;
};

export const isIncome = (c: { kind?: string }) => c.kind === "income";

/** Group of one contract: open suggestions first, costs by interval, income, ended, inactive. */
export function contractGroupOf(c: Groupable): ContractGroupKey {
  if (c.status !== "active") return "inactive";
  if (c.lapsed) return "lapsed";
  if (isSuggestion(c)) return "suggestions";
  if (isIncome(c)) return "income";
  return c.interval;
}

/** Contracts that count for the totals: active, confirmed, still running. */
export function countsForTotals(c: Groupable): boolean {
  return c.status === "active" && !c.lapsed && !isSuggestion(c);
}

/** Groups contracts (see contractGroupOf); each group by next due date. */
export function groupContracts(contracts: Contract[]): ContractGroup[] {
  const groups = new Map<ContractGroupKey, Contract[]>();
  for (const c of contracts) {
    if (c.status === "dismissed") continue;
    const key = contractGroupOf(c);
    const list = groups.get(key) || [];
    list.push(c);
    groups.set(key, list);
  }
  const due = (c: Contract) => (c.next_due_date ? new Date(c.next_due_date).getTime() : Number.MAX_SAFE_INTEGER);
  return CONTRACT_GROUP_ORDER.filter((k) => groups.has(k)).map((key) => ({
    key,
    contracts: [...(groups.get(key) || [])].sort((a, b) => due(a) - due(b) || a.name.localeCompare(b.name)),
  }));
}

export interface ContractSummary {
  currency: string;
  /** Average costs per month over all intervals. */
  monthlyCostMinor: number;
  yearlyCostMinor: number;
  /** Native sums per interval: monthly per month, quarterly per quarter, yearly per year. */
  byInterval: Array<{ interval: "monthly" | "quarterly" | "yearly" | "custom"; minor: number; count: number }>;
  monthlyIncomeMinor: number;
}

/** Headline numbers for one currency. */
export function summariseContracts(contracts: Contract[], currency: string): ContractSummary {
  const list = contracts.filter((c) => countsForTotals(c) && (c.currency || "EUR").toUpperCase() === currency.toUpperCase());
  const costs = list.filter((c) => !isIncome(c));
  const intervals = ["monthly", "quarterly", "yearly", "custom"] as const;
  return {
    currency,
    monthlyCostMinor: costs.reduce((s, c) => s + monthlyMinor(c), 0),
    yearlyCostMinor: costs.reduce((s, c) => s + yearlyMinor(c), 0),
    byInterval: intervals
      .map((interval) => {
        const of = costs.filter((c) => c.interval === interval);
        return { interval, minor: of.reduce((s, c) => s + (interval === "custom" ? monthlyMinor(c) : c.amount_minor), 0), count: of.length };
      })
      .filter((x) => x.count > 0),
    monthlyIncomeMinor: list.filter(isIncome).reduce((s, c) => s + monthlyMinor(c), 0),
  };
}

/** Sum per currency of a per-contract amount, largest first. */
export function sumByCurrency(contracts: Contract[], amount: (c: Contract) => number): Array<{ currency: string; minor: number }> {
  const m = new Map<string, number>();
  for (const c of contracts) {
    const cur = (c.currency || "EUR").toUpperCase();
    m.set(cur, (m.get(cur) || 0) + amount(c));
  }
  return [...m.entries()].map(([currency, minor]) => ({ currency, minor })).sort((a, b) => Math.abs(b.minor) - Math.abs(a.minor));
}

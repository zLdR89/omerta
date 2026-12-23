import { describe, expect, it } from "vitest";
import type { Account } from "./api";
import { isDormantAccount } from "./accounts";

const base: Account = {
  id: "a",
  workspace_id: "w",
  connection_id: "c",
  external_id: "x",
  name: "Giro",
  account_type: "checking",
  currency: "EUR",
  balance_minor: 0,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};
const now = new Date("2026-12-18T12:00:00Z");

describe("isDormantAccount", () => {
  it("keeps accounts with money", () => {
    expect(isDormantAccount({ ...base, balance_minor: 1 }, now)).toBe(false);
    expect(isDormantAccount({ ...base, balance_minor: -500 }, now)).toBe(false);
  });
  it("keeps empty accounts with recent bookings", () => {
    expect(
      isDormantAccount(
        { ...base, last_transaction_at: "2026-12-01T00:00:00Z" },
        now,
      ),
    ).toBe(false);
  });
  it("folds empty accounts without recent bookings", () => {
    expect(isDormantAccount(base, now)).toBe(true);
    expect(
      isDormantAccount(
        { ...base, last_transaction_at: "2023-10-17T00:00:00Z" },
        now,
      ),
    ).toBe(true);
  });
});

import {
  accountLabel,
  accountLast4,
  accountSubtitle,
  accountTitle,
  bankMonogram,
  groupAccounts,
  isFoldedAccount,
  moveAccount,
  totalsByCurrency,
} from "./accounts";

const labels = { checking: "Girokonto", savings: "Tagesgeld", card: "Kreditkarte", other: "Konto" };

describe("account presentation", () => {
  it("prefers nickname, then bank plus product or type", () => {
    expect(accountTitle({ ...base, nickname: "Haushalt", bank_name: "ING" }, labels)).toBe("Haushalt");
    expect(accountTitle({ ...base, name: "Holder Name", bank_name: "ING", product: "Giro" }, labels)).toBe("ING Giro");
    expect(accountTitle({ ...base, bank_name: "C24", product: "C24 Smartkonto" }, labels)).toBe("C24 Smartkonto");
    expect(accountTitle({ ...base, name: "Holder Name", bank_name: "Revolut" }, labels)).toBe("Revolut Girokonto");
  });

  it("titles co-branded cards by product and wallets by provider", () => {
    const card = { ...base, account_type: "card", bank_name: "Some Bank", brand: "Amazon" };
    expect(accountTitle({ ...card, product: "Amazon Visa" }, labels)).toBe("Amazon Visa");
    expect(accountTitle(card, labels)).toBe("Amazon Kreditkarte");
    expect(accountTitle({ ...base, name: "someone@example.org", bank_name: "PayPal", account_type: "wallet" }, labels)).toBe("PayPal");
  });

  it("never shows technical names", () => {
    expect(accountTitle({ ...base, name: "DE26 **** **** **** 3814" }, labels)).toBe("Girokonto");
    expect(accountTitle({ ...base, name: "5837bec3-6171-31aa-a76d-24d03e9f128a" }, labels)).toBe("Girokonto");
    expect(accountTitle({ ...base, name: "someone@example.org", bank_name: "PayPal", account_type: "cash" }, labels)).toBe("PayPal Konto");
    expect(accountTitle({ ...base, name: "Urlaubskasse" }, labels)).toBe("Urlaubskasse");
  });

  it("shows type, last digits and foreign currency in the subtitle", () => {
    const a = { ...base, iban_masked: "DE26 **** **** **** 3814", currency: "USD" };
    expect(accountLast4(a)).toBe("3814");
    expect(accountLast4({ ...base, name: "Card **** 0118" })).toBe("0118");
    expect(accountLast4({ ...base, iban_masked: "•••• 4821" })).toBe("4821");
    expect(accountSubtitle(a, labels)).toBe("Girokonto · ••3814 · USD");
    expect(accountLabel({ ...a, bank_name: "ING", product: "Giro" }, labels)).toBe("ING Giro ••3814 (USD)");
  });

  it("builds bank monograms", () => {
    expect(bankMonogram({ ...base, bank_name: "ING" })).toBe("ING");
    expect(bankMonogram({ ...base, bank_name: "C24" })).toBe("C24");
    expect(bankMonogram({ ...base, bank_name: "Deutsche Kreditbank" })).toBe("DK");
    expect(bankMonogram({ ...base, bank_name: "Revolut" })).toBe("RE");
  });

  it("groups by bank and person in first-appearance order", () => {
    const accts = [
      { ...base, id: "1", bank_name: "ING" },
      { ...base, id: "2", bank_name: "C24", person_id: "p1" },
      { ...base, id: "3", bank_name: "ing" },
      { ...base, id: "4" },
    ];
    const opts = { labels, unknownBank: "Sonstige", unassigned: "Nicht zugeordnet", personName: (id: string) => (id === "p1" ? "Alex" : undefined) };
    expect(groupAccounts(accts, "bank", opts).map((g) => [g.label, g.accounts.map((a) => a.id).join()])).toEqual([
      ["ING", "1,3"],
      ["C24", "2"],
      ["Sonstige", "4"],
    ]);
    expect(groupAccounts(accts, "person", opts).map((g) => g.label)).toEqual(["Nicht zugeordnet", "Alex"]);
    expect(groupAccounts(accts, "none", opts)).toHaveLength(1);
  });

  it("folds hidden accounts and sums per currency", () => {
    expect(isFoldedAccount({ ...base, balance_minor: 5, hidden: true }, now)).toBe(true);
    expect(isFoldedAccount({ ...base, balance_minor: 5 }, now)).toBe(false);
    expect(totalsByCurrency([{ ...base, balance_minor: 100 }, { ...base, balance_minor: 50 }, { ...base, currency: "USD", balance_minor: 10 }])).toEqual([
      { currency: "EUR", minor: 150 },
      { currency: "USD", minor: 10 },
    ]);
  });

  it("moves accounts up, down and before another", () => {
    expect(moveAccount(["a", "b", "c"], "c", "up")).toEqual(["a", "c", "b"]);
    expect(moveAccount(["a", "b", "c"], "a", "down")).toEqual(["b", "a", "c"]);
    expect(moveAccount(["a", "b", "c"], "c", "a")).toEqual(["c", "a", "b"]);
    expect(moveAccount(["a", "b", "c"], "a", "up")).toEqual(["a", "b", "c"]);
  });
});

import { customGroupNames, groupAccounts as groupBy, groupNameForKey } from "./accounts";

describe("purpose groups", () => {
  const mk = (id: string, account_type: string, group_name?: string) =>
    ({ id, account_type, group_name, name: id, currency: "EUR", balance_minor: 0 }) as unknown as Account;
  const opts = {
    unknownBank: "?",
    unassigned: "-",
    personName: () => undefined,
    purposeLabels: { everyday: "Alltag", savings: "Sparen", invest: "Anlegen", other: "Sonstige" },
  };

  it("orders everyday, savings, investing, own groups, other", () => {
    const list = [mk("x", "loan"), mk("s", "savings"), mk("h", "checking", "Urlaub"), mk("g", "checking"), mk("p", "checking", "@savings"), mk("b", "brokerage_cash")];
    const groups = groupBy(list, "purpose", opts);
    expect(groups.map((g) => g.label)).toEqual(["Alltag", "Sparen", "Anlegen", "Urlaub", "Sonstige"]);
    expect(groups[1].accounts.map((a) => a.id)).toEqual(["s", "p"]);
    expect(customGroupNames(list)).toEqual(["Urlaub"]);
  });

  it("stores the smallest group_name for a drop target", () => {
    const giro = mk("g", "checking");
    expect(groupNameForKey(giro, "purpose:everyday", "Alltag")).toBe("");
    expect(groupNameForKey(giro, "purpose:savings", "Sparen")).toBe("@savings");
    expect(groupNameForKey(giro, "custom:urlaub", "Urlaub")).toBe("Urlaub");
    expect(groupNameForKey(giro, "bank:ing", "ING")).toBeNull();
  });
});

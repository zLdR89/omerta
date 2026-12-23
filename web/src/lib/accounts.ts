import type { Account } from "./api";

/** Days without bookings after which an empty account counts as dormant. */
export const DORMANT_AFTER_DAYS = 90;

/**
 * An account is dormant when it holds no money and had no booking for DORMANT_AFTER_DAYS
 * (closed cards, empty currency pockets, old import leftovers). Dormant accounts are folded
 * away in overviews but stay fully usable.
 */
export function isDormantAccount(a: Account, now: Date = new Date()): boolean {
  if (a.balance_minor !== 0) return false;
  if (!a.last_transaction_at) return true;
  const last = new Date(a.last_transaction_at).getTime();
  return now.getTime() - last > DORMANT_AFTER_DAYS * 24 * 60 * 60 * 1000;
}

/** Folded away in overviews: hidden by the user or dormant. */
export function isFoldedAccount(a: Account, now: Date = new Date()): boolean {
  return !!a.hidden || isDormantAccount(a, now);
}

/** Localised account type names, keyed by the API's account_type. */
export type AccountTypeLabels = Record<string, string>;

function typeLabel(type: string, labels?: AccountTypeLabels): string {
  return labels?.[type] || labels?.other || type || "";
}

type Presentable = Pick<Account, "name" | "account_type"> &
  Partial<Pick<Account, "nickname" | "bank_name" | "brand" | "product" | "iban_masked" | "currency">>;

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Names that carry no meaning for a person: masked numbers, IDs and e-mail addresses. */
function isTechnicalName(name: string): boolean {
  const n = name.trim();
  return n === "" || n.includes("****") || n.includes("••••") || UUID_RE.test(n) || /^\S+@\S+\.\S+$/.test(n);
}

/** The last four digits of the masked IBAN or card number, or "". */
export function accountLast4(a: Presentable): string {
  for (const src of [a.iban_masked || "", a.name]) {
    const m = /[*•]{2,}\s*(\d{4})\s*$/.exec(src.trim());
    if (m) return m[1];
  }
  return "";
}

/**
 * The account's display name: the user's nickname, else bank plus product (or type; a
 * co-branded card is just its product, a wallet just its provider),
 * else the stored name unless it is technical. Bank connections often report the
 * holder's name as account name; with a known bank that name is never shown.
 */
export function accountTitle(a: Presentable, labels?: AccountTypeLabels): string {
  const nick = (a.nickname || "").trim();
  if (nick) return nick;
  const bank = (a.bank_name || "").trim();
  const product = (a.product || "").trim();
  if (a.brand) return product || `${a.brand} ${typeLabel(a.account_type, labels)}`.trim();
  if (bank && !product && a.account_type === "wallet") return bank;
  if (bank) {
    if (product && product.toLowerCase().startsWith(bank.toLowerCase())) return product;
    return `${bank} ${product || typeLabel(a.account_type, labels)}`.trim();
  }
  if (product) return product;
  if (!isTechnicalName(a.name)) return a.name.trim();
  return typeLabel(a.account_type, labels);
}

/** Second line: type, masked number and a foreign currency, e.g. "Girokonto · ••3814". */
export function accountSubtitle(a: Presentable, labels?: AccountTypeLabels, homeCurrency = "EUR"): string {
  const parts = [typeLabel(a.account_type, labels)];
  const last4 = accountLast4(a);
  if (last4) parts.push(`••${last4}`);
  const cur = (a.currency || "").toUpperCase();
  if (cur && cur !== homeCurrency.toUpperCase()) parts.push(cur);
  return parts.filter(Boolean).join(" · ");
}

/** One-line label for selects and tables: "ING Giro ••3814 (EUR)". */
export function accountLabel(a: Presentable, labels?: AccountTypeLabels): string {
  const last4 = accountLast4(a);
  const cur = (a.currency || "EUR").toUpperCase();
  return `${accountTitle(a, labels)}${last4 ? ` ••${last4}` : ""} (${cur})`;
}

/** Short bank monogram for the avatar: "ING", "C24", "DK" for "Deutsche Kreditbank". */
export function bankMonogram(a: Presentable, labels?: AccountTypeLabels): string {
  const src = (a.bank_name || "").trim() || accountTitle(a, labels);
  const words = src.split(/\s+/).filter(Boolean);
  if (words.length === 0) return "?";
  if (words[0].length <= 4 && /[A-Z0-9]/.test(words[0])) return words[0].toUpperCase().slice(0, 4);
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
  return (words[0][0] + words[1][0]).toUpperCase();
}

/** Stable hue (0-359) per bank so avatars keep their colour across sessions. */
export function bankHue(name: string): number {
  let h = 0;
  for (const ch of name.toLowerCase()) h = (h * 31 + ch.charCodeAt(0)) % 360;
  return h;
}

export type AccountGrouping = "purpose" | "none" | "bank" | "person" | "type";

/** What an account is for: day-to-day money, savings, investments or anything else. */
export type AccountPurpose = "everyday" | "savings" | "invest" | "other";
export const PURPOSES: AccountPurpose[] = ["everyday", "savings", "invest", "other"];

const PURPOSE_BY_TYPE: Record<string, AccountPurpose> = {
  checking: "everyday",
  current: "everyday",
  card: "everyday",
  credit_card: "everyday",
  wallet: "everyday",
  cash: "everyday",
  savings: "savings",
  deposit: "savings",
  fixed_deposit: "savings",
  brokerage_cash: "invest",
  brokerage: "invest",
  investment: "invest",
};

/** Purpose derived from the account type alone. */
export function typePurpose(accountType: string): AccountPurpose {
  return PURPOSE_BY_TYPE[accountType] || "other";
}

/** Group of an account: "@savings" style names pin a purpose, other names are own groups. */
export function accountGroupOf(a: Pick<Account, "account_type"> & { group_name?: string }): { purpose: AccountPurpose } | { custom: string } {
  const g = (a.group_name || "").trim();
  if (g.startsWith("@") && (PURPOSES as string[]).includes(g.slice(1))) return { purpose: g.slice(1) as AccountPurpose };
  if (g) return { custom: g };
  return { purpose: typePurpose(a.account_type) };
}

/** The group_name to store when an account is put into the group with `key`. */
export function groupNameForKey(a: Pick<Account, "account_type">, key: string, label: string): string | null {
  if (key.startsWith("purpose:")) {
    const p = key.slice("purpose:".length) as AccountPurpose;
    return p === typePurpose(a.account_type) ? "" : "@" + p;
  }
  if (key.startsWith("custom:")) return label;
  return null;
}

/** Own (non-derived) group names in use, in order of first appearance. */
export function customGroupNames(accounts: Array<Pick<Account, "account_type"> & { group_name?: string }>): string[] {
  const out: string[] = [];
  for (const a of accounts) {
    const g = accountGroupOf(a);
    if ("custom" in g && !out.some((x) => x.toLowerCase() === g.custom.toLowerCase())) out.push(g.custom);
  }
  return out;
}

export interface AccountGroup {
  key: string;
  label: string;
  accounts: Account[];
}

/** Groups accounts while keeping their (manual) order, groups in order of first appearance. */
export function groupAccounts(
  accounts: Account[],
  mode: AccountGrouping,
  opts: {
    labels?: AccountTypeLabels;
    unknownBank: string;
    unassigned: string;
    personName: (id: string) => string | undefined;
    purposeLabels?: Record<AccountPurpose, string>;
  }
): AccountGroup[] {
  if (mode === "none") return [{ key: "all", label: "", accounts }];
  if (mode === "purpose") {
    const fixed = new Map<AccountPurpose, AccountGroup>();
    const custom = new Map<string, AccountGroup>();
    for (const a of accounts) {
      const g = accountGroupOf(a);
      if ("custom" in g) {
        const k = "custom:" + g.custom.toLowerCase();
        if (!custom.has(k)) custom.set(k, { key: k, label: g.custom, accounts: [] });
        custom.get(k)!.accounts.push(a);
      } else {
        if (!fixed.has(g.purpose))
          fixed.set(g.purpose, { key: "purpose:" + g.purpose, label: opts.purposeLabels?.[g.purpose] || g.purpose, accounts: [] });
        fixed.get(g.purpose)!.accounts.push(a);
      }
    }
    const pick = (p: AccountPurpose) => (fixed.has(p) ? [fixed.get(p)!] : []);
    return [...pick("everyday"), ...pick("savings"), ...pick("invest"), ...custom.values(), ...pick("other")];
  }
  const groups = new Map<string, AccountGroup>();
  for (const a of accounts) {
    let key: string;
    let label: string;
    if (mode === "bank") {
      label = (a.bank_name || "").trim() || opts.unknownBank;
      key = "bank:" + label.toLowerCase();
    } else if (mode === "person") {
      const name = a.person_id ? opts.personName(a.person_id) : undefined;
      key = "person:" + (name ? a.person_id : "");
      label = name || opts.unassigned;
    } else {
      key = "type:" + a.account_type;
      label = typeLabel(a.account_type, opts.labels);
    }
    let g = groups.get(key);
    if (!g) {
      g = { key, label, accounts: [] };
      groups.set(key, g);
    }
    g.accounts.push(a);
  }
  return [...groups.values()];
}

/** Sum of balances per currency, largest first. */
export function totalsByCurrency(accounts: Account[]): Array<{ currency: string; minor: number }> {
  const m = new Map<string, number>();
  for (const a of accounts) {
    const c = (a.currency || "EUR").toUpperCase();
    m.set(c, (m.get(c) || 0) + a.balance_minor);
  }
  return [...m.entries()].map(([currency, minor]) => ({ currency, minor })).sort((x, y) => Math.abs(y.minor) - Math.abs(x.minor));
}

/** Moves `id` to the position of `beforeId` (or one step up/down) and returns the new ID order. */
export function moveAccount(ids: string[], id: string, target: string | "up" | "down"): string[] {
  const from = ids.indexOf(id);
  if (from < 0) return ids;
  const out = ids.filter((x) => x !== id);
  let to: number;
  if (target === "up") to = Math.max(0, from - 1);
  else if (target === "down") to = Math.min(out.length, from + 1);
  else {
    to = out.indexOf(target);
    if (to < 0) return ids;
  }
  out.splice(to, 0, id);
  return out;
}

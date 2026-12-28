import type { Category, Transaction } from "./api";

/** Icon keys shared with the mobile client; the clients map them to their icon sets. */
export type IconKey =
  | "banknote"
  | "home"
  | "zap"
  | "shopping-cart"
  | "utensils"
  | "car"
  | "repeat"
  | "shield"
  | "wifi"
  | "heart"
  | "bag"
  | "landmark"
  | "arrow-left-right"
  | "credit-card"
  | "file-text"
  | "send"
  | "arrow-down-left"
  | "circle";

const KNOWN = new Set<string>([
  "banknote", "home", "zap", "shopping-cart", "utensils", "car", "repeat", "shield",
  "wifi", "heart", "bag", "landmark", "arrow-left-right",
]);

/** Category names (system and typical import names, DE/EN) to an icon. First match wins. */
const NAME_HINTS: Array<[RegExp, IconKey]> = [
  [/gehalt|lohn|einnahm|income|salary/i, "banknote"],
  [/miete|wohn|housing|rent|haus/i, "home"],
  [/strom|energie|gas|wasser|nebenkost|utilit/i, "zap"],
  [/lebensmittel|supermarkt|grocer|drogerie/i, "shopping-cart"],
  [/restaurant|gastro|essen|dining|café|cafe|lieferdienst/i, "utensils"],
  [/mobilit|auto|tank|transport|bahn|öpnv|reise|travel/i, "car"],
  [/abo|subscription|streaming|vertr/i, "repeat"],
  [/versicher|insurance/i, "shield"],
  [/internet|mobilfunk|telefon|telecom/i, "wifi"],
  [/gesundheit|apotheke|arzt|health|sport|fitness/i, "heart"],
  [/shopping|einkauf|kleidung|elektronik/i, "bag"],
  [/steuer|gebühr|tax|fee|bank/i, "landmark"],
  [/umbuchung|transfer|spar/i, "arrow-left-right"],
];

/** Icon for a category: its stored icon, else a guess from its name. */
export function categoryIcon(c: Pick<Category, "name" | "icon"> | undefined): IconKey | undefined {
  if (!c) return undefined;
  if (c.icon && KNOWN.has(c.icon)) return c.icon as IconKey;
  for (const [re, key] of NAME_HINTS) if (re.test(c.name)) return key;
  return undefined;
}

export type TxKind = "transfer" | "income" | "card" | "debit" | "transfer_out" | "payment";

/** What kind of booking it is, from the flags and the bank's booking text. */
/** What a booking is called in lists. Rules, search and contracts use the bank's own text. */
export const txTitle = (tx: Pick<Transaction, "merchant_name" | "counterparty_name" | "remittance_info">): string =>
  tx.merchant_name || tx.counterparty_name || tx.remittance_info || "—";

export function txKind(tx: Pick<Transaction, "amount_minor" | "is_internal_transfer" | "remittance_info" | "counterparty_name">): TxKind {
  if (tx.is_internal_transfer) return "transfer";
  if (tx.amount_minor > 0) return "income";
  const text = `${tx.remittance_info || ""} ${tx.counterparty_name || ""}`;
  if (/kartenzahlung|karte\b|card|\bpos\b|visa|mastercard|girocard|debitk|apple pay|google pay/i.test(text)) return "card";
  if (/lastschrift|direct debit|\bsdd\b|mandat|einzug/i.test(text)) return "debit";
  if (/überweisung|ueberweisung|dauerauftrag|transfer|standing order|gutschrift/i.test(text)) return "transfer_out";
  return "payment";
}

const KIND_ICON: Record<TxKind, IconKey> = {
  transfer: "arrow-left-right",
  income: "arrow-down-left",
  card: "credit-card",
  debit: "file-text",
  transfer_out: "send",
  payment: "circle",
};

/** Icon and accent colour for a booking: its category first, else the kind of booking. */
export function txVisual(
  tx: Pick<Transaction, "amount_minor" | "is_internal_transfer" | "remittance_info" | "counterparty_name">,
  category?: Pick<Category, "name" | "icon" | "color">
): { icon: IconKey; color?: string; kind: TxKind } {
  const kind = txKind(tx);
  const fromCat = tx.is_internal_transfer ? undefined : categoryIcon(category);
  const color = category?.color && /^#[0-9a-f]{6}$/i.test(category.color) ? category.color : undefined;
  return { icon: fromCat || KIND_ICON[kind], color: fromCat ? color : undefined, kind };
}

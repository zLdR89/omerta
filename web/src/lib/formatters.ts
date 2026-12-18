import type { Account, Category } from './api';
import type { Locale } from '../i18n/context';

const SYSTEM_CATEGORY_DE: Record<string, string> = {
  income: 'Einnahmen',
  housing: 'Wohnen',
  utilities: 'Nebenkosten & Energie',
  groceries: 'Lebensmittel',
  dining: 'Gastronomie',
  transport: 'Mobilität',
  subscriptions: 'Abos & Verträge',
  insurance: 'Versicherungen',
  telecom: 'Internet & Mobilfunk',
  health: 'Gesundheit',
  shopping: 'Einkaufen',
  'taxes & fees': 'Steuern & Gebühren',
  transfer: 'Umbuchung',
  uncategorized: 'Unkategorisiert',
};

/**
 * Translates seeded system categories into German when DE locale is active,
 * while keeping user-created custom category names untouched.
 */
export function translateCategoryName(
  category: Pick<Category, 'name' | 'is_system'> | string,
  locale: Locale
): string {
  const rawName = typeof category === 'string' ? category : category.name;
  const isSystem = typeof category === 'string' ? true : category.is_system;
  if (!isSystem || locale !== 'de') {
    return rawName;
  }
  return SYSTEM_CATEGORY_DE[rawName.trim().toLowerCase()] || rawName;
}

/**
 * Produces an unambiguous, human-friendly account label for filter dropdowns and selectors:
 * "<Account Name> · ···<Last4> (<Currency>)" or "<Account Name> · <type> (<Currency>)".
 */
export function formatAccountLabel(account: Pick<Account, 'name' | 'iban_masked' | 'account_type' | 'currency'>): string {
  const cur = (account.currency || 'EUR').toUpperCase();
  const iban = (account.iban_masked || '').trim();
  if (iban) {
    const digits = iban.replace(/\s+/g, '');
    const tail = digits.slice(-4);
    if (tail.length === 4) {
      return `${account.name} · ···${tail} (${cur})`;
    }
    return `${account.name} · ${iban} (${cur})`;
  }
  return `${account.name} · ${account.account_type || 'account'} (${cur})`;
}

/**
 * Formats scaled integer micro-shares (1 share = 1,000,000 micros) without floating-point arithmetic.
 */
export function formatMicroShares(micros: number, locale: Locale = 'en'): string {
  const safe = Number.isFinite(micros) ? Math.trunc(micros) : 0;
  const neg = safe < 0;
  const abs = Math.abs(safe);
  const whole = Math.trunc(abs / 1_000_000);
  const frac = abs % 1_000_000;
  const intlLocale = locale === 'de' ? 'de-DE' : 'en-US';
  const decSep = locale === 'de' ? ',' : '.';
  const wholeStr = new Intl.NumberFormat(intlLocale, { maximumFractionDigits: 0 }).format(whole);
  if (frac === 0) {
    return `${neg ? '-' : ''}${wholeStr}`;
  }
  const fracStr = String(frac).padStart(6, '0').replace(/0+$/, '');
  return `${neg ? '-' : ''}${wholeStr}${decSep}${fracStr}`;
}

/**
 * Parses a decimal share quantity string into scaled int64 micro-shares (1 share = 1,000,000).
 */
export function parseSharesToMicros(raw: string): number | null {
  const cleaned = raw.trim().replace(/\s+/g, '');
  if (!cleaned) return null;
  const lastComma = cleaned.lastIndexOf(',');
  const lastDot = cleaned.lastIndexOf('.');
  let intPart = cleaned;
  let fracPart = '';
  if (lastComma > lastDot) {
    intPart = cleaned.slice(0, lastComma).replace(/[.,]/g, '');
    fracPart = cleaned.slice(lastComma + 1);
  } else if (lastDot > lastComma) {
    intPart = cleaned.slice(0, lastDot).replace(/[.,]/g, '');
    fracPart = cleaned.slice(lastDot + 1);
  }
  if (!/^\d+$/.test(intPart) || (fracPart !== '' && !/^\d+$/.test(fracPart))) {
    return null;
  }
  const padded = (fracPart + '000000').slice(0, 6);
  const whole = parseInt(intPart, 10);
  const frac = parseInt(padded, 10);
  const total = whole * 1_000_000 + frac;
  return Number.isSafeInteger(total) ? total : null;
}

// Exact integer minor-unit monetary formatting & parsing.
// Security/Engineering invariant: Never perform floating-point arithmetic on money.

export function formatMinor(
  minor: number,
  currency: string = 'EUR',
  locale: string = 'en',
  opts?: { showSign?: boolean }
): string {
  const safeMinor = Number.isFinite(minor) ? Math.trunc(minor) : 0;
  const negative = safeMinor < 0;
  const abs = Math.abs(safeMinor);
  const major = Math.trunc(abs / 100);
  const cents = abs % 100;

  const intlLocale = locale.startsWith('de') ? 'de-DE' : 'en-US';
  const decSep = locale.startsWith('de') ? ',' : '.';
  const majorStr = new Intl.NumberFormat(intlLocale, {
    maximumFractionDigits: 0,
  }).format(major);
  const centsStr = cents < 10 ? `0${cents}` : `${cents}`;
  const sign = negative ? '-' : opts?.showSign && safeMinor > 0 ? '+' : '';
  const cur = (currency || 'EUR').toUpperCase();

  const symbol = currencySymbol(cur);
  if (locale.startsWith('de')) {
    return `${sign}${majorStr}${decSep}${centsStr}\u00A0${symbol}`;
  }
  return symbol.length === 1
    ? `${sign}${symbol}${majorStr}${decSep}${centsStr}`
    : `${sign}${majorStr}${decSep}${centsStr}\u00A0${symbol}`;
}

function currencySymbol(code: string): string {
  switch (code) {
    case 'EUR':
      return '€';
    case 'USD':
      return '$';
    case 'GBP':
      return '£';
    case 'CHF':
      return 'CHF';
    default:
      return code;
  }
}

/**
 * Parses a human-entered decimal string (e.g. "12.99", "12,99", "-49,50")
 * directly into exact integer minor units without floating-point rounding.
 */
export function parseMajorToMinor(raw: string): number | null {
  const cleaned = raw.trim().replace(/\s+/g, '');
  if (!cleaned) return null;

  let negative = false;
  let body = cleaned;
  if (body.startsWith('-')) {
    negative = true;
    body = body.slice(1);
  } else if (body.startsWith('+')) {
    body = body.slice(1);
  }

  // Normalize comma/dot: if both exist, the last one is the decimal separator.
  const lastComma = body.lastIndexOf(',');
  const lastDot = body.lastIndexOf('.');
  let intPart = body;
  let fracPart = '';

  if (lastComma > lastDot) {
    intPart = body.slice(0, lastComma).replace(/[.,]/g, '');
    fracPart = body.slice(lastComma + 1);
  } else if (lastDot > lastComma) {
    intPart = body.slice(0, lastDot).replace(/[.,]/g, '');
    fracPart = body.slice(lastDot + 1);
  } else {
    intPart = body.replace(/[.,]/g, '');
  }

  if (!/^\d+$/.test(intPart) || (fracPart !== '' && !/^\d+$/.test(fracPart))) {
    return null;
  }

  const paddedFrac = (fracPart + '00').slice(0, 2);
  const majorVal = parseInt(intPart, 10);
  const minorVal = parseInt(paddedFrac, 10);
  if (!Number.isSafeInteger(majorVal) || !Number.isSafeInteger(minorVal)) {
    return null;
  }
  const total = majorVal * 100 + minorVal;
  return negative ? -total : total;
}

/**
 * Formats basis points (100 bps = 1.00%) using pure integer math.
 */
export function formatBpsPercent(bps: number, locale: string = 'en'): string {
  const safe = Math.trunc(bps);
  const sign = safe > 0 ? '+' : safe < 0 ? '-' : '';
  const abs = Math.abs(safe);
  const whole = Math.trunc(abs / 100);
  const frac = abs % 100;
  const decSep = locale.startsWith('de') ? ',' : '.';
  const fracStr = frac < 10 ? `0${frac}` : `${frac}`;
  return `${sign}${whole}${decSep}${fracStr}%`;
}

export function formatDate(iso?: string | null, locale: string = 'en'): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const intlLocale = locale.startsWith('de') ? 'de-DE' : 'en-GB';
  return new Intl.DateTimeFormat(intlLocale, {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
  }).format(d);
}

export function formatDateTime(iso?: string | null, locale: string = 'en'): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  const intlLocale = locale.startsWith('de') ? 'de-DE' : 'en-GB';
  return new Intl.DateTimeFormat(intlLocale, {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  }).format(d);
}

export function daysUntil(iso?: string | null): number | null {
  if (!iso) return null;
  const target = new Date(iso).getTime();
  if (Number.isNaN(target)) return null;
  const diffMs = target - Date.now();
  return Math.ceil(diffMs / (1000 * 60 * 60 * 24));
}

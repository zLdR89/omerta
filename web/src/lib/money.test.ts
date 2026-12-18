import { describe, expect, it } from 'vitest';
import { formatBpsPercent, formatMinor, parseMajorToMinor } from './money';

describe('integer minor-unit money utilities', () => {
  it('formats minor units without floating-point errors in DE and EN locales', () => {
    expect(formatMinor(123456, 'EUR', 'de')).toBe('1.234,56\u00A0€');
    expect(formatMinor(-4999, 'EUR', 'de')).toBe('-49,99\u00A0€');
    expect(formatMinor(123456, 'EUR', 'en')).toBe('€1,234.56');
    expect(formatMinor(500, 'EUR', 'en', { showSign: true })).toBe('+€5.00');
    expect(formatMinor(0, 'CHF', 'en')).toBe('0.00\u00A0CHF');
  });

  it('parses decimal strings into exact integer minor units', () => {
    expect(parseMajorToMinor('14.99')).toBe(1499);
    expect(parseMajorToMinor('14,99')).toBe(1499);
    expect(parseMajorToMinor('-1.234,50')).toBe(-123450);
    expect(parseMajorToMinor('1,234.50')).toBe(123450);
    expect(parseMajorToMinor('42')).toBe(4200);
    expect(parseMajorToMinor('invalid')).toBeNull();
  });

  it('formats basis points cleanly in integer arithmetic', () => {
    expect(formatBpsPercent(1539, 'de')).toBe('+15,39%');
    expect(formatBpsPercent(1539, 'en')).toBe('+15.39%');
    expect(formatBpsPercent(-250, 'en')).toBe('-2.50%');
  });
});

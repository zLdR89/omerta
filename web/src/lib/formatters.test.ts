import { describe, expect, it } from 'vitest';
import {
  formatAccountLabel,
  formatMicroShares,
  parseSharesToMicros,
  translateCategoryName,
} from './formatters';

describe('formatters (categories, accounts, micro-shares)', () => {
  it('translates seeded system categories in DE while keeping custom categories untouched', () => {
    expect(translateCategoryName({ name: 'Groceries', is_system: true }, 'de')).toBe('Lebensmittel');
    expect(translateCategoryName({ name: 'Taxes & Fees', is_system: true }, 'de')).toBe('Steuern & Gebühren');
    expect(translateCategoryName({ name: 'Groceries', is_system: true }, 'en')).toBe('Groceries');
    expect(translateCategoryName({ name: 'Custom Hobby', is_system: false }, 'de')).toBe('Custom Hobby');
  });

  it('disambiguates account labels with masked IBAN suffix and currency', () => {
    expect(
      formatAccountLabel({
        name: 'Girokonto',
        iban_masked: 'DE89 **** **** **** 3000',
        account_type: 'checking',
        currency: 'EUR',
      })
    ).toBe('Girokonto ••3000 (EUR)');
    expect(
      formatAccountLabel({
        name: 'Cash Wallet',
        iban_masked: '',
        account_type: 'cash',
        currency: 'EUR',
      })
    ).toBe('Cash Wallet (EUR)');
    expect(
      formatAccountLabel(
        { name: 'Holder Name', bank_name: 'ING', iban_masked: 'DE89 **** **** **** 3000', account_type: 'checking', currency: 'EUR' },
        { checking: 'Girokonto' }
      )
    ).toBe('ING Girokonto ••3000 (EUR)');
  });

  it('formats and parses micro-shares using pure integer arithmetic', () => {
    expect(formatMicroShares(12_500_000, 'de')).toBe('12,5');
    expect(formatMicroShares(12_500_000, 'en')).toBe('12.5');
    expect(formatMicroShares(3_000_000, 'de')).toBe('3');
    expect(parseSharesToMicros('12,3456')).toBe(12_345_600);
    expect(parseSharesToMicros('0.25')).toBe(250_000);
  });
});

import { describe, expect, it } from 'vitest';
import { BANK_GUIDES, matchBankGuide } from './bankGuides';

describe('DE/EU bank guides', () => {
  it('includes C24, ING, DKB, Revolut, Sparkasse, Volksbank, and Trade Republic', () => {
    const ids = BANK_GUIDES.map((g) => g.id);
    expect(ids).toEqual(
      expect.arrayContaining(['c24', 'ing', 'dkb', 'revolut', 'sparkasse', 'volksbank', 'trade_republic', 'paypal', 'openbank'])
    );
  });

  it('matches C24 mobile format guidance, Revolut psu_type, PayPal LU, and Openbank warning', () => {
    const c24 = matchBankGuide('C24 Bank GmbH');
    expect(c24?.de.summary).toContain('01...');
    expect(c24?.en.summary).toContain('01...');

    const rev = matchBankGuide('Revolut Business');
    expect(rev?.recommendedPsuType).toBe('both');
    expect(rev?.de.summary).toContain('psu_type');

    const pp = matchBankGuide('PayPal Europe');
    expect(pp?.de.summary).toContain('LU');

    const ob = matchBankGuide('Openbank');
    expect(ob?.de.summary).toContain('Amazon Visa');
  });
});

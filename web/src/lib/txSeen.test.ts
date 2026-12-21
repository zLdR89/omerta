import { describe, expect, it } from 'vitest';
import { isTransactionUnread, parseTxSeen } from './txSeen';

describe('txSeen', () => {
  it('parses valid watermark state and ignores invalid inputs', () => {
    expect(parseTxSeen(null)).toBeNull();
    expect(parseTxSeen({ before: 'not-a-date', ids: [] })).toBeNull();
    expect(parseTxSeen({ before: '2026-12-18T10:00:00.000Z', ids: ['a', 123] })).toEqual({
      before: '2026-12-18T10:00:00.000Z',
      ids: ['a'],
    });
  });

  it('flags transactions created after the watermark unless individually marked read', () => {
    const state = { before: '2026-12-18T10:00:00.000Z', ids: ['tx-read'] };
    expect(isTransactionUnread({ id: 'tx-old', booking_date: '2026-12-18', created_at: '2026-12-18T09:59:59.000Z' }, state)).toBe(false);
    expect(isTransactionUnread({ id: 'tx-new', booking_date: '2026-12-18', created_at: '2026-12-18T10:00:01.000Z' }, state)).toBe(true);
    expect(isTransactionUnread({ id: 'tx-read', booking_date: '2026-12-18', created_at: '2026-12-18T11:00:00.000Z' }, state)).toBe(false);
    expect(isTransactionUnread({ id: 'tx-new', booking_date: '2026-12-18', created_at: '2026-12-18T10:00:01.000Z' }, null)).toBe(false);
  });
});

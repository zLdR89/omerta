import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/core/tx_seen.dart';

Transaction _tx(String id, DateTime createdAt) => Transaction(
  id: id,
  workspaceId: 'ws-1',
  accountId: 'acc-1',
  dedupHash: 'hash-$id',
  bookingDate: createdAt,
  amountMinor: -1299,
  currency: 'EUR',
  status: 'booked',
  isInternalTransfer: false,
  createdAt: createdAt,
  updatedAt: createdAt,
);

void main() {
  test('TxSeenState parses valid JSON and rejects malformed entries', () {
    expect(TxSeenState.tryParse(null), isNull);
    expect(TxSeenState.tryParse({'before': 'invalid'}), isNull);
    final parsed = TxSeenState.tryParse({
      'before': '2026-12-18T10:00:00.000Z',
      'ids': ['a', 123, 'b'],
    });
    expect(parsed, isNotNull);
    expect(parsed!.before, DateTime.utc(2026, 12, 18, 10));
    expect(parsed.ids, {'a', 'b'});
  });

  test('isUnread marks transactions created after watermark unless individually read', () {
    final seen = TxSeenState(before: DateTime.utc(2026, 12, 18, 10), ids: {'tx-read'});
    expect(seen.isUnread(_tx('tx-old', DateTime.utc(2026, 12, 18, 9, 59))), isFalse);
    expect(seen.isUnread(_tx('tx-exact', DateTime.utc(2026, 12, 18, 10, 0))), isFalse);
    expect(seen.isUnread(_tx('tx-new', DateTime.utc(2026, 12, 18, 10, 1))), isTrue);
    expect(seen.isUnread(_tx('tx-read', DateTime.utc(2026, 12, 18, 11, 0))), isFalse);
  });
}

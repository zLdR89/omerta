import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/features/transactions/contract_from_tx_sheet.dart';

Transaction _t(String id, String? who, int amount, {String cur = 'EUR', bool transfer = false}) => Transaction(
  id: id,
  workspaceId: 'w',
  accountId: 'a',
  dedupHash: id,
  bookingDate: DateTime.utc(2026, 12, 1),
  amountMinor: amount,
  currency: cur,
  status: 'booked',
  isInternalTransfer: transfer,
  createdAt: DateTime.utc(2026),
  updatedAt: DateTime.utc(2026),
  counterpartyName: who,
);

void main() {
  test('similar bookings share counterparty, direction and currency', () {
    final base = _t('b', 'Apotheke am Park', -2850);
    final all = [
      base,
      _t('1', 'APOTHEKE AM PARK', -1999),
      _t('2', 'Apotheke am Park', 500),
      _t('3', 'Apotheke am Park', -100, cur: 'USD'),
      _t('4', 'Apotheke am Park', -100, transfer: true),
      _t('5', 'REWE Markt', -2850),
    ];
    expect(similarBookings(base, all).map((t) => t.id), ['1']);
    expect(similarBookings(_t('x', null, -1), all), isEmpty);
  });
}

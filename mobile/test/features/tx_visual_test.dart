import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/data/tx_visual.dart';

Transaction _t({int amount = -1000, bool transfer = false, String memo = ''}) => Transaction(
  id: 't',
  workspaceId: 'w',
  accountId: 'a',
  dedupHash: 'd',
  bookingDate: DateTime.utc(2026),
  amountMinor: amount,
  currency: 'EUR',
  remittanceInfo: memo,
  status: 'booked',
  isInternalTransfer: transfer,
  createdAt: DateTime.utc(2026),
  updatedAt: DateTime.utc(2026),
);

Category _c(String name, {String? icon, String? color}) => Category(
  id: 'c',
  workspaceId: 'w',
  name: name,
  icon: icon,
  color: color,
  isSystem: true,
  createdAt: DateTime.utc(2026),
);

void main() {
  test('booking kinds match the web client', () {
    expect(txKind(_t(transfer: true)), BookingKind.transfer);
    expect(txKind(_t(amount: 500)), BookingKind.income);
    expect(txKind(_t(memo: 'POS Purchase Card 4821')), BookingKind.card);
    expect(txKind(_t(memo: 'SEPA-Lastschrift Mandat 1')), BookingKind.debit);
    expect(txKind(_t(memo: 'Dauerauftrag Miete')), BookingKind.transferOut);
    expect(txKind(_t(memo: 'Vitamins')), BookingKind.payment);
  });

  test('category icon first, name hints for imported categories', () {
    expect(categoryIconKey(_c('Groceries', icon: 'shopping-cart')), 'shopping-cart');
    expect(categoryIconKey(_c('Versicherungen')), 'shield');
    expect(categoryIconKey(_c('Hobby')), isNull);
    final v = txVisual(_t(memo: 'Card'), _c('Dining', icon: 'utensils', color: '#f97316'));
    expect((v.icon, v.color), ('utensils', '#f97316'));
    expect(txVisual(_t(memo: 'Card'), _c('Hobby')).icon, 'credit-card');
  });
}

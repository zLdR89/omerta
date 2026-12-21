import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/data/tx_sections.dart';

Transaction tx(String id, DateTime day, int amount, {String status = 'booked', bool transfer = false}) => Transaction(
  id: id,
  workspaceId: 'w',
  accountId: 'a',
  dedupHash: id,
  bookingDate: day,
  amountMinor: amount,
  currency: 'EUR',
  status: status,
  isInternalTransfer: transfer,
  createdAt: day,
  updatedAt: day,
);

void main() {
  final d18 = DateTime(2026, 12, 18), d17 = DateTime(2026, 12, 17), d15 = DateTime(2026, 12, 15);

  test('end-of-day balances walk back from the current balance', () {
    final s = buildTxSections([
      tx('p', d18, -500, status: 'pending'),
      tx('a', d18, -1000),
      tx('b', d18, 3000),
      tx('c', d17, -200),
      tx('t', d15, -700, transfer: true),
    ], balanceMinor: 10000);
    expect(s.map((x) => x.kind), [TxSectionKind.pending, TxSectionKind.day, TxSectionKind.day, TxSectionKind.day]);
    expect(s[0].balanceAfter, 9500); // once the pending booking is booked
    expect(s[1].balanceAfter, 10000); // end of 18 Dec
    expect(s[2].balanceAfter, 8000); // end of 17 Dec = 10000 - (+2000)
    expect(s[3].balanceAfter, 8200); // transfers move money and count for the balance
    expect(s[3].sumMinor, 0); // ... but not for the day's spending
  });

  test('forecast months come first, furthest first, and include income', () {
    final s = buildTxSections(
      [tx('p', d18, -500, status: 'pending'), tx('a', d18, -1000)],
      balanceMinor: 10000,
      forecast: [
        ForecastItem(name: 'Power', date: DateTime(2026, 12, 27), amountMinor: -1000, currency: 'EUR'),
        ForecastItem(name: 'Rent', date: DateTime(2026, 12, 30), amountMinor: -4000, currency: 'EUR'),
        ForecastItem(name: 'Salary', date: DateTime(2027, 1, 1), amountMinor: 3000, currency: 'EUR'),
      ],
    );
    expect(s.map((x) => x.kind).take(3), [TxSectionKind.forecast, TxSectionKind.forecast, TxSectionKind.pending]);
    expect(s[0].month, DateTime(2027, 1));
    expect(s[0].balanceAfter, 7500); // 9500 - 5000 + 3000
    expect(s[1].forecast.map((o) => o.name), ['Power', 'Rent']);
    expect(s[1].balanceAfter, 4500);
  });

  test('forecast items cover today up to the chosen month end', () {
    final now = DateTime(2026, 12, 19);
    final f = CashflowForecast(
      currency: 'EUR',
      horizonDays: 60,
      currentBalanceMinor: 0,
      upcomingFixedMinor: 0,
      freeToSpendMinor: 0,
      upcomingObligations: [
        UpcomingObligation(providerName: 'Rent', dueDate: DateTime(2026, 12, 24), amountMinor: 1000, currency: 'EUR'),
        UpcomingObligation(providerName: 'Late', dueDate: DateTime(2027, 2, 1), amountMinor: 5, currency: 'EUR'),
      ],
      upcomingIncome: [
        UpcomingObligation(providerName: 'Salary', dueDate: DateTime(2027, 1, 1), amountMinor: 3000, currency: 'EUR'),
      ],
    );
    expect(forecastItems(f, now, 0).map((i) => i.amountMinor), [-1000]);
    expect(forecastItems(f, now, 1).map((i) => i.amountMinor), [-1000, 3000]);
  });

  test('no balance when the list is filtered', () {
    final s = buildTxSections([tx('a', d18, -1000)]);
    expect(s.single.balanceAfter, isNull);
  });
}

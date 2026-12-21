import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/data/account_view.dart';
import 'package:omerta/data/analytics_math.dart';

MonthlyCashflow _m(String month, int inflow, int outflow, {int tx = 3}) => MonthlyCashflow(
  month: month,
  currency: 'EUR',
  inflowMinor: inflow,
  outflowMinor: outflow,
  netMinor: inflow - outflow,
  txCount: tx,
);

void main() {
  final now = DateTime(2026, 12, 19);

  test('month list ends with the running month', () {
    expect(monthList(3, now), ['2026-10', '2026-11', '2026-12']);
  });

  test('averages complete months only', () {
    final a = completeMonthAverages(
      [_m('2026-10', 4000, 3000), _m('2026-11', 6000, 3000), _m('2026-12', 9000, 10), _m('2026-09', 0, 0, tx: 0)],
      'EUR',
      now,
    );
    expect([a.months, a.inflow, a.outflow, a.net, a.savingsRateBps], [2, 5000, 3000, 2000, 4000]);
  });

  test('balance series starts with the first month that has bookings', () {
    final s = balanceSeries(
      const [
        MonthlyBalance(month: '2026-09', currency: 'EUR', balanceMinor: 1),
        MonthlyBalance(month: '2026-10', currency: 'EUR', balanceMinor: 2),
      ],
      [_m('2026-09', 0, 0, tx: 0), _m('2026-10', 1, 1)],
      'EUR',
    );
    expect(s.map((p) => p.minor), [2]);
  });

  test('categories ranked, missing months zero', () {
    const rows = [
      MonthlyCategorySpend(
        month: '2026-10',
        currency: 'EUR',
        categoryId: 'h',
        categoryName: 'Housing',
        outflowMinor: 100,
      ),
      MonthlyCategorySpend(
        month: '2026-12',
        currency: 'EUR',
        categoryId: 'h',
        categoryName: 'Housing',
        outflowMinor: 120,
      ),
      MonthlyCategorySpend(month: '2026-11', currency: 'EUR', categoryName: '', outflowMinor: 300),
    ];
    expect(topCategories(rows, 'EUR').map((c) => c.key), [uncategorisedKey, 'h']);
    expect(categorySeries(rows, 'EUR', 'h', monthList(3, now)).map((p) => p.minor), [100, 0, 120]);
  });

  test('wealth split nets card debt into everyday money', () {
    final t = DateTime.utc(2026);
    Account acc(String type, int bal, {String? group}) => Account(
      id: '$type$bal',
      workspaceId: 'w',
      connectionId: 'c',
      name: type,
      accountType: type,
      currency: 'EUR',
      balanceMinor: bal,
      groupName: group,
      createdAt: t,
      updatedAt: t,
    );
    final s = wealthSplit(
      [acc('checking', 1000), acc('card', -200), acc('checking', 700, group: '@savings')],
      'EUR',
      3000,
    );
    expect(s[AccountPurpose.everyday], 800);
    expect(s[AccountPurpose.savings], 700);
    expect(s[AccountPurpose.invest], 3000);
  });

  test('period windows step back by their size inside the history', () {
    expect(periodWindow(1, 0, now), ['2026-12']);
    expect(periodWindow(3, 1, now), ['2026-07', '2026-08', '2026-09']);
    expect(canStepBack(12, 0, now), isTrue);
    expect(canStepBack(12, 1, now), isFalse);
  });

  test('period totals cover exactly the window', () {
    final t = periodTotals([_m('2026-11', 5000, 3000), _m('2026-12', 2000, 1000)], 'EUR', ['2026-12']);
    expect([t.inflow, t.outflow, t.net, t.savingsRateBps], [2000, 1000, 1000, 5000]);
  });

  test('one-month averages use the six complete months before it', () {
    final rows = [for (var m = 5; m <= 12; m++) _m('2026-${m.toString().padLeft(2, '0')}', m * 100, 100)];
    final a = periodAverages(rows, 'EUR', ['2026-12'], now);
    expect(a.months, 6); // June to November
    expect(a.inflow, (600 + 700 + 800 + 900 + 1000 + 1100) ~/ 6);
  });
}

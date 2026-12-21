import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/data/wealth.dart';

MonthlyCashflow m(String month, int out, [String cur = 'EUR']) =>
    MonthlyCashflow(month: month, currency: cur, inflowMinor: 0, outflowMinor: out, netMinor: -out, txCount: 1);

void main() {
  test('averages the last complete months only', () {
    final now = DateTime(2026, 12, 19);
    final data = [
      m('2026-12', 99999),
      m('2026-11', 3000),
      m('2026-10', 2000),
      m('2026-09', 1000),
      m('2026-08', 50000),
      m('2026-11', 7777, 'USD'),
    ];
    expect(avgMonthlyOutflow(data, 'EUR', now), 2000);
    expect(avgMonthlyOutflow([m('2026-12', 5)], 'EUR', now), 0);
  });

  test('emergency fund in tenths of months', () {
    expect(emergencyFundTenths(840000, 200000), 42);
    expect(emergencyFundTenths(-5, 100), 0);
    expect(emergencyFundTenths(1000, 0), isNull);
    expect(emergencyFundLow(29), isTrue);
    expect(emergencyFundLow(30), isFalse);
  });
}

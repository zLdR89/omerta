import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/features/contracts/contract_math.dart';

Contract _c({
  int amount = 1200,
  String interval = 'monthly',
  int days = 30,
  String source = 'heuristic',
  int confidence = 90,
  String status = 'active',
  DateTime? due,
  int notice = 0,
  String kind = 'expense',
  bool lapsed = false,
}) => Contract(
  id: 'c',
  workspaceId: 'w',
  name: 'Gym',
  providerName: 'Gym',
  amountMinor: amount,
  currency: 'EUR',
  interval: interval,
  intervalDays: days,
  nextDueDate: due,
  cancellationNoticeDays: notice,
  confidenceScore: confidence,
  detectionSource: source,
  status: status,
  kind: kind,
  lapsed: lapsed,
  createdAt: DateTime.utc(2026),
  updatedAt: DateTime.utc(2026),
);

void main() {
  groupingTests();
  test('monthly equivalent uses integer math', () {
    expect(monthlyMinor(_c(amount: 1200)), 1200);
    expect(monthlyMinor(_c(amount: 3000, interval: 'quarterly')), 1000);
    expect(monthlyMinor(_c(amount: 11999, interval: 'yearly')), 1000);
    expect(monthlyMinor(_c(amount: 700, interval: 'custom', days: 14)), 1500);
  });

  test('suggestions are unconfirmed detections below 80 % confidence', () {
    expect(isSuggestion(_c(confidence: 79)), isTrue);
    expect(isSuggestion(_c(confidence: 80)), isFalse);
    expect(isSuggestion(_c(confidence: 10, source: 'manual')), isFalse);
    expect(isSuggestion(_c(confidence: 10, status: 'cancelled')), isFalse);
  });

  test('cancellation deadline is due date minus notice period', () {
    expect(cancellationDeadline(_c(due: DateTime.utc(2027, 3, 31), notice: 30)), DateTime.utc(2027, 3, 1));
    expect(cancellationDeadline(_c(due: DateTime.utc(2027, 3, 31))), isNull);
  });
}

void groupingTests() {
  test('yearly equivalent without floats', () {
    expect(yearlyMinor(_c(amount: 1000)), 12000);
    expect(yearlyMinor(_c(amount: 3000, interval: 'quarterly')), 12000);
    expect(yearlyMinor(_c(amount: 100, interval: 'custom', days: 7)), 5214);
  });

  test('groups by interval with paused last, sorted by due date', () {
    final groups = groupContracts([
      _c(interval: 'yearly'),
      _c(due: DateTime.utc(2026, 12, 30)),
      _c(status: 'paused'),
      _c(due: DateTime.utc(2026, 12, 20), amount: 1),
      _c(interval: 'quarterly'),
      _c(interval: 'weekly'),
    ]);
    expect(groups.map((g) => '${g.key}:${g.value.length}'), [
      'monthly:2',
      'quarterly:1',
      'yearly:1',
      'custom:1',
      'inactive:1',
    ]);
    expect(groups.first.value.first.amountMinor, 1);
  });

  test('income, ended and unconfirmed contracts get their own groups', () {
    final groups = groupContracts([
      _c(),
      _c(kind: 'income'),
      _c(lapsed: true),
      _c(confidence: 50),
      _c(status: 'paused', lapsed: true),
    ]);
    expect(groups.map((g) => g.key), ['suggestions', 'monthly', 'income', 'lapsed', 'inactive']);
  });

  test('summary averages costs per month and keeps income apart', () {
    final s = summariseContracts([
      _c(amount: 1000),
      _c(amount: 3000, interval: 'quarterly', days: 90),
      _c(amount: 12000, interval: 'yearly', days: 365),
      _c(amount: 300000, kind: 'income'),
      _c(amount: 99999, lapsed: true),
      _c(amount: 88888, confidence: 50),
    ], 'EUR');
    expect(s.monthlyCost, 3000);
    expect(s.yearlyCost, 36000);
    expect(s.byInterval.map((x) => '${x.interval}:${x.minor}'), ['monthly:1000', 'quarterly:3000', 'yearly:12000']);
    expect(s.monthlyIncome, 300000);
  });
}

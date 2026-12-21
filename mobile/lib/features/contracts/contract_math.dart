import '../../api/generated/models.dart';

/// Integer monthly equivalent in minor units (same rounding as the web UI; no floats).
int monthlyMinor(Contract c) {
  switch (c.interval) {
    case 'quarterly':
      return _div(c.amountMinor, 3);
    case 'yearly':
      return _div(c.amountMinor, 12);
    case 'custom':
      return c.intervalDays > 0 ? _div(c.amountMinor * 30, c.intervalDays) : c.amountMinor;
    default:
      return c.amountMinor;
  }
}

int _div(int a, int b) => (a + (a >= 0 ? b ~/ 2 : -(b ~/ 2))) ~/ b;

/// Detected but not yet confirmed (manual source or high confidence counts as confirmed).
bool isSuggestion(Contract c) =>
    c.status != 'cancelled' && c.status != 'dismissed' && c.detectionSource != 'manual' && c.confidenceScore < 80;

/// Latest date a cancellation must be sent before the next renewal, if known.
DateTime? cancellationDeadline(Contract c) {
  final renewal = c.renewalDate ?? c.nextDueDate;
  if (renewal == null || c.cancellationNoticeDays <= 0) return null;
  return renewal.subtract(Duration(days: c.cancellationNoticeDays));
}

/// Yearly equivalent in minor units, integer only (same as the web UI).
int yearlyMinor(Contract c) {
  switch (c.interval) {
    case 'monthly':
      return c.amountMinor * 12;
    case 'quarterly':
      return c.amountMinor * 4;
    case 'yearly':
      return c.amountMinor;
    default:
      return c.intervalDays > 0 ? _div(c.amountMinor * 365, c.intervalDays) : c.amountMinor * 12;
  }
}

/// Group keys in display order (mirrors web/src/lib/contracts.ts).
const contractGroupOrder = ['suggestions', 'monthly', 'quarterly', 'yearly', 'custom', 'income', 'lapsed', 'inactive'];

bool isIncome(Contract c) => c.kind == 'income';

/// Active, confirmed and still running: counts for the totals.
bool countsForTotals(Contract c) => c.status == 'active' && !(c.lapsed ?? false) && !isSuggestion(c);

String contractGroupOf(Contract c) {
  if (c.status != 'active') return 'inactive';
  if (c.lapsed ?? false) return 'lapsed';
  if (isSuggestion(c)) return 'suggestions';
  if (isIncome(c)) return 'income';
  return const {'monthly', 'quarterly', 'yearly'}.contains(c.interval) ? c.interval : 'custom';
}

/// Contracts by group (see [contractGroupOf]), each ordered by next due date.
List<MapEntry<String, List<Contract>>> groupContracts(List<Contract> contracts) {
  final groups = <String, List<Contract>>{};
  for (final c in contracts) {
    if (c.status == 'dismissed') continue;
    groups.putIfAbsent(contractGroupOf(c), () => []).add(c);
  }
  final far = DateTime.utc(9999);
  return [
    for (final k in contractGroupOrder)
      if (groups.containsKey(k))
        MapEntry(
          k,
          groups[k]!..sort((a, b) {
            final d = (a.nextDueDate ?? far).compareTo(b.nextDueDate ?? far);
            return d != 0 ? d : a.name.compareTo(b.name);
          }),
        ),
  ];
}

/// Headline numbers for one currency.
class ContractSummary {
  ContractSummary(this.monthlyCost, this.yearlyCost, this.byInterval, this.monthlyIncome);
  final int monthlyCost;
  final int yearlyCost;

  /// Native sums: monthly per month, quarterly per quarter, yearly per year, custom per month.
  final List<({String interval, int minor, int count})> byInterval;
  final int monthlyIncome;
}

ContractSummary summariseContracts(List<Contract> contracts, String currency) {
  final list = contracts
      .where((c) => countsForTotals(c) && c.currency.toUpperCase() == currency.toUpperCase())
      .toList();
  final costs = list.where((c) => !isIncome(c)).toList();
  return ContractSummary(costs.fold(0, (s, c) => s + monthlyMinor(c)), costs.fold(0, (s, c) => s + yearlyMinor(c)), [
    for (final iv in const ['monthly', 'quarterly', 'yearly', 'custom'])
      if (costs.any((c) => (iv == 'custom' ? contractGroupOf(c) == 'custom' : c.interval == iv)))
        (
          interval: iv,
          minor: costs
              .where((c) => iv == 'custom' ? contractGroupOf(c) == 'custom' : c.interval == iv)
              .fold(0, (s, c) => s + (iv == 'custom' ? monthlyMinor(c) : c.amountMinor)),
          count: costs.where((c) => iv == 'custom' ? contractGroupOf(c) == 'custom' : c.interval == iv).length,
        ),
  ], list.where(isIncome).fold(0, (s, c) => s + monthlyMinor(c)));
}

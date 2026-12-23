import '../api/generated/models.dart';
import 'account_view.dart';

/// Mirrors web/src/lib/analytics.ts.
String monthKey(DateTime d) => '${d.year}-${d.month.toString().padLeft(2, '0')}';

/// The last [count] month keys up to and including the month of [now], oldest first.
List<String> monthList(int count, DateTime now) => [
  for (var i = count - 1; i >= 0; i--) monthKey(DateTime(now.year, now.month - i)),
];

class MonthAverages {
  const MonthAverages(this.months, this.inflow, this.outflow, this.net, this.savingsRateBps);
  final int months;
  final int inflow;
  final int outflow;
  final int net;

  /// Share of income kept in basis points, or null without income.
  final int? savingsRateBps;
}

/// Averages over complete months (the running month left out) that have bookings.
MonthAverages completeMonthAverages(List<MonthlyCashflow> monthly, String currency, DateTime now) {
  final current = monthKey(now);
  final done = monthly.where((m) => m.currency == currency && m.month.compareTo(current) < 0 && m.txCount > 0).toList();
  final n = done.length;
  if (n == 0) return const MonthAverages(0, 0, 0, 0, null);
  final inflow = done.fold<int>(0, (s, m) => s + m.inflowMinor);
  final outflow = done.fold<int>(0, (s, m) => s + m.outflowMinor.abs());
  return MonthAverages(
    n,
    (inflow / n).round(),
    (outflow / n).round(),
    ((inflow - outflow) / n).round(),
    inflow > 0 ? (((inflow - outflow) * 10000) / inflow).round() : null,
  );
}

/// Month-end balances from the first month with bookings on.
List<({String month, int minor})> balanceSeries(
  List<MonthlyBalance> history,
  List<MonthlyCashflow> monthly,
  String currency,
) {
  final withData = monthly.where((m) => m.currency == currency && m.txCount > 0).map((m) => m.month).toList()..sort();
  final first = withData.firstOrNull;
  final out = [
    for (final h in history)
      if (h.currency == currency && (first == null || h.month.compareTo(first) >= 0))
        (month: h.month, minor: h.balanceMinor),
  ];
  // Months before the tracked accounts moved at all say nothing.
  while (out.length > 2 && out[0].minor == out[1].minor) {
    out.removeAt(0);
  }
  return out;
}

/// Accounts by purpose (own groups by their type), the depot counted as invested,
/// card debt netted against everyday money.
Map<AccountPurpose, int> wealthSplit(List<Account> accounts, String currency, int depotMinor) {
  final sums = {for (final p in AccountPurpose.values) p: 0};
  sums[AccountPurpose.invest] = depotMinor;
  for (final a in accounts) {
    if (a.currency != currency) continue;
    final p = const {'card', 'credit_card'}.contains(a.accountType)
        ? AccountPurpose.everyday
        : (accountPurpose(a) ?? typePurpose(a.accountType));
    sums[p] = sums[p]! + a.balanceMinor;
  }
  return sums;
}

/// Key for spending without a category (never a real id).
const uncategorisedKey = '_none';

String categoryKeyOf(MonthlyCategorySpend c) => c.categoryId ?? uncategorisedKey;

/// Categories by total spending in the window, largest first.
List<({String key, String name, int total})> topCategories(List<MonthlyCategorySpend> rows, String currency) {
  final totals = <String, ({String key, String name, int total})>{};
  for (final r in rows) {
    if (r.currency != currency) continue;
    final k = categoryKeyOf(r);
    final e = totals[k];
    totals[k] = (key: k, name: r.categoryName, total: (e?.total ?? 0) + r.outflowMinor);
  }
  return totals.values.toList()..sort((a, b) => b.total.compareTo(a.total));
}

/// One category's spending per month, zero where there was none.
List<({String month, int minor})> categorySeries(
  List<MonthlyCategorySpend> rows,
  String currency,
  String key,
  List<String> months,
) {
  final by = {
    for (final r in rows)
      if (r.currency == currency && categoryKeyOf(r) == key) r.month: r.outflowMinor,
  };
  return [for (final m in months) (month: m, minor: by[m] ?? 0)];
}

/// Period sizes of the analysis in months (same as web).
const analysisPeriods = [1, 3, 6, 12];

/// Months fetched for the analysis; stepping back stays inside them.
const analysisHistoryMonths = 24;

/// The months of a period of [size] months, [offset] periods back from the running one.
List<String> periodWindow(int size, int offset, DateTime now) =>
    monthList(size, DateTime(now.year, now.month - offset * size));

/// Whether one more step back still lies inside the fetched history.
bool canStepBack(int size, int offset, DateTime now) =>
    periodWindow(size, offset + 1, now).first.compareTo(monthList(analysisHistoryMonths, now).first) >= 0;

class PeriodTotals {
  const PeriodTotals(this.inflow, this.outflow, this.savingsRateBps);
  final int inflow;
  final int outflow;
  int get net => inflow - outflow;

  /// Share of income kept in basis points, or null without income.
  final int? savingsRateBps;
}

/// Income, spending and net for exactly the months of the period.
PeriodTotals periodTotals(List<MonthlyCashflow> monthly, String currency, List<String> months) {
  final set = months.toSet();
  var inflow = 0, outflow = 0;
  for (final m in monthly) {
    if (m.currency != currency || !set.contains(m.month)) continue;
    inflow += m.inflowMinor;
    outflow += m.outflowMinor.abs();
  }
  return PeriodTotals(inflow, outflow, inflow > 0 ? (((inflow - outflow) * 10000) / inflow).round() : null);
}

/// Monthly averages over the complete months of the period (running month left out).
/// A one-month period averages the six complete months up to it.
MonthAverages periodAverages(List<MonthlyCashflow> monthly, String currency, List<String> months, DateTime now) {
  final last = months.last;
  final basis = months.length == 1
      ? monthList(7, DateTime(int.parse(last.substring(0, 4)), int.parse(last.substring(5, 7))))
      : months;
  final current = monthKey(now);
  final done = basis.where((m) => m.compareTo(current) < 0).toList()..sort();
  if (months.length == 1 && done.length > 6) done.removeAt(0);
  final set = done.toSet();
  return completeMonthAverages(monthly.where((m) => set.contains(m.month)).toList(), currency, now);
}

/// Spending per category inside the period, largest first.
List<({String key, String name, int total})> periodCategories(
  List<MonthlyCategorySpend> rows,
  String currency,
  List<String> months,
) {
  final set = months.toSet();
  return topCategories(rows.where((r) => set.contains(r.month) && r.outflowMinor > 0).toList(), currency);
}

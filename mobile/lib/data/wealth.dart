import '../api/generated/models.dart';

/// Average monthly spending over the last [months] complete months with bookings
/// (the running month is left out). Mirrors web/src/lib/wealth.ts.
int avgMonthlyOutflow(List<MonthlyCashflow> monthly, String currency, DateTime now, {int months = 3}) {
  final current = '${now.year}-${now.month.toString().padLeft(2, '0')}';
  final past =
      monthly.where((m) => m.currency == currency && m.month.compareTo(current) < 0 && m.outflowMinor != 0).toList()
        ..sort((a, b) => b.month.compareTo(a.month));
  final used = past.take(months).toList();
  if (used.isEmpty) return 0;
  final sum = used.fold<int>(0, (s, m) => s + m.outflowMinor.abs());
  return (sum / used.length).round();
}

/// Months of average spending that liquid money covers, in tenths (42 = 4.2), or null.
int? emergencyFundTenths(int liquidMinor, int avgOutflowMinor) {
  if (avgOutflowMinor <= 0) return null;
  final t = (liquidMinor * 10) ~/ avgOutflowMinor;
  return t < 0 ? 0 : t;
}

/// Below 3 months is thin, 3-6 is fine, 6+ is comfortable.
bool emergencyFundLow(int tenths) => tenths < 30;

import '../api/generated/models.dart';

enum TxSectionKind { forecast, pending, day }

/// One expected booking from a contract: expenses negative, income positive.
class ForecastItem {
  const ForecastItem({
    required this.name,
    required this.date,
    required this.amountMinor,
    required this.currency,
    this.contractId,
  });
  final String name;
  final DateTime date;
  final int amountMinor;
  final String currency;
  final String? contractId;
}

/// One block of the transaction list with the balance at its end.
class TxSection {
  TxSection.forecast(this.month, this.forecast, this.balanceAfter)
    : kind = TxSectionKind.forecast,
      day = null,
      transactions = const [];
  TxSection.pending(this.transactions, this.balanceAfter)
    : kind = TxSectionKind.pending,
      day = null,
      month = null,
      forecast = const [];
  TxSection.day(this.day, this.transactions, this.balanceAfter)
    : kind = TxSectionKind.day,
      month = null,
      forecast = const [];

  final TxSectionKind kind;
  final DateTime? day;

  /// First day of the forecast month.
  final DateTime? month;
  final List<Transaction> transactions;
  final List<ForecastItem> forecast;

  /// Balance after this block: end of day, after pending bookings, or at the end of the
  /// forecast month. Null when no running balance can be shown.
  final int? balanceAfter;

  /// Net amount of the block without internal transfers.
  int get sumMinor => kind == TxSectionKind.forecast
      ? forecast.fold(0, (s, o) => s + o.amountMinor)
      : transactions.where((t) => !t.isInternalTransfer).fold(0, (s, t) => s + t.amountMinor);
}

DateTime _date(DateTime d) => DateTime(d.year, d.month, d.day);

/// Expected expenses and income from today to the end of the month [monthsAhead] after the
/// running one, oldest first (same rule as the web UI).
List<ForecastItem> forecastItems(CashflowForecast? f, DateTime now, int monthsAhead) {
  if (f == null) return const [];
  final today = _date(now);
  final end = DateTime(now.year, now.month + 1 + monthsAhead, 0);
  final out = <ForecastItem>[];
  void add(UpcomingObligation o, int sign) {
    final d = _date(o.dueDate.toLocal());
    if (d.isBefore(today) || d.isAfter(end)) return;
    out.add(
      ForecastItem(
        name: o.providerName,
        date: d,
        amountMinor: sign * o.amountMinor.abs(),
        currency: o.currency,
        contractId: o.contractId,
      ),
    );
  }

  for (final o in f.upcomingObligations) {
    add(o, -1);
  }
  for (final o in f.upcomingIncome) {
    add(o, 1);
  }
  out.sort((a, b) => a.date == b.date ? a.amountMinor.compareTo(b.amountMinor) : a.date.compareTo(b.date));
  return out;
}

/// Splits [txs] (newest first) into forecast months (furthest first), pending and one block
/// per booking day.
///
/// [balanceMinor] is the current (booked) balance of the accounts in scope; it is
/// walked back through the booked transactions, so every day shows its end-of-day
/// balance, pending shows the balance once they are booked and every forecast month the
/// balance at its end. Pass null when the list is filtered (search, category, kind,
/// person) and a running balance would be wrong.
List<TxSection> buildTxSections(List<Transaction> txs, {int? balanceMinor, List<ForecastItem> forecast = const []}) {
  final pending = txs.where((t) => t.status == 'pending').toList();
  final booked = txs.where((t) => t.status != 'pending').toList()
    ..sort((a, b) => b.bookingDate.compareTo(a.bookingDate));
  final out = <TxSection>[];
  final pendingSum = pending.fold<int>(0, (s, t) => s + t.amountMinor);
  final afterPending = balanceMinor == null ? null : balanceMinor + pendingSum;

  final months = <DateTime>{for (final f in forecast) DateTime(f.date.year, f.date.month)}.toList()..sort();
  final monthSections = <TxSection>[];
  int? running = afterPending;
  for (final m in months) {
    final items = forecast.where((f) => f.date.year == m.year && f.date.month == m.month).toList();
    if (running != null) running += items.fold<int>(0, (s, f) => s + f.amountMinor);
    monthSections.add(TxSection.forecast(m, items, running));
  }
  out.addAll(monthSections.reversed);

  if (pending.isNotEmpty) out.add(TxSection.pending(pending, afterPending));
  int? bal = balanceMinor;
  DateTime? day;
  var bucket = <Transaction>[];
  void flush() {
    if (day == null) return;
    out.add(TxSection.day(day, bucket, bal));
    if (bal != null) bal = bal! - bucket.fold<int>(0, (s, t) => s + t.amountMinor);
  }

  for (final t in booked) {
    final d = _date(t.bookingDate);
    if (day != d) {
      flush();
      day = d;
      bucket = [];
    }
    bucket.add(t);
  }
  flush();
  return out;
}

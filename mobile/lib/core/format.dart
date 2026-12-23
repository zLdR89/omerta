import 'package:intl/intl.dart';

/// Formats money given in integer minor units without ever going through a
/// floating-point value (AGENTS.md: money is int64 minor units).
class Money {
  Money._();

  static const _zeroDecimal = {'JPY', 'KRW', 'CLP', 'ISK', 'HUF', 'VND'};

  static int decimalsFor(String currency) => _zeroDecimal.contains(currency.toUpperCase()) ? 0 : 2;

  /// `-128450, EUR, de` → `−1.284,50 €`; `en` → `−€1,284.50`.
  /// [signed] forces a leading `+` for positive values (income).
  /// [compact] drops the fraction (KPI tiles): `42.518 €`.
  static String format(int minor, String currency, String locale, {bool signed = false, bool compact = false}) {
    final cur = currency.isEmpty ? 'EUR' : currency.toUpperCase();
    final decimals = decimalsFor(cur);
    var divisor = 1;
    for (var i = 0; i < decimals; i++) {
      divisor *= 10;
    }
    final negative = minor < 0;
    final abs = negative ? -minor : minor;
    var whole = abs ~/ divisor;
    var frac = abs % divisor;
    if (compact && decimals > 0) {
      if (frac * 2 >= divisor) whole += 1;
      frac = 0;
    }
    final symbols = NumberFormat.decimalPattern(locale).symbols;
    final wholeText = NumberFormat.decimalPattern(locale).format(whole);
    final number = (compact || decimals == 0)
        ? wholeText
        : '$wholeText${symbols.DECIMAL_SEP}${frac.toString().padLeft(decimals, '0')}';
    final currencyFormat = NumberFormat.simpleCurrency(locale: locale, name: cur);
    final symbol = currencyFormat.currencySymbol;
    final prefix = currencyFormat.format(1).startsWith(symbol);
    final body = prefix ? '$symbol$number' : '$number\u00A0$symbol';
    final sign = negative ? '\u2212' : (signed && minor > 0 ? '+' : '');
    return '$sign$body';
  }

  /// A count in tenths with one decimal (42 → `4,2` / `4.2`).
  static String tenths(int tenths, String locale) {
    final dec = NumberFormat.decimalPattern(locale).symbols.DECIMAL_SEP;
    return '${tenths ~/ 10}$dec${tenths % 10}';
  }

  /// Percent with one decimal from basis points (e.g. 2140 → `21,4 %`).
  static String percentFromBasisPoints(int bp, String locale, {bool signed = false}) {
    final negative = bp < 0;
    final abs = negative ? -bp : bp;
    final whole = abs ~/ 100;
    final tenth = (abs % 100 + 5) ~/ 10;
    final carry = tenth >= 10 ? 1 : 0;
    final dec = NumberFormat.decimalPattern(locale).symbols.DECIMAL_SEP;
    final text = '${whole + carry}$dec${tenth % 10}';
    final sign = negative ? '\u2212' : (signed && bp > 0 ? '+' : '');
    return locale.startsWith('de') ? '$sign$text\u00A0%' : '$sign$text%';
  }

  /// Parses user input ("12,34", "12.34", "1.234,56") into minor units without floats.
  static int? parse(String input, {int decimals = 2}) {
    final s = input.trim().replaceAll(RegExp(r'[\s\u00A0]'), '');
    if (s.isEmpty) return null;
    final lastSep = s.lastIndexOf(RegExp(r'[.,]'));
    var whole = s;
    var frac = '';
    if (lastSep >= 0 && s.length - lastSep - 1 <= decimals) {
      whole = s.substring(0, lastSep);
      frac = s.substring(lastSep + 1);
    }
    whole = whole.replaceAll(RegExp(r'[.,]'), '');
    if (whole.isEmpty) whole = '0';
    if (!RegExp(r'^\d+$').hasMatch(whole) || !RegExp(r'^\d*$').hasMatch(frac)) return null;
    var factor = 1;
    for (var i = 0; i < decimals; i++) {
      factor *= 10;
    }
    return int.parse(whole) * factor + (decimals == 0 ? 0 : int.parse(frac.padRight(decimals, '0')));
  }

  /// Minor units as editable text with a locale-neutral comma ("1234,50").
  static String toInput(int minor, {int decimals = 2}) {
    if (decimals == 0) return '$minor';
    var factor = 1;
    for (var i = 0; i < decimals; i++) {
      factor *= 10;
    }
    final sign = minor < 0 ? '-' : '';
    final abs = minor.abs();
    return '$sign${abs ~/ factor},${(abs % factor).toString().padLeft(decimals, '0')}';
  }

  /// Quantity stored in millionths (holdings) → "12,5" / "12.5", up to 6 decimals.
  static String quantityMicros(int micros, String locale) {
    final negative = micros < 0;
    final abs = micros.abs();
    final whole = NumberFormat.decimalPattern(locale).format(abs ~/ 1000000);
    var frac = (abs % 1000000).toString().padLeft(6, '0').replaceFirst(RegExp(r'0+$'), '');
    final sep = NumberFormat.decimalPattern(locale).symbols.DECIMAL_SEP;
    return '${negative ? '\u2212' : ''}$whole${frac.isEmpty ? '' : '$sep$frac'}';
  }

  /// Parses a quantity like "12,5" into millionths.
  static int? parseMicros(String input) => parse(input, decimals: 6);

  /// Whole percent.
  static String percent(int value, String locale) => locale.startsWith('de') ? '$value\u00A0%' : '$value%';
}

class Dates {
  Dates._();

  static String dayMonth(DateTime d, String locale) => DateFormat('d. MMM', locale).format(d.toLocal());

  /// Without the year: "31.12." or "31 Dec".
  static String shortDay(DateTime d, String locale) =>
      DateFormat(locale.startsWith('de') ? 'dd.MM.' : 'd MMM', locale).format(d.toLocal());
  static String short(DateTime d, String locale) =>
      DateFormat(locale.startsWith('de') ? 'dd.MM.yyyy' : 'yyyy-MM-dd', locale).format(d.toLocal());
  static String weekdayLong(DateTime d, String locale) => DateFormat('EEE d. MMM', locale).format(d.toLocal());
  static String monthYear(DateTime d, String locale) => DateFormat('MMM yyyy', locale).format(d.toLocal());
  static String monthShort(DateTime d, String locale) => DateFormat('MMM', locale).format(d.toLocal()).toUpperCase();
  static String time(DateTime d, String locale) => DateFormat.Hm(locale).format(d.toLocal());
  static String dateTime(DateTime d, String locale) => DateFormat('d. MMM yyyy, HH:mm', locale).format(d.toLocal());

  static DateTime dateOnly(DateTime d) {
    final l = d.toLocal();
    return DateTime(l.year, l.month, l.day);
  }

  /// `yyyy-MM-dd` for API query parameters.
  static String iso(DateTime d) => DateFormat('yyyy-MM-dd').format(d);
}

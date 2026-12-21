import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:omerta/core/format.dart';

void main() {
  setUpAll(() async {
    await initializeDateFormatting('de');
    await initializeDateFormatting('en');
  });

  group('Money.format', () {
    test('formats minor units with locale separators and no float rounding', () {
      expect(Money.format(123456, 'EUR', 'de'), contains('1.234,56'));
      expect(Money.format(123456, 'EUR', 'en'), contains('1,234.56'));
      // 2^53 + 1 cannot be represented as a double; integer math keeps the last digit.
      expect(Money.format(9007199254740993, 'EUR', 'en'), contains('90,071,992,547,409.93'));
    });

    test('signs and zero-decimal currencies', () {
      expect(Money.format(-500, 'EUR', 'de', signed: true), contains('5,00'));
      expect(Money.format(-500, 'EUR', 'de', signed: true), isNot(contains('+')));
      expect(Money.format(500, 'EUR', 'de', signed: true), contains('+'));
      expect(Money.format(1500, 'JPY', 'en'), contains('1,500'));
      expect(Money.format(1500, 'JPY', 'en'), isNot(contains('.')));
    });

    test('compact rounds half up to whole units', () {
      expect(Money.format(1250, 'EUR', 'de', compact: true), contains('13'));
      expect(Money.format(1249, 'EUR', 'de', compact: true), contains('12'));
    });
  });

  group('Money.parse', () {
    test('accepts comma and dot decimals and thousands separators', () {
      expect(Money.parse('12,34'), 1234);
      expect(Money.parse('12.34'), 1234);
      expect(Money.parse('1.234,56'), 123456);
      expect(Money.parse('1,234.56'), 123456);
      expect(Money.parse('1.234'), 123400);
      expect(Money.parse('7'), 700);
      expect(Money.parse('0,5'), 50);
      expect(Money.parse(' 3 000,00 '), 300000);
    });

    test('rejects garbage', () {
      expect(Money.parse(''), isNull);
      expect(Money.parse('abc'), isNull);
      expect(Money.parse('1,2,x'), isNull);
    });

    test('quantities in millionths', () {
      expect(Money.parseMicros('12,5'), 12500000);
      expect(Money.parseMicros('0.000001'), 1);
      expect(Money.quantityMicros(12500000, 'de'), '12,5');
      expect(Money.quantityMicros(3000000, 'en'), '3');
    });

    test('toInput round-trips', () {
      for (final v in [0, 1, 99, 100, 123456, -4200]) {
        expect(Money.parse(Money.toInput(v).replaceAll('-', '')), v.abs());
      }
    });
  });

  test('percent from basis points', () {
    expect(Money.percentFromBasisPoints(1250, 'de'), contains('12,5'));
    expect(Money.percentFromBasisPoints(1250, 'en', signed: true), contains('+'));
  });
}

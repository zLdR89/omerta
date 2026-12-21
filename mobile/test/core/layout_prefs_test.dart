import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/core/layout_prefs.dart';

void main() {
  test('stored overview order is repaired', () {
    expect(normaliseDashOrder(null), dashSections);
    final o = normaliseDashOrder(['recent', 'bogus', 'recent', 'kpis']);
    expect(o.take(2), ['recent', 'kpis']);
    expect(o.toSet(), dashSections.toSet());
    expect(o.length, dashSections.length);
  });
}

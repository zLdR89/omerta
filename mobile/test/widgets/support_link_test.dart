import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/core/app_info.dart';

import '../support/app_harness.dart';

Future<void> openMoreEnd(WidgetTester tester) async {
  await tester.tap(find.text('Mehr').last);
  await settle(tester);
  await tester.drag(find.byType(CustomScrollView).last, const Offset(0, -2000));
  await settle(tester);
}

void main() {
  testWidgets('native builds do not show the support link by default', (tester) async {
    await pumpOmerta(tester);
    await openMoreEnd(tester);
    expect(find.textContaining('Omerta · v'), findsOneWidget);
    expect(find.text('Omerta unterstützen'), findsNothing);
    debugDefaultTargetPlatformOverride = null;
  });

  testWidgets('the support link closes the More page when switched on', (tester) async {
    AppInfo.supportLink = true;
    addTearDown(() => AppInfo.supportLink = false);
    await pumpOmerta(tester);
    await openMoreEnd(tester);
    expect(find.text('Omerta unterstützen').hitTestable(), findsOneWidget);
    debugDefaultTargetPlatformOverride = null;
  });

  test('the link follows the language', () {
    expect(AppInfo.supportUrl('de').toString(), 'https://zldr89.github.io/omerta/de/#support');
    expect(AppInfo.supportUrl('en').toString(), 'https://zldr89.github.io/omerta/#support');
  });
}

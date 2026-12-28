import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/core/bundled_demo.dart';
import 'package:omerta/core/clock.dart';
import 'package:omerta/core/session.dart';

import '../support/app_harness.dart';

void main() {
  testWidgets('the demo needs no server and leaves nothing behind', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en', paired: false);
    api.handler = (method, path, body) => throw StateError('the demo asked a server for $path');
    addTearDown(endBundledDemo);
    await tester.ensureVisible(find.text('Try the demo'));
    await settle(tester);
    await tester.runAsync(() async {
      await tester.tap(find.text('Try the demo'));
      await Future<void>.delayed(const Duration(milliseconds: 500));
    });
    await settle(tester);
    expect(find.text('Contracts'), findsWidgets);
    expect(find.text('FitPulse Fitness GmbH'), findsWidgets);

    final container = ProviderScope.containerOf(tester.element(find.byType(Scaffold).first));
    expect(await container.read(secureStoreProvider).read('omerta.session.v1'), isNull);
    await container.read(sessionProvider.notifier).clear();
    await settle(tester);
    expect(find.text('Try the demo'), findsOneWidget);
    expect(bundledDemo, isNull);
    expect(AppClock.now().difference(DateTime.now()).inMinutes, 0);
  });
}

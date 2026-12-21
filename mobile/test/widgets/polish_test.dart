import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/core/user_prefs.dart';
import 'package:omerta/features/dashboard/workspace_switcher.dart';
import 'package:omerta/ui/top_bar.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../support/app_harness.dart';

void main() {
  testWidgets('global top bar appears on every main tab and shell has no bottom search button', (tester) async {
    await pumpOmerta(tester, platform: TargetPlatform.iOS);
    // Floating glass tab bar has no circular search button.
    expect(find.byTooltip('Suche'), findsNothing);
    expect(find.byType(MobileTopBar), findsOneWidget);
    expect(find.byType(WorkspaceButton), findsOneWidget);

    for (final tab in ['Umsätze', 'Verträge', 'Analyse', 'Mehr']) {
      await tester.tap(find.text(tab).last);
      await settle(tester);
      expect(find.byType(MobileTopBar), findsOneWidget, reason: 'top bar on $tab');
      expect(find.byType(WorkspaceButton), findsOneWidget, reason: 'workspace switcher on $tab');
    }
  });

  testWidgets('unread transaction dots appear for newer bookings and clear via mark-all-read', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    // Seed watermark before 2026-12-18 so the 3 newest fixture transactions are unread.
    final ctx = tester.element(find.byType(MobileTopBar));
    final container = ProviderScope.containerOf(ctx);
    await container.read(userPrefsProvider.notifier).set('tx_seen.ws-demo', {
      'before': '2026-12-17T23:59:59.000Z',
      'ids': <String>[],
    });
    await settle(tester);

    await tester.tap(find.text('Transactions').last);
    await settle(tester);

    expect(find.byTooltip('Mark all read'), findsOneWidget);
    expect(find.bySemanticsLabel('Unread'), findsWidgets);

    await tester.tap(find.byTooltip('Mark all read'));
    await settle(tester);

    expect(find.byTooltip('Mark all read'), findsNothing);
    expect(find.bySemanticsLabel('Unread'), findsNothing);
  });
}

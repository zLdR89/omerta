import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

const _account = 'fa320ebe-7a7b-553e-a927-3d93c60dbd1b';
const _movePath = 'POST /api/v1/workspaces/ws-demo/accounts/$_account/move';

void main() {
  testWidgets('moving an account shows what changes and waits for a yes', (tester) async {
    final t = FakeTransport();
    t.fixtures['GET /api/v1/accounts'] = t.fixtures['GET /api/v1/workspaces/ws-demo/accounts'];
    final accounts = (t.fixtures['GET /api/v1/accounts']! as Map)['accounts'] as List;
    for (final a in accounts.cast<Map>()) {
      a['workspace_id'] = 'ws-demo';
    }
    final result = {
      'dry_run': true,
      'accounts': 1,
      'transactions': 42,
      'categorized': 40,
      'categories_matched': ['Groceries'],
      'categories_created': ['Garden'],
      'contracts_cleared': 0,
      'persons_cleared': 0,
      'account_persons_cleared': 1,
      'transfers_reopened': 2,
      'shares_ended': 0,
      'links_split': 0,
      'connection_moved': false,
    };
    t.fixtures['$_movePath/preview'] = result;
    t.fixtures[_movePath] = {
      ...accounts.cast<Map>().firstWhere((a) => a['id'] == _account).cast<String, Object?>(),
      'move': {...result, 'dry_run': false},
    };
    await pumpOmerta(tester, locale: 'en', transport: t, workspaceId: 'ws-demo');
    GoRouter.of(tester.element(find.byType(Navigator).last)).go('/more/workspaces');
    await settle(tester);
    await tester.scrollUntilVisible(find.text('C24 Smart Giro'), 200, scrollable: find.byType(Scrollable).last);
    // Clear of the tab bar at the bottom.
    await tester.drag(find.byType(Scrollable).last, const Offset(0, -200));
    await settle(tester);
    await tester.tap(find.text('C24 Smart Giro'));
    await settle(tester);

    Future<void> pick() async {
      await tester.tap(find.widgetWithText(ChoiceChip, 'Nordic Studio UG'));
      await settle(tester);
    }

    await pick();
    expect(find.text('Move to Nordic Studio UG?'), findsOneWidget);
    expect(find.textContaining('42 bookings move along.'), findsOneWidget);
    expect(find.textContaining('New categories in the target: Garden.'), findsOneWidget);
    expect(find.textContaining('2 internal transfers count as income or spending again'), findsOneWidget);
    expect(find.textContaining('lose their contract'), findsNothing);
    await tester.tap(find.text('Cancel'));
    await settle(tester);
    expect(t.calls, isNot(contains(_movePath)));

    await pick();
    await tester.tap(find.widgetWithText(FilledButton, 'Move'));
    await settle(tester);
    expect(t.calls, contains(_movePath));
  });
}

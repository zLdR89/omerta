import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

void main() {
  testWidgets('the account sheet lists the linked import and splits it off', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    String? unlinked;
    api.handler = (method, path, body) {
      if (method == 'POST' && path.endsWith('/unlink')) {
        unlinked = path;
        return FakeTransport.json({'accounts': <Object>[]});
      }
      return null;
    };
    final scroll = find.byType(Scrollable).first;
    await tester.scrollUntilVisible(find.text('+1 source'), 300, scrollable: scroll);
    final row = find.ancestor(of: find.text('+1 source'), matching: find.byType(InkWell)).first;
    final menu = find.descendant(of: row, matching: find.byTooltip('Account actions'));
    expect(menu, findsOneWidget);
    // Centre the row, clear of the header and the floating navigation bar.
    await Scrollable.ensureVisible(tester.element(menu), alignment: 0.5);
    await settle(tester);
    await tester.tap(menu);
    await settle(tester);
    await tester.scrollUntilVisible(
      find.text('SOURCES'),
      200,
      scrollable: find.descendant(of: find.byType(DraggableScrollableSheet), matching: find.byType(Scrollable)).first,
    );
    await settle(tester);
    expect(find.text('SOURCES'), findsOneWidget);
    expect(find.textContaining('5 duplicates hidden'), findsOneWidget);
    await tester.ensureVisible(find.text('Split'));
    await settle(tester);
    await tester.tap(find.text('Split'));
    await settle(tester);
    expect(unlinked, isNotNull);
  });

  testWidgets('a possible duplicate is flagged and can be confirmed', (tester) async {
    final fixtures = FakeTransport.loadFixtures();
    final list = (fixtures['GET /api/v1/workspaces/ws-demo/transactions']! as Map).cast<String, Object?>();
    final txs = (list['transactions']! as List).cast<Map<String, Object?>>();
    final first = Map<String, Object?>.from(txs.first)
      ..['duplicate_of'] = txs[1]['id']
      ..['duplicate_state'] = 'suspect';
    fixtures['GET /api/v1/workspaces/ws-demo/transactions'] = {
      ...list,
      'transactions': [first, ...txs.skip(1)],
    };
    final transport = FakeTransport(fixtures);
    String? decided;
    transport.handler = (method, path, body) {
      if (method == 'POST' && path.endsWith('/duplicate')) {
        decided = (body! as Map)['action'] as String;
        return FakeTransport.json({...first, 'duplicate_state': 'confirmed'});
      }
      return null;
    };
    await pumpOmerta(tester, size: tablet, locale: 'en', transport: transport);
    await tester.tap(find.text('Transactions').last);
    await settle(tester);
    // The newest booking is the suspect: flagged in the list, decided in the detail pane.
    expect(find.textContaining('Possible duplicate'), findsWidgets);
    await tester.ensureVisible(find.text('Is a duplicate'));
    await tester.tap(find.text('Is a duplicate'));
    await settle(tester);
    expect(decided, 'confirm');
  });
}

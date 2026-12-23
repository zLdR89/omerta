import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

void main() {
  testWidgets('transactions list shows counterparties grouped by day', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('Transactions').last);
    await settle(tester);
    expect(find.text('MusicWave Audio'), findsWidgets);
    expect(find.textContaining('Today'), findsWidgets);
    expect(api.calls, contains('GET /api/v1/workspaces/ws-demo/transactions'));
  });

  testWidgets('tablet shows transaction detail next to the list', (tester) async {
    await pumpOmerta(tester, size: tablet, locale: 'en');
    await tester.tap(find.text('Transactions').last);
    await settle(tester);
    // The newest transaction is selected right away; the detail pane sits beside the list.
    expect(find.text('Save & next'), findsOneWidget);
    expect(find.byType(VerticalDivider), findsWidgets);
  });

  testWidgets('contracts show the monthly average, groups and income', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('Contracts').last);
    await settle(tester);
    expect(find.text('AVG FIXED COSTS / MONTH'), findsOneWidget);
    expect(find.text('INCOME / MONTH'), findsOneWidget);
    expect(find.text('Apartment Rent'), findsOneWidget);
    await tester.scrollUntilVisible(find.text('Salary Alex'), 300, scrollable: find.byType(Scrollable).first);
    expect(find.text('Income'), findsWidgets);
    expect(tester.takeException(), isNull);
  });

  testWidgets('analytics chart switches to a table view', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('Analytics').last);
    await settle(tester);
    await tester.tap(find.text('Table'));
    await settle(tester);
    expect(find.byType(Table), findsOneWidget);
  });

  testWidgets('more lists admin sections and opens security with devices', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('More').last);
    await settle(tester);
    expect(find.text('Bank connections'), findsOneWidget);
    await tester.scrollUntilVisible(find.text('Security & app lock'), 200, scrollable: find.byType(Scrollable).first);
    // Clear of the navigation bar, which covers the lower edge.
    await tester.drag(find.byType(Scrollable).first, const Offset(0, -150));
    await settle(tester);
    await tester.tap(find.text('Security & app lock'));
    await settle(tester);
    expect(find.text('PAIRED DEVICES'), findsOneWidget);
  });

  testWidgets('ordinary admin actions run like a web session', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    api.handler = (method, path, body) =>
        method == 'POST' && path.endsWith('/rules/apply') ? FakeTransport.json({'updated': 3}) : null;
    await tester.tap(find.text('More').last);
    await settle(tester);
    await tester.tap(find.text('Rules & categories'));
    await settle(tester);
    await tester.tap(find.text('Apply rules to history'));
    await settle(tester);
    expect(find.byType(Dialog), findsNothing);
    expect(api.calls.where((c) => c.startsWith('POST') && c.endsWith('/rules/apply')), hasLength(1));
  });

  testWidgets('critical actions ask for biometric elevation', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    api.handler = (method, path, body) => method == 'POST' && path.endsWith('/rules/apply')
        ? FakeTransport.json({'error': 'elevation_required'}, status: 403)
        : null;
    await tester.tap(find.text('More').last);
    await settle(tester);
    await tester.tap(find.text('Rules & categories'));
    await settle(tester);
    await tester.tap(find.text('Apply rules to history'));
    await settle(tester);
    // The server asked for an elevation; the demo session has no hardware key, so the app
    // explains why it cannot elevate instead of retrying.
    expect(find.byType(Dialog), findsOneWidget);
    expect(api.calls.where((c) => c.endsWith('/rules/apply')), hasLength(1));
  });
}

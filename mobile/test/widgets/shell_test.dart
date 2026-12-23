import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/features/dashboard/dashboard_screen.dart';
import 'package:omerta/features/dashboard/workspace_switcher.dart';
import 'package:material_ui/material_ui.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

void main() {
  const tabs = ['Umsätze', 'Verträge', 'Analyse', 'Mehr', 'Übersicht'];

  Future<void> visitAllTabs(WidgetTester tester) async {
    for (final t in tabs) {
      await tester.tap(find.text(t).last);
      await settle(tester);
      expect(tester.takeException(), isNull, reason: 'tab $t');
    }
  }

  testWidgets('Android phone uses a Material 3 navigation bar', (tester) async {
    await pumpOmerta(tester);
    expect(find.byType(NavigationBar), findsOneWidget);
    expect(find.byType(NavigationRail), findsNothing);
    await visitAllTabs(tester);
  });

  testWidgets('Android tablet uses a navigation rail', (tester) async {
    await pumpOmerta(tester, size: tablet);
    expect(find.byType(NavigationRail), findsOneWidget);
    expect(find.byType(NavigationBar), findsNothing);
    await visitAllTabs(tester);
  });

  testWidgets('iPhone uses the floating tab bar, not Material navigation', (tester) async {
    await pumpOmerta(tester, platform: TargetPlatform.iOS);
    expect(find.byType(NavigationBar), findsNothing);
    expect(find.byType(NavigationRail), findsNothing);
    await visitAllTabs(tester);
  });

  testWidgets('iPad uses a top tab bar', (tester) async {
    await pumpOmerta(tester, size: tablet, platform: TargetPlatform.iOS);
    expect(find.byType(NavigationRail), findsNothing);
    expect(find.byType(NavigationBar), findsNothing);
    await visitAllTabs(tester);
  });

  testWidgets('dashboard shows accounts with balances from the server', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.scrollUntilVisible(find.text('ING Extra-Konto'), 300, scrollable: find.byType(Scrollable).first);
    expect(find.text('ING Extra-Konto'), findsOneWidget);
  });

  testWidgets('dashboard lists the linked import once and shows budgets and latest bookings', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    final scroll = find.byType(Scrollable).first;
    // Price alerts sit above the budgets now, so scroll down to them.
    await tester.scrollUntilVisible(find.text('Budgets this month'), 300, scrollable: scroll);
    expect(find.text('Budgets this month'), findsOneWidget);
    // The historical import is linked into its live account: no twin, no merge banner,
    // and the live account carries a "+1 source" badge.
    await tester.scrollUntilVisible(find.text('+1 source'), 300, scrollable: scroll);
    expect(find.text('+1 source'), findsOneWidget);
    expect(find.textContaining('can be merged'), findsNothing);
    expect(find.text('C24 Smart Giro'), findsOneWidget);
    // Accounts are grouped by purpose by default; a tap collapses a group and it stays so.
    final ing = find.byKey(const ValueKey('group:accounts:purpose:savings'));
    await tester.scrollUntilVisible(ing, -200, scrollable: scroll);
    await tester.drag(scroll, const Offset(0, 200));
    await settle(tester);
    final rows = find.byTooltip('Account actions').evaluate().length;
    await tester.tap(ing);
    await settle(tester);
    expect(find.byTooltip('Account actions').evaluate().length, lessThan(rows));
    await tester.scrollUntilVisible(find.text('Latest transactions'), 300, scrollable: scroll);
    expect(find.text('Latest transactions'), findsOneWidget);
  });

  testWidgets('the header person choice scopes the dashboard', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.byType(WorkspaceButton));
    await settle(tester);
    await tester.tap(find.text('Me').last);
    await settle(tester);
    expect(api.calls.where((c) => c.contains('/budgets/status')).length, greaterThanOrEqualTo(2));
    expect(find.text('C24 Pocket'), findsNothing);
  });

  testWidgets('overview sections can be switched off and stay off', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.bySemanticsLabel('Customise overview'));
    await settle(tester);
    final row = find.ancestor(of: find.text('Latest transactions'), matching: find.byType(ListTile));
    await tester.tap(find.descendant(of: row, matching: find.byType(Switch)));
    await settle(tester);
    await tester.tapAt(const Offset(20, 20));
    await settle(tester);
    final scroll = find.byType(Scrollable).first;
    await tester.drag(scroll, const Offset(0, -3000));
    await settle(tester);
    expect(find.text('Latest transactions'), findsNothing);
  });

  testWidgets('dragging an account onto another group moves it there', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    Object? patched;
    api.handler = (method, path, body) {
      if (method == 'PATCH' && path.contains('/accounts/')) {
        patched = body;
        return FakeTransport.json(FakeTransport.loadFixtures().values.first);
      }
      return null;
    };
    final scroll = find.byType(Scrollable).first;
    final savings = find.byKey(const ValueKey('group:accounts:purpose:savings'));
    await tester.scrollUntilVisible(savings, 300, scrollable: scroll);
    await settle(tester);
    // Bring the everyday rows above the savings header into view as well.
    await tester.drag(scroll, const Offset(0, 260));
    await settle(tester);
    final giro = find.text('C24 Smart Giro').first;
    final gesture = await tester.startGesture(tester.getCenter(giro));
    await tester.pump(const Duration(milliseconds: 700));
    await gesture.moveTo(tester.getCenter(savings));
    await tester.pump();
    await gesture.moveTo(tester.getCenter(savings) + const Offset(0, 2));
    await tester.pump();
    await gesture.up();
    await settle(tester);
    expect(patched, isA<Map>());
    expect((patched! as Map)['group_name'], '@savings');
  });

  testWidgets('a bank notice opens the connections over the overview and Back returns there', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.textContaining('Consent expires').first);
    await settle(tester);
    expect(find.byType(DashboardScreen, skipOffstage: false), findsOneWidget);
    expect(find.text('Bank connections'), findsWidgets);
    final nav = tester.state<NavigatorState>(find.byType(Navigator).first);
    nav.pop();
    await settle(tester);
    expect(find.textContaining('Consent expires'), findsWidgets);
  });

  testWidgets('sheets open above the navigation bar', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('FitPulse Fitness GmbH').first);
    await settle(tester);
    final sheet = find.byType(BottomSheet);
    expect(sheet, findsOneWidget);
    // The sheet lives on the root navigator, so no tab bar is painted over it.
    final navs = find.ancestor(of: sheet, matching: find.byType(Navigator));
    expect(navs, findsOneWidget);
  });

  testWidgets('switching to a workspace with persons keeps the switcher open for the person', (tester) async {
    const biz = '5df408a8-81b3-5511-9780-792f2f3b9a24';
    final t = FakeTransport();
    t.handler = (method, path, body) => switch (path) {
      '/api/v1/workspaces/$biz/persons' => FakeTransport.json({
        'persons': [
          {
            'id': 'p-robin',
            'workspace_id': biz,
            'name': 'Robin',
            'is_shared': false,
            'created_at': '2026-12-01T00:00:00Z',
          },
        ],
      }),
      _ => null,
    };
    await pumpOmerta(tester, locale: 'en', transport: t);
    await tester.tap(find.byType(WorkspaceButton));
    await settle(tester);
    await tester.tap(find.text('Nordic Studio UG'));
    await settle(tester);
    expect(find.text('Robin'), findsOneWidget);
    await tester.tap(find.text('Robin'));
    await settle(tester);
    expect(find.text('Robin'), findsOneWidget, reason: 'the header names the chosen person');
    expect(find.text('Nordic Studio UG'), findsNothing, reason: 'choosing the person closes the sheet');
  });

  testWidgets('alone with one workspace and no persons the header shows the app mark', (tester) async {
    final t = FakeTransport();
    t.handler = (method, path, body) => switch (path) {
      '/api/v1/workspaces' => FakeTransport.json({
        'workspaces': [(t.fixtures['GET /api/v1/workspaces']! as Map)['workspaces'][0]],
      }),
      '/api/v1/workspaces/ws-demo/persons' => FakeTransport.json({'persons': <Object>[]}),
      _ => null,
    };
    await pumpOmerta(tester, locale: 'en', transport: t);
    expect(find.text('Omerta'), findsOneWidget);
    await tester.tap(find.byType(WorkspaceButton));
    await settle(tester);
    expect(find.text('New workspace'), findsOneWidget);
    expect(find.text('New person'), findsOneWidget);
  });

  testWidgets('a workspace without persons shows only its mark in the header', (tester) async {
    final t = FakeTransport();
    t.handler = (method, path, body) =>
        path == '/api/v1/workspaces/ws-demo/persons' ? FakeTransport.json({'persons': <Object>[]}) : null;
    await pumpOmerta(tester, locale: 'en', transport: t);
    expect(find.descendant(of: find.byType(WorkspaceButton), matching: find.text('All')), findsNothing);
    expect(find.byIcon(Icons.keyboard_arrow_down_rounded), findsNothing);
    await tester.tap(find.byType(WorkspaceButton));
    await settle(tester);
    expect(find.text('Nordic Studio UG'), findsOneWidget, reason: 'the mark still opens the switcher');
  });
}

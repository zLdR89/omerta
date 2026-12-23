import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/data/providers.dart';
import 'package:omerta/ui/top_bar.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

const _forecast = 'GET /api/v1/workspaces/ws-demo/cashflow/forecast';

Map<String, Object?> _due(String name, String date) => {
  'contract_id': 'c-$name',
  'provider_name': name,
  'amount_minor': 1000,
  'currency': 'EUR',
  'due_date': date,
  'interval': 'monthly',
};

/// Fixtures whose forecast holds exactly [items] (the fixture day is 2026-12-18).
FakeTransport _transport(List<Map<String, Object?>> items) {
  final fixtures = FakeTransport.loadFixtures();
  final key = fixtures.keys.singleWhere(
    (k) => k.contains('/ws-demo/') && k.contains('forecast'),
    orElse: () => _forecast,
  );
  final body = (fixtures[key]! as Map).cast<String, Object?>();
  final first = ((body['forecasts']! as List).first as Map).cast<String, Object?>();
  fixtures[key] = {
    ...body,
    'forecasts': [
      {...first, 'upcoming_obligations': items, 'upcoming_income': <Object?>[]},
    ],
  };
  return FakeTransport(fixtures);
}

Future<ProviderContainer> _open(WidgetTester tester, List<Map<String, Object?>> items) async {
  await pumpOmerta(tester, locale: 'en', transport: _transport(items));
  await tester.tap(find.text('Transactions').last);
  await settle(tester);
  return ProviderScope.containerOf(tester.element(find.byType(CustomScrollView).last));
}

void main() {
  testWidgets('scrolling up shows the forecast and loads further months', (tester) async {
    final c = await _open(tester, [
      _due('Due December', '2026-12-28T00:00:00Z'),
      _due('Due January', '2027-01-10T00:00:00Z'),
    ]);
    expect(c.read(txForecastMonthsProvider), 0);
    expect(find.text('Due January'), findsNothing);

    await tester.drag(find.byType(CustomScrollView).last, const Offset(0, 300));
    await settle(tester);
    expect(find.text('Due December'), findsOneWidget);
    expect(c.read(txForecastMonthsProvider), greaterThan(0));

    await tester.drag(find.byType(CustomScrollView).last, const Offset(0, 300));
    await settle(tester);
    expect(find.text('Due January'), findsOneWidget);
  });

  testWidgets('the forecast stays reachable when nothing is due this month', (tester) async {
    final c = await _open(tester, [_due('Due January', '2027-01-10T00:00:00Z')]);
    await tester.tap(find.byIcon(Icons.arrow_upward_rounded));
    await settle(tester);
    expect(c.read(txForecastMonthsProvider), greaterThan(0));
    expect(find.text('Due January'), findsOneWidget);
  });

  testWidgets('the header shrinks to the slim bar on scrolling and grows back at today', (tester) async {
    await _open(tester, []);
    final list = find.byType(CustomScrollView).last;
    expect(find.byType(CompactTopBar), findsNothing);
    expect(find.byTooltip('Jump to today'), findsNothing);

    await tester.drag(list, const Offset(0, -400));
    await settle(tester);
    expect(find.byType(CompactTopBar), findsOneWidget);
    expect(find.byType(MobileTopBar), findsNothing);
    expect(find.byTooltip('Search'), findsOneWidget);

    await tester.drag(list, const Offset(0, 1000));
    await settle(tester);
    expect(find.byType(CompactTopBar), findsNothing);
    expect(find.byType(MobileTopBar), findsOneWidget);
  });

  testWidgets('other pages pin a slim bar with their title once scrolled', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('Contracts').last);
    await settle(tester);
    final bar = find.byType(CompactTopBar);
    expect(bar, findsNothing);
    await tester.drag(find.byType(CustomScrollView).first, const Offset(0, -500));
    await settle(tester);
    expect(bar, findsOneWidget);
    expect(find.descendant(of: bar, matching: find.text('Contracts')), findsOneWidget);
    expect(find.descendant(of: bar, matching: find.byType(SyncIconButton)), findsOneWidget);
    expect(find.descendant(of: bar, matching: find.byType(AlertsIconButton)), findsOneWidget);
  });

  testWidgets('analytics links to the depot from the wealth card', (tester) async {
    await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.text('Analytics').last);
    await settle(tester);
    final link = find.text('Portfolio');
    for (var i = 0; i < 12 && link.evaluate().isEmpty; i++) {
      await tester.drag(find.byType(CustomScrollView).first, const Offset(0, -300));
      await settle(tester);
    }
    // Middle of the screen: the slim bar covers the top edge.
    await Scrollable.ensureVisible(tester.element(link), alignment: 0.5);
    await settle(tester);
    await tester.tap(link);
    await settle(tester);
    expect(find.byTooltip('Add holding'), findsOneWidget);
  });

  testWidgets('search opens from its icon and active filters show as removable chips', (tester) async {
    final c = await _open(tester, []);
    expect(find.byType(TextField), findsNothing);
    await tester.tap(find.byTooltip('Search'));
    await settle(tester);
    expect(find.byType(TextField), findsOneWidget);
    await tester.tap(find.byTooltip('Close'));
    await settle(tester);
    expect(find.byType(TextField), findsNothing);

    await tester.tap(find.byTooltip('Filter'));
    await settle(tester);
    await tester.tap(find.widgetWithText(ChoiceChip, 'Expenses'));
    await settle(tester);
    expect(c.read(txFilterProvider).kind, TxKind.expenses);
    expect(find.widgetWithText(InputChip, 'Expenses'), findsOneWidget);
    c.read(txFilterProvider.notifier).set(const TxFilter());
    await settle(tester);
    expect(find.byType(InputChip), findsNothing);
    final dot = tester.widget<Badge>(find.descendant(of: find.byTooltip('Filter'), matching: find.byType(Badge)));
    expect(dot.isLabelVisible, isFalse);
  });

  testWidgets('a failed forecast says so instead of showing zero', (tester) async {
    final t = FakeTransport();
    t.handler = (method, path, body) =>
        path.endsWith('/analytics/forecast') ? FakeTransport.json({'error': 'x'}, status: 500) : null;
    await pumpOmerta(tester, locale: 'en', transport: t);
    await tester.tap(find.text('Transactions').last);
    await settle(tester);
    expect(find.textContaining('Forecast to month end · 0'), findsNothing);
    expect(find.byIcon(Icons.refresh_rounded), findsOneWidget);
  });
}

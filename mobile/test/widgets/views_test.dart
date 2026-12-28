import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

const _own = 'ws-demo', _sam = 'share-sam';

Map<String, Object?> _view({bool start = false, List<String> sources = const [_own, _sam]}) => {
  'id': 'v1',
  'name': '',
  'target_currency': 'EUR',
  'start': start,
  'sources': [
    if (sources.contains(_own))
      {
        'id': _own,
        'kind': 'workspace',
        'name': 'Personal',
        'workspace_kind': 'personal',
        'access': 'owner',
        'default_currency': 'EUR',
      },
    if (sources.contains(_sam))
      {'id': _sam, 'kind': 'share', 'shared_by': 'Sam', 'access': 'view', 'default_currency': 'EUR'},
  ],
  'created_at': '2026-12-01T00:00:00Z',
  'updated_at': '2026-12-01T00:00:00Z',
};

/// A paired app against a server with one combined view of a workspace and a share.
FakeTransport _server({bool start = false, List<String> sources = const [_own, _sam]}) {
  final t = FakeTransport();
  final base =
      ((t.fixtures['GET /api/v1/workspaces/ws-demo/transactions']! as Map)['transactions'] as List).first as Map;
  Map<String, Object?> booking(String id, String who, int minor) => {
    ...base.cast<String, Object?>(),
    'id': id,
    'counterparty_name': who,
    'amount_minor': minor,
    'currency': 'EUR',
    'is_internal_transfer': false,
  };
  final view = _view(start: start, sources: sources);
  final sure = booking('t3', 'Alex Demo', 25000), maybe = booking('t2', 'Refund', 1999);
  t.fixtures.addAll({
    'GET /api/v1/views': {
      'views': [view],
    },
    'GET /api/v1/views/v1/forecast': {
      'forecast': {
        'currency': 'EUR',
        'horizon_days': 30,
        'current_balance_minor': 350000,
        'upcoming_fixed_minor': 135000,
        'free_to_spend_minor': 215000,
        'upcoming_obligations': [
          {'provider_name': 'Rent GmbH', 'due_date': '2026-12-24T12:00:00Z', 'amount_minor': 135000, 'currency': 'EUR'},
        ],
        'upcoming_income': <Object?>[],
      },
      'missing_currencies': <Object?>[],
    },
    'GET /api/v1/views/v1/summary': {
      'view': view,
      'net_worth': {
        'target_currency': 'EUR',
        'cash_balance_minor': 350000,
        'portfolio_market_minor': 0,
        'portfolio_cost_basis_minor': 0,
        'portfolio_gain_minor': 0,
        'portfolio_gain_bps': 0,
        'total_net_worth_minor': 350000,
        'accounts_count': 2,
        'holdings_count': 0,
      },
      'by_source': [
        for (final (id, minor) in [(_own, 100000), (_sam, 250000)])
          if (sources.contains(id))
            {'source_id': id, 'cash_minor': minor, 'portfolio_minor': 0, 'total_minor': minor, 'accounts_count': 1},
      ],
      'monthly': <Object?>[],
      'by_category': <Object?>[],
      'balance_history': <Object?>[],
      'transfers': {'matched': 1, 'suggested': 1},
      'missing_currencies': ['JPY'],
    },
    'GET /api/v1/views/v1/accounts': {'accounts': <Object?>[]},
    'GET /api/v1/views/v1/transactions': {
      'transactions': [
        {
          'source_id': _sam,
          'transaction': sure,
          'transfer': true,
          'partner': {'source_id': _own, 'transaction_id': 't4', 'reason': 'name'},
        },
      ],
      'total': 1,
      'limit': 50,
      'offset': 0,
    },
    'GET /api/v1/views/v1/contracts': {
      'contracts': <Object?>[],
      'target_currency': 'EUR',
      'missing_currencies': <String>[],
      'monthly_expenses_minor': 0,
      'monthly_income_minor': 0,
    },
    'GET /api/v1/views/v1/transfers': {
      'matched': <Object?>[],
      'suggestions': [
        {
          'from': {'source_id': _own, 'transaction': booking('t1', 'Shop', -1999), 'transfer': false},
          'to': {'source_id': _sam, 'transaction': maybe, 'transfer': false},
        },
      ],
      'rejected': <Object?>[],
    },
    'PUT /api/v1/views/v1/transfers': {'status': 'confirmed'},
    'POST /api/v1/views': view,
  });
  return t;
}

void main() {
  testWidgets('the switcher opens a combined view and leads back to a workspace', (tester) async {
    final t = await pumpOmerta(tester, locale: 'en', transport: _server());
    expect(t.calls, isNot(contains('GET /api/v1/views/v1/summary')));
    await tester.tap(find.bySemanticsLabel(RegExp('Switch|Workspace')).first);
    await settle(tester);
    await tester.scrollUntilVisible(find.text('2 sources'), 100, scrollable: find.byType(Scrollable).last);
    await tester.tap(find.text('2 sources'));
    await settle(tester);
    expect(find.text('Total'), findsWidgets);
    expect(find.textContaining('3,500.00'), findsOneWidget);
    expect(find.textContaining('no exchange rate is known: JPY'), findsOneWidget);
    expect(find.bySemanticsLabel('Sync'), findsNothing);
    expect(find.text('TOTAL WEALTH'), findsOneWidget);
    expect(find.text('Shared by Sam'), findsOneWidget);

    await tester.tap(find.bySemanticsLabel(RegExp('Total')).first);
    await settle(tester);
    await tester.tap(find.bySemanticsLabel(RegExp('^Personal, ')).first);
    await settle(tester);
    expect(find.text('TOTAL WEALTH'), findsNothing);
    expect(find.bySemanticsLabel('Sync'), findsWidgets);
  });

  testWidgets('a start view opens first; its bookings are read only and name their source', (tester) async {
    final t = await pumpOmerta(tester, locale: 'en', transport: _server(start: true));
    expect(find.text('TOTAL WEALTH'), findsOneWidget);
    GoRouter.of(tester.element(find.byType(Navigator).last)).go('/transactions');
    await settle(tester);
    expect(find.text('Shared by Sam · Transfer'), findsOneWidget);
    await tester.tap(find.text('Alex Demo'));
    await settle(tester);
    expect(find.text('Transfer between sources: Personal (name matches)'), findsOneWidget);
    await tester.tap(find.text('Open in Shared by Sam'));
    await settle(tester);
    // The booking opens in its own workspace, and the view is left.
    expect(t.calls, contains('GET /api/v1/workspaces/$_sam/accounts'));
    expect(find.text('Shared by Sam · Transfer'), findsNothing);
  });

  testWidgets('a suggested transfer waits for a yes', (tester) async {
    final bodies = <Object?>[];
    final server = _server(start: true);
    server.handler = (method, path, body) {
      if (method == 'PUT' && path.endsWith('/transfers')) bodies.add(body);
      return null;
    };
    await pumpOmerta(tester, locale: 'en', transport: server);
    await tester.tap(find.textContaining('1 pair of bookings may be a transfer'));
    await settle(tester);
    expect(bodies, isEmpty);
    await tester.tap(find.widgetWithText(FilledButton, 'Transfer'));
    await settle(tester);
    expect(bodies, [
      {'from_id': 't1', 'to_id': 't2', 'decision': 'confirmed'},
    ]);
  });

  testWidgets('says so when every source is gone', (tester) async {
    await pumpOmerta(
      tester,
      locale: 'en',
      transport: _server(start: true, sources: const []),
    );
    expect(find.text('Nothing to show'), findsOneWidget);
    expect(find.textContaining('3,500.00'), findsNothing);
  });

  testWidgets('a new view saves the picked sources', (tester) async {
    final bodies = <Object?>[];
    final server = _server(start: true);
    server.handler = (method, path, body) {
      if (method == 'POST' && path == '/api/v1/views') bodies.add(body);
      return null;
    };
    await pumpOmerta(tester, locale: 'en', transport: server);
    await tester.tap(find.bySemanticsLabel(RegExp('Total')).first);
    await settle(tester);
    await tester.scrollUntilVisible(find.text('New combined view'), 100, scrollable: find.byType(Scrollable).last);
    await tester.tap(find.text('New combined view'));
    await settle(tester);
    await tester.tap(find.widgetWithText(CheckboxListTile, 'Shared by Sam'));
    await settle(tester);
    await tester.scrollUntilVisible(find.text('Save'), 200, scrollable: find.byType(Scrollable).last);
    await tester.tap(find.text('Save'));
    await settle(tester);
    expect(bodies, hasLength(1));
    final ids = (bodies.single! as Map)['source_ids'] as List;
    expect(ids, contains(_own));
    expect(ids, isNot(contains(_sam)));
  });
}

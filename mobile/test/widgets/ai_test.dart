import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/api/transport.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

const _food = '1bc3c7f6-5723-5886-8cdf-3630f50cad66';

Map<String, Object?> _merchant(String key, {bool withheld = false, String? suggested}) => {
  'key': key,
  'name': key,
  'money_in': false,
  'bookings': 4,
  'transaction_id': 'tx-$key',
  'ai_withheld': withheld,
  'suggested_category_id': ?suggested,
};

Map<String, Object?> _workspace(FakeTransport api) =>
    ((api.fixtures['GET /api/v1/workspaces']! as Map)['workspaces'] as List).first as Map<String, Object?>;

Future<void> _open(WidgetTester tester, String tab, [String? row]) async {
  await tester.tap(find.text(tab).last);
  await settle(tester);
  if (row == null) return;
  await tester.scrollUntilVisible(find.text(row), 100, scrollable: find.byType(Scrollable).first);
  await Scrollable.ensureVisible(tester.element(find.text(row)), alignment: 0.5);
  await settle(tester);
  await tester.tap(find.text(row));
  await settle(tester);
}

void main() {
  testWidgets('a question is shown before it is sent, then answered', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    final sent = <bool>[];
    api.handler = (method, path, body) {
      if (!path.endsWith('/ask')) return null;
      final preview = (body! as Map)['preview'] == true;
      sent.add(preview);
      return FakeTransport.json({
        'sent': {'system': 'SYSTEM', 'message': 'MESSAGE', 'question': 'How much did PERSON_1 cost?'},
        if (!preview) 'understood': true,
        if (!preview)
          'answer': {
            'query': {
              'kind': 'spending',
              'period': 'last_month',
              'category': 'Groceries',
              'merchant': '',
              'group_by': '',
            },
            'totals': [
              {'currency': 'EUR', 'amount_minor': 12345, 'count': 2},
            ],
            'bookings': [
              {'id': 'x', 'date': '2026-11-03T12:00:00Z', 'name': 'REWE', 'amount_minor': -12345, 'currency': 'EUR'},
            ],
            'booking_count': 1,
          },
      });
    };
    await _open(tester, 'More', 'Ask Omerta');
    await tester.enterText(find.byType(TextField).last, 'How much did Kim cost?');
    await settle(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Ask'));
    await settle(tester);
    expect(sent, [true]);
    expect(find.text('How much did PERSON_1 cost?'), findsOneWidget);

    await tester.ensureVisible(find.text('Send this'));
    await tester.tap(find.text('Send this'));
    await settle(tester);
    expect(sent, [true, false]);
    expect(find.text('Understood as: Spending · last month · Groceries'), findsOneWidget);
    expect(find.text('€123.45'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('switched off functions disappear', (tester) async {
    final api = FakeTransport();
    _workspace(api)['ai_questions'] = 'off';
    await pumpOmerta(tester, locale: 'en', transport: api);
    await _open(tester, 'More');
    expect(find.text('Bank connections'), findsOneWidget);
    expect(find.text('Ask Omerta'), findsNothing);
  });

  testWidgets('merchants: the AI fills in, only a tap saves', (tester) async {
    final api = await pumpOmerta(tester, locale: 'en');
    Object? asked;
    final saved = <String>[];
    api.handler = (method, path, body) {
      if (path.endsWith('/merchants/uncategorized')) {
        return FakeTransport.json({
          'merchants': [_merchant('Corner Shop'), _merchant('Kim Doe', withheld: true)],
          'unnamed_bookings': 3,
        });
      }
      if (path.endsWith('/merchants/suggest-categories')) {
        asked = (body! as Map)['keys'];
        return FakeTransport.json({
          'suggestions': [
            {'key': 'Corner Shop', 'category_id': _food, 'category_name': 'Groceries'},
          ],
        });
      }
      if (method == 'PATCH') {
        saved.add(path.split('/').last);
        final list = (api.fixtures['GET /api/v1/workspaces/ws-demo/transactions']! as Map)['transactions'] as List;
        return FakeTransport.json(list.first);
      }
      return null;
    };
    await _open(tester, 'More', 'Merchants without a category');
    expect(find.textContaining('may be a person'), findsOneWidget);
    expect(asked, isNull);

    await tester.tap(find.text('AI suggestion for 1 merchant'));
    await settle(tester);
    expect(asked, ['Corner Shop']);
    expect(find.textContaining('please check'), findsOneWidget);
    expect(saved, isEmpty);

    await tester.tap(find.byTooltip('Apply: Corner Shop'));
    await settle(tester);
    expect(saved, ['tx-Corner%20Shop']);
    expect(find.text('Corner Shop'), findsNothing);
  });

  testWidgets('opening a booking sends nothing to the AI', (tester) async {
    final api = await pumpOmerta(tester, size: tablet, locale: 'en');
    await _open(tester, 'Transactions');
    expect(find.text('Save & next'), findsOneWidget);
    expect(api.calls.where((c) => c.contains('suggest-categor')), isEmpty);
    await tester.tap(find.widgetWithText(ActionChip, 'AI suggestion').first);
    await settle(tester);
    expect(api.calls.where((c) => c.endsWith('/suggest-category')), hasLength(1));
  });

  testWidgets('provider form asks before data leaves the own network', (tester) async {
    final api = FakeTransport();
    (api.fixtures['GET /api/v1/system/status']! as Map)
      ..['demo_mode'] = false
      ..['demo_sandbox'] = false;
    final bodies = <Map<Object?, Object?>>[];
    api.handler = (method, path, body) {
      if (method != 'PUT' || path != '/api/v1/admin/ai') return null;
      bodies.add(body! as Map);
      if (bodies.last['outside_confirmed'] != true) {
        return ApiResponse(409, FakeTransport.json({'error': 'outside'}).bytes, 'application/json');
      }
      return FakeTransport.json({
        ...(api.fixtures['GET /api/v1/admin/ai']! as Map),
        'source': 'settings',
        'model': 'qwen3.5:9b',
        'outside_confirmed': true,
      });
    };
    await pumpOmerta(tester, locale: 'en', transport: api);
    await _open(tester, 'More', 'AI & MCP');
    expect(find.text('AI functions in "Personal"'), findsOneWidget);
    await tester.tap(find.text('AI provider'));
    await settle(tester);

    Future<void> tapVisible(Finder f) async {
      await tester.ensureVisible(f);
      await settle(tester);
      await tester.tap(f);
      await settle(tester);
    }

    await tapVisible(find.text('Save'));
    expect(bodies.single.containsKey('api_key'), isFalse); // the stored key stays
    await tapVisible(find.textContaining('I trust this server'));
    await tapVisible(find.text('Save'));
    expect(bodies, hasLength(2));
    expect(find.text('Saved and active.'), findsOneWidget);
    expect(find.text('qwen3.5:9b'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

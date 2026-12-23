import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/api/transport.dart';
import 'package:omerta/features/dashboard/workspace_switcher.dart';
import 'package:omerta/features/transactions/transaction_detail.dart';
import 'package:omerta/ui/qr_view.dart';

import '../support/app_harness.dart';
import '../support/fake_transport.dart';

const _link = '/invite?url=https%3A%2F%2Fdemo.omerta.example&secret=s3cret';
const _info = {
  'kind': 'workspace',
  'invited_by': 'Sam',
  'workspace_name': 'Home',
  'role': 'editor',
  'expires_at': '2026-12-24T12:00:00Z',
};

/// The fixtures with another role in the main workspace.
FakeTransport _as(String role) {
  final t = FakeTransport();
  final list = (t.fixtures['GET /api/v1/workspaces']! as Map)['workspaces'] as List;
  (list.first as Map)['role'] = role;
  return t;
}

void _go(WidgetTester tester, String location) => GoRouter.of(tester.element(find.byType(Navigator).last)).go(location);

void main() {
  Future<void> open(WidgetTester tester, String tab) async {
    await tester.tap(find.text(tab).last);
    await settle(tester);
  }

  testWidgets('shared accounts are an entry of the switcher and never call what shares may not', (tester) async {
    final t = await pumpOmerta(tester, locale: 'en');
    await tester.tap(find.byType(WorkspaceButton));
    await settle(tester);
    t.calls.clear();
    await tester.tap(find.text('Shared by Sam'));
    await settle(tester);
    expect(find.text('DKB Tagesgeld'), findsWidgets);
    expect(find.byIcon(Icons.share_rounded), findsWidgets);
    for (final tab in ['Transactions', 'Contracts', 'Analytics', 'More', 'Overview']) {
      await open(tester, tab);
      expect(tester.takeException(), isNull, reason: 'tab $tab');
    }
    const allowed = [
      'persons', 'accounts', 'transactions', 'categories', 'contracts', //
      'analytics/spending', 'analytics/forecast', 'analytics/price-increases', 'analytics/cashflow',
      'analytics/net-worth',
    ];
    final paths = t.calls
        .where((c) => c.contains('/workspaces/share-sam/'))
        .map((c) => c.split('/workspaces/share-sam/').last)
        .toSet();
    expect(paths, isNotEmpty);
    expect(paths.difference(allowed.toSet()), isEmpty);
    expect(t.calls.where((c) => c.contains('/share-sam/') && !c.startsWith('GET ')), isEmpty);
  });

  testWidgets('a viewer sees no editing', (tester) async {
    await pumpOmerta(tester, locale: 'en', transport: _as('viewer'), workspaceId: 'ws-demo');
    expect(find.text('Connect account'), findsNothing);
    expect(find.textContaining('Consent expires'), findsNothing);
    await open(tester, 'Transactions');
    await tester.tap(find.text('MusicWave Audio').first);
    await settle(tester);
    expect(find.byType(TransactionDetailPane), findsOneWidget);
    expect(find.byType(ChoiceChip), findsNothing);
    expect(find.descendant(of: find.byType(TransactionDetailPane), matching: find.byType(TextField)), findsNothing);
    expect(find.text('Save'), findsNothing);
    await tester.tapAt(const Offset(20, 20));
    await settle(tester);
    await open(tester, 'Contracts');
    expect(find.byIcon(Icons.add_rounded), findsNothing);
    await open(tester, 'More');
    expect(find.text('Members & sharing'), findsOneWidget);
    expect(find.text('Bank connections'), findsNothing);
  });

  testWidgets('a note is saved with the booking', (tester) async {
    Object? patched;
    final t = FakeTransport();
    t.handler = (method, path, body) {
      if (method != 'PATCH') return null;
      patched = body;
      final list = (t.fixtures['GET /api/v1/workspaces/ws-demo/transactions']! as Map)['transactions'] as List;
      return FakeTransport.json(list.first);
    };
    await pumpOmerta(tester, locale: 'en', size: tablet, transport: t);
    await open(tester, 'Transactions');
    final note = find.descendant(of: find.byType(TransactionDetailPane), matching: find.byType(TextField));
    await tester.enterText(note, 'Family plan, split with Sam');
    await settle(tester);
    await tester.tap(find.text('Save & next'));
    await settle(tester);
    expect((patched! as Map)['note'], 'Family plan, split with Sam');
    expect((patched! as Map).containsKey('category_id'), isFalse);
  });

  testWidgets('an owner invites a member and gets the code', (tester) async {
    Object? sent;
    final t = FakeTransport();
    t.handler = (method, path, body) {
      if (method != 'POST' || !path.endsWith('/invites')) return null;
      sent = body;
      return FakeTransport.json({
        'invite': {
          'id': 'i1',
          'kind': 'workspace',
          'role': 'viewer',
          'created_at': '2026-12-18T09:30:00Z',
          'expires_at': '2026-12-25T09:30:00Z',
        },
        'secret': 's3cret',
        'path': '/invite#s3cret',
        'mail_sent': false,
      }, status: 201);
    };
    await pumpOmerta(tester, locale: 'en', transport: t);
    await open(tester, 'More');
    await tester.tap(find.text('Members & sharing'));
    await settle(tester);
    expect(find.text('Robin'), findsOneWidget);
    expect(find.text('Sam'), findsOneWidget);
    await tester.tap(find.byIcon(Icons.person_add_alt_1_rounded));
    await settle(tester);
    await tester.tap(find.text('Viewer').last);
    await settle(tester);
    final create = find.text('Create invite');
    await tester.scrollUntilVisible(create, 200, scrollable: find.byType(Scrollable).last);
    await tester.tap(create);
    await settle(tester);
    expect(sent, {'kind': 'workspace', 'role': 'viewer'});
    expect(find.byType(QrView), findsOneWidget);
  });

  testWidgets('a connected app joins with one tap', (tester) async {
    final t = FakeTransport();
    t.handler = (method, path, body) => switch (path) {
      '/api/v1/invites/lookup' => FakeTransport.json(_info),
      '/api/v1/invites/accept' => FakeTransport.json({
        'kind': 'workspace',
        'workspace_id': 'ws-demo',
        'registered': false,
      }),
      _ => null,
    };
    await pumpOmerta(tester, locale: 'en', transport: t, demo: false);
    _go(tester, _link);
    await settle(tester);
    expect(find.textContaining('Sam'), findsWidgets);
    expect(find.byType(TextFormField), findsNothing);
    await tester.tap(find.byType(FilledButton));
    await settle(tester);
    expect(t.calls, contains('POST /api/v1/invites/accept'));
    expect(find.byType(WorkspaceButton), findsOneWidget);
  });

  testWidgets('an invite of another server is refused before anything is sent', (tester) async {
    final t = await pumpOmerta(tester, locale: 'en', demo: false);
    _go(tester, '/invite?url=https%3A%2F%2Fother.example&secret=s3cret');
    await settle(tester);
    expect(t.calls.where((c) => c.contains('/invites/')), isEmpty);
    expect(find.textContaining('other.example'), findsOneWidget);
  });

  testWidgets('a new phone registers with the invite; mistakes stay on the page', (tester) async {
    Object? sent;
    final t = FakeTransport();
    t.handler = (method, path, body) {
      if (path == '/api/v1/invites/lookup') return FakeTransport.json(_info);
      if (path == '/api/v1/invites/pair') {
        sent = body;
        return FakeTransport.json({'error': 'taken'}, status: 409);
      }
      return null;
    };
    await pumpOmerta(tester, locale: 'en', transport: t, paired: false);
    _go(tester, _link);
    await settle(tester);
    final fields = find.byType(TextFormField);
    expect(fields, findsNWidgets(4));
    await tester.enterText(fields.at(0), 'Robin');
    await tester.enterText(fields.at(1), 'robin@example.org');
    await tester.enterText(fields.at(2), 'short');
    final submit = find.byType(FilledButton);
    await tester.ensureVisible(submit);
    await tester.tap(submit);
    await settle(tester);
    expect(sent, isNull, reason: 'the password is too short');
    await tester.enterText(fields.at(2), 'long enough password');
    await tester.ensureVisible(submit);
    await tester.tap(submit);
    await settle(tester);
    final body = sent! as Map;
    expect(
      [body['register'], body['email'], body['display_name'], body['secret']],
      [true, 'robin@example.org', 'Robin', 's3cret'],
    );
    expect(find.byType(TextFormField), findsNWidgets(4));
  });

  testWidgets('a used invite says so', (tester) async {
    final t = FakeTransport();
    t.handler = (method, path, body) =>
        path == '/api/v1/invites/lookup' ? throw ApiException(404, 'invite not found') : null;
    await pumpOmerta(tester, locale: 'en', transport: t, paired: false);
    _go(tester, _link);
    await settle(tester);
    expect(find.byIcon(Icons.link_off_rounded), findsOneWidget);
  });
}

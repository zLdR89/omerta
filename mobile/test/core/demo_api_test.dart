import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/client.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/core/demo_transport.dart';

/// The app on the landing page talks to [DemoApiTransport] through the generated client, so
/// its answers must decode there. Checking raw JSON is not enough: a missing required field
/// once left the published demo without bookings.
void main() {
  const ws = 'ws-demo';
  late OmertaApi api;
  setUp(() => api = OmertaApi(DemoApiTransport.fromJsonString(File('assets/demo/demo_api.json').readAsStringSync())));

  test('bookings load page by page in every workspace, share and view', () async {
    final first = await api.listTransactions(ws, limit: 50, offset: 0);
    final second = await api.listTransactions(ws, limit: 50, offset: 50);
    expect(first.transactions, hasLength(50));
    expect(second.transactions, hasLength(50));
    expect(
      first.transactions.map((t) => t.id).toSet().intersection(second.transactions.map((t) => t.id).toSet()),
      isEmpty,
    );
    final list = await api.listWorkspaces();
    for (final id in [...list.workspaces.map((w) => w.id), ...?list.shared?.map((s) => s.id)]) {
      expect((await api.listTransactions(id)).transactions, isNotEmpty, reason: id);
      expect((await api.listAccounts(id)).accounts, isNotEmpty, reason: id);
    }
    final view = (await api.listViews()).views.first;
    expect((await api.listViewTransactions(view.id)).transactions, isNotEmpty);
  });

  final actions = <String, Future<Object?> Function()>{
    'sync': () async => api.triggerSync(ws, (await api.listConnections(ws)).connections.first.id),
    'reorder': () async => api.reorderAccounts(
      ws,
      body: AccountOrderRequest(accountIds: (await api.listAccounts(ws)).accounts.reversed.map((a) => a.id).toList()),
    ),
    'categorize': () async => api.updateTransaction(
      ws,
      (await api.listTransactions(ws)).transactions.first.id,
      body: TransactionUpdateRequest(categoryId: (await api.listCategories(ws)).categories.first.id),
    ),
    'suggest one': () async => api.suggestCategory(ws, (await api.listTransactions(ws)).transactions.first.id),
    'suggest many': () async {
      final r = await api.suggestCategoriesBatch(ws);
      expect(r.suggestions, isNotEmpty);
      return r;
    },
    'AI settings': () => api.getAISettings(),
    'merchants without a category': () async {
      final open = (await api.listOpenMerchants(ws)).merchants;
      expect(open, isNotEmpty);
      final r = await api.suggestMerchantCategories(ws, body: SuggestMerchantCategoriesRequest(keys: [open.first.key]));
      expect(r.suggestions.single.key, open.first.key);
      await api.updateTransaction(
        ws,
        open.first.transactionId,
        body: TransactionUpdateRequest(categoryId: r.suggestions.single.categoryId),
      );
      expect((await api.listOpenMerchants(ws)).merchants, hasLength(open.length - 1));
      return r;
    },
    'questions': () async {
      Future<AskResponse> ask(String q, {bool preview = false}) => api.askOmerta(
        ws,
        body: AskRequest(question: q, preview: preview),
      );
      expect((await ask('Welche Abos habe ich?', preview: true)).answer, isNull);
      for (final q in [
        'What do I spend the most on this year?',
        'Wie viel habe ich letzten Monat für Lebensmittel ausgegeben?',
        'Welche Abos habe ich?',
        'How much money is in my accounts?',
      ]) {
        final a = (await ask(q)).answer!;
        expect(a.totals.single.amountMinor, greaterThan(0), reason: q);
      }
      return ask('How is the weather?').then((r) {
        expect(r.understood, isFalse);
        return r;
      });
    },
    'apply rules': () => api.applyRules(ws),
    'detect contracts': () => api.detectContracts(ws),
    'elevation challenge': () => api.createElevationChallenge(),
    'elevation': () => api.completeElevation(
      body: const CompleteElevationRequest(challenge: 'x', signature: 'x'),
    ),
  };
  for (final e in actions.entries) {
    test('answers "${e.key}"', () async => expect(await e.value(), isNotNull));
  }

  test('every merchant logo of the demo is bundled', () {
    final logos = File('assets/demo/logos.json').readAsStringSync();
    final used = RegExp(r'/api/v1/merchant-logos/[^"]+')
        .allMatches(File('assets/demo/demo_api.json').readAsStringSync());
    for (final path in used.map((m) => m.group(0)!).toSet()) {
      expect(logos, contains('"$path"'));
    }
  });
}

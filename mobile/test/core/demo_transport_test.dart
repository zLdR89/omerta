import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/core/demo_transport.dart';

void main() {
  DemoApiTransport makeTransport() =>
      DemoApiTransport.fromJsonString(File('test/fixtures/demo_api.json').readAsStringSync());

  test('serves fixtures, falls back for secondary workspaces, and filters transactions', () async {
    final t = makeTransport();
    final ws = await t.send('GET', '/api/v1/workspaces');
    expect(ws.status, 200);
    expect((ws.json as Map)['workspaces'], isNotEmpty);

    // Secondary workspace falls back cleanly to ws-demo fixtures instead of 404.
    final fallback = await t.send('GET', '/api/v1/workspaces/other-ws/accounts');
    expect(fallback.status, 200);
    expect((fallback.json as Map)['accounts'], isNotEmpty);

    // Flow filtering returns only income rows when flow=income.
    final income = await t.send('GET', '/api/v1/workspaces/ws-demo/transactions', query: {'flow': 'income'});
    final txs = ((income.json as Map)['transactions'] as List).cast<Map>();
    expect(txs, isNotEmpty);
    expect(txs.every((x) => (x['amount_minor'] as num) > 0), isTrue);
  });

  test('shared accounts show only the shared account and its bookings', () async {
    final t = makeTransport();
    final ws = (await t.send('GET', '/api/v1/workspaces')).json as Map;
    final share = (ws['shared'] as List).single as Map;
    final accounts = (await t.send('GET', '/api/v1/workspaces/${share['id']}/accounts')).json as Map;
    expect((accounts['accounts'] as List).map((a) => (a as Map)['id']), share['account_ids']);
    final txs = (await t.send('GET', '/api/v1/workspaces/${share['id']}/transactions')).json as Map;
    expect(
      (txs['transactions'] as List).every((x) => (share['account_ids'] as List).contains((x as Map)['account_id'])),
      isTrue,
    );
  });

  test('the combined view filters its bookings and nets a confirmed pair', () async {
    final t = makeTransport();
    final view = (((await t.send('GET', '/api/v1/views')).json as Map)['views'] as List).single as Map;
    final path = '/api/v1/views/${view['id']}';
    final sources = (view['sources'] as List).map((s) => (s as Map)['id']).toList();
    final page = (await t.send('GET', '$path/transactions', query: {'source_id': 'share-sam'})).json as Map;
    expect(page['total'], greaterThan(0));
    expect((page['transactions'] as List).every((x) => (x as Map)['source_id'] == 'share-sam'), isTrue);

    Future<Map> summary() async => (await t.send('GET', '$path/summary')).json as Map;
    num inflow(Map s) => (s['monthly'] as List).fold<num>(0, (n, m) => n + ((m as Map)['inflow_minor'] as num));
    final before = await summary();
    expect((before['by_source'] as List).map((s) => (s as Map)['source_id']), sources);
    final pair = (((await t.send('GET', '$path/transfers')).json as Map)['suggestions'] as List).single as Map;
    Map side(String key) => (pair[key] as Map)['transaction'] as Map;
    Future<void> decide(String decision) => t.send(
      'PUT',
      '$path/transfers',
      body: {'from_id': side('from')['id'], 'to_id': side('to')['id'], 'decision': decision},
    );
    await decide('confirmed');
    final after = await summary();
    expect((after['transfers'] as Map)['suggested'], 0);
    expect(inflow(before) - inflow(after), side('to')['amount_minor']);
    await decide('auto');
    expect(inflow(await summary()), inflow(before));
  });

  test('persists in-memory transaction & preference updates across calls', () async {
    final t = makeTransport();
    final first = await t.send('GET', '/api/v1/workspaces/ws-demo/transactions', query: {'limit': '1'});
    final tx = ((first.json as Map)['transactions'] as List).first as Map;
    final id = tx['id'] as String;

    final patched = await t.send(
      'PATCH',
      '/api/v1/workspaces/ws-demo/transactions/$id',
      body: {'is_internal_transfer': true},
    );
    expect((patched.json as Map)['is_internal_transfer'], isTrue);

    final after = await t.send('GET', '/api/v1/workspaces/ws-demo/transactions', query: {'limit': '1'});
    final updated = ((after.json as Map)['transactions'] as List).first as Map;
    expect(updated['is_internal_transfer'], isTrue);

    await t.send('PUT', '/api/v1/auth/me/preferences', body: {'analytics.period': 6});
    final prefs = await t.send('GET', '/api/v1/auth/me/preferences');
    expect((prefs.json as Map)['analytics.period'], 6);
  });
}

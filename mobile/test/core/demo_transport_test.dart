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

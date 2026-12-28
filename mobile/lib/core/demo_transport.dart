import 'dart:convert';
import 'dart:typed_data';

import '../api/transport.dart';

/// Deterministic, stateful in-memory API transport backed by synthetic demo fixtures
/// (`assets/demo/demo_api.json`). Used for the embedded interactive demo on the landing
/// page so visitors can explore and mutate state locally in browser RAM with zero
/// network requests, zero cookies, and zero backend cost.
class DemoApiTransport implements ApiTransport {
  DemoApiTransport(Map<String, Object?> rawFixtures)
    : _fixtures = _deepCopyMap(rawFixtures),
      _preferences = <String, Object?>{
        // Pre-seed watermark one day before fixture date so the newest 3 bookings show unread dots.
        'tx_seen.ws-demo': <String, Object?>{'before': '2026-12-17T23:59:59.000Z', 'ids': <String>[]},
      };

  factory DemoApiTransport.fromJsonString(String jsonText) {
    final decoded = jsonDecode(jsonText) as Map<String, dynamic>;
    return DemoApiTransport(decoded.cast<String, Object?>());
  }

  final Map<String, Object?> _fixtures;
  final Map<String, Object?> _preferences;

  static Map<String, Object?> _deepCopyMap(Map<String, Object?> src) =>
      (jsonDecode(jsonEncode(src)) as Map).cast<String, Object?>();

  static ApiResponse _json(Object? body, {int status = 200}) =>
      ApiResponse(status, Uint8List.fromList(utf8.encode(jsonEncode(body))), 'application/json');

  String _normalizeWorkspacePath(String path) {
    // Fixture routes are keyed under `ws-demo`; reuse them for any workspace id so
    // switching workspaces in the interactive demo never hits a 404.
    final m = RegExp(r'^(/api/v1/workspaces/)([^/]+)(/.*)$').firstMatch(path);
    if (m == null) return path;
    final exactKey = 'GET $path';
    if (_fixtures.containsKey(exactKey)) return path;
    return '${m.group(1)}ws-demo${m.group(3)}';
  }

  @override
  Future<ApiResponse> send(
    String method,
    String path, {
    Map<String, String?>? query,
    Object? body,
    Uint8List? bytes,
    String? contentType,
    bool expectText = false,
  }) async {
    final upper = method.toUpperCase();

    // Preferences (shared UI prefs & unread markers).
    if (path == '/api/v1/auth/me/preferences') {
      if (upper == 'GET') return _json(_preferences);
      if (upper == 'PUT' && body is Map) {
        _preferences
          ..clear()
          ..addAll(body.cast<String, Object?>());
        return _json(_preferences);
      }
    }

    // All-accounts endpoint (used on Settings -> Workspaces).
    if (upper == 'GET' && path == '/api/v1/accounts') {
      final raw = _fixtures['GET /api/v1/workspaces/ws-demo/accounts'];
      return _json(raw ?? <String, Object?>{'accounts': <Object?>[]});
    }

    // Elevation flow (always succeeds in embedded demo).
    if (upper == 'POST' && path == '/api/v1/devices/current/elevation/challenge') {
      return _json({'challenge': 'demo-challenge', 'message': 'demo', 'expires_at': '2026-12-18T10:30:00Z'});
    }
    if (upper == 'POST' && path == '/api/v1/devices/current/elevation') {
      return _json({'elevated_until': '2026-12-18T10:35:00Z'});
    }

    // Invites can be looked at but lead nowhere, as in the server's own demo.
    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/invites$').hasMatch(path) && body is Map) {
      return _json({
        'invite': {
          'id': 'demo-invite',
          'kind': body['kind'],
          'role': body['role'],
          'access': body['access'],
          'account_ids': body['account_ids'],
          'created_at': '2026-12-18T10:30:00Z',
          'expires_at': '2026-12-25T10:30:00Z',
        },
        'secret': 'demo-invite',
        'path': '/invite#demo-invite',
        'mail_sent': false,
      });
    }

    // Sync simulation.
    final sync = RegExp(r'^/api/v1/workspaces/[^/]+/connections/([^/]+)/sync$').firstMatch(path);
    if (upper == 'POST' && sync != null) {
      return _json({
        'id': 'demo-sync',
        'connection_id': sync.group(1),
        'started_at': '2026-12-18T09:30:00Z',
        'finished_at': '2026-12-18T09:30:01Z',
        'status': 'success',
        'transactions_added': 0,
        'transactions_updated': 0,
      });
    }

    // AI suggestions by merchant name; nothing leaves the browser.
    final suggest = RegExp(r'^/api/v1/workspaces/[^/]+/transactions/([^/]+)/suggest-category$').firstMatch(path);
    if (upper == 'POST' && suggest != null) {
      final tx = _demoTransactions.where((t) => t['id'] == suggest.group(1)).firstOrNull;
      if (tx == null) throw ApiException(404, 'transaction not found');
      return _json(_suggestion(tx));
    }
    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/transactions/suggest-categories$').hasMatch(path)) {
      final limit = body is Map ? (body['limit'] as int? ?? 20) : 20;
      return _json({
        'suggestions': [for (final t in _openBookings.take(limit)) _suggestion(t)],
      });
    }

    if (upper == 'GET' && RegExp(r'^/api/v1/workspaces/[^/]+/merchants/uncategorized$').hasMatch(path)) {
      return _json({'merchants': _openMerchants(), 'unnamed_bookings': 0});
    }
    if (upper == 'POST' &&
        RegExp(r'^/api/v1/workspaces/[^/]+/merchants/suggest-categories$').hasMatch(path) &&
        body is Map) {
      final keys = (body['keys'] as List).toSet();
      return _json({
        'suggestions': [
          for (final t in _openBookings)
            if (keys.remove(_merchantKey(t)))
              {
                'key': _merchantKey(t),
                for (final f in ['category_id', 'category_name']) f: _suggestion(t)[f],
              },
        ],
      });
    }
    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/ask$').hasMatch(path) && body is Map) {
      return _json(_answerQuestion(body['question'] as String, preview: body['preview'] == true));
    }

    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/rules/apply$').hasMatch(path)) {
      return _json({'transactions_updated': 0});
    }
    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/contracts/detect$').hasMatch(path)) {
      return _json({
        'detected': <Object?>[],
        'newly_saved': <Object?>[],
        'price_increases': <Object?>[],
        'transactions_linked': 0,
      });
    }

    // Mutate transaction (categorize, person, internal transfer).
    final txPatch = RegExp(r'^/api/v1/workspaces/[^/]+/transactions/([^/]+)$').firstMatch(path);
    if (upper == 'PATCH' && txPatch != null && body is Map) {
      final id = txPatch.group(1)!;
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/transactions', 'transactions');
      for (final item in list) {
        if (item['id'] == id) {
          final category = body['category_id'];
          if (category is String && category.isNotEmpty) {
            // Like the server's merchant memory: open bookings of the merchant follow.
            for (final t in _openBookings.where((t) => _merchantKey(t) == _merchantKey(item)).toList()) {
              t['category_id'] = category;
            }
          }
          for (final entry in body.entries) {
            if (entry.value != null) {
              item[entry.key.toString()] = entry.value == '' ? null : entry.value;
            }
          }
          return _json(item);
        }
      }
      throw ApiException(404, 'transaction not found');
    }

    // Mutate account (rename, group, person, hide).
    final accPatch = RegExp(r'^/api/v1/workspaces/[^/]+/accounts/([^/]+)$').firstMatch(path);
    if (upper == 'PATCH' && accPatch != null && body is Map) {
      final id = accPatch.group(1)!;
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/accounts', 'accounts');
      for (final item in list) {
        if (item['id'] == id) {
          for (final entry in body.entries) {
            if (entry.value != null) {
              item[entry.key.toString()] = entry.value == '' ? null : entry.value;
            }
          }
          return _json(item);
        }
      }
      throw ApiException(404, 'account not found');
    }

    // Move an account: the numbers are real, the embedded demo keeps the account where it is.
    final move = RegExp(r'^/api/v1/workspaces/[^/]+/accounts/([^/]+)/move(/preview)?$').firstMatch(path);
    if (upper == 'POST' && move != null) {
      final account = _fixtureList(
        'GET /api/v1/workspaces/ws-demo/accounts',
        'accounts',
      ).where((a) => a['id'] == move.group(1)).firstOrNull;
      if (account == null) throw ApiException(404, 'account not found');
      final result = _moveResult(account, dryRun: move.group(2) != null);
      return _json(move.group(2) != null ? result : {...account, 'move': result});
    }

    // Reorder accounts.
    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/accounts/order$').hasMatch(path) && body is Map) {
      final order = (body['account_ids'] as List?)?.whereType<String>().toList() ?? const <String>[];
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/accounts', 'accounts');
      final rank = <String, int>{for (var i = 0; i < order.length; i++) order[i]: i};
      list.sort((a, b) => (rank[a['id']] ?? 9999).compareTo(rank[b['id']] ?? 9999));
      for (var i = 0; i < list.length; i++) {
        list[i]['sort_order'] = i;
      }
      return _json({'accounts': list});
    }

    // Update contract status (pause, dismiss, resume).
    final contractMatch = RegExp(r'^/api/v1/workspaces/[^/]+/contracts/([^/]+)$').firstMatch(path);
    if ((upper == 'PUT' || upper == 'PATCH') && contractMatch != null && body is Map) {
      final id = contractMatch.group(1)!;
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/contracts', 'contracts');
      for (final item in list) {
        if (item['id'] == id) {
          for (final entry in body.entries) {
            if (entry.value != null && entry.value != '' && entry.value != 0) {
              item[entry.key.toString()] = entry.value;
            }
          }
          return _json(item);
        }
      }
      throw ApiException(404, 'contract not found');
    }

    if (upper == 'DELETE' && contractMatch != null) {
      final id = contractMatch.group(1)!;
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/contracts', 'contracts');
      list.removeWhere((item) => item['id'] == id);
      return _json({'status': 'deleted'});
    }

    // Filtered transaction listing.
    if (upper == 'GET' && RegExp(r'^/api/v1/workspaces/[^/]+/transactions$').hasMatch(path)) {
      return _handleTransactions(_normalizeWorkspacePath(path), query ?? const {});
    }

    // Filtered accounts by person_id.
    if (upper == 'GET' && RegExp(r'^/api/v1/workspaces/[^/]+/accounts$').hasMatch(path)) {
      final key = 'GET ${_normalizeWorkspacePath(path)}';
      final raw = _fixtures[key] as Map?;
      final all = _fixtureList(key, 'accounts');
      final personId = query?['person_id'];
      final filtered = personId == null || personId.isEmpty
          ? all
          : all.where((a) => a['person_id'] == personId).toList();
      return _json({...?raw, 'accounts': filtered});
    }

    // Combined view.
    if (path.startsWith('/api/v1/views')) return _handleViews(upper, path, query ?? const {}, body);

    // Generic fixture lookup with workspace fallback.
    final normalized = _normalizeWorkspacePath(path);
    final key = '$upper $normalized';
    if (_fixtures.containsKey(key)) {
      return _json(_fixtures[key]);
    }

    // Graceful no-op for other demo writes so interactive clicks don't crash.
    if (upper != 'GET') {
      return _json({'status': 'ok'});
    }
    throw ApiException(404, 'no demo fixture for $upper $path');
  }

  /// One view with fixed sources: name and start flag can be changed, transfers confirmed or
  /// rejected. Its totals are the server's; the embedded demo does not compute new ones.
  ApiResponse _handleViews(String method, String path, Map<String, String?> query, Object? body) {
    final views = _fixtureList('GET /api/v1/views', 'views');
    if (method == 'POST' || (method == 'PUT' && !path.endsWith('/transfers'))) {
      final view = views.first;
      if (body is Map) {
        view['name'] = body['name'] ?? '';
        view['start'] = body['start'] ?? false;
      }
      return _json(view);
    }
    if (method == 'DELETE') return _json({'status': 'deleted'});
    if (method == 'PUT' && body is Map) {
      _decideTransfer(path, body);
      return _json({'status': body['decision']});
    }
    final raw = _fixtures['GET $path'];
    if (raw is! Map) throw ApiException(404, 'view not found');
    if (!path.endsWith('/transactions')) return _json(raw);

    final search = (query['search'] ?? '').trim().toLowerCase();
    final source = query['source_id'] ?? '';
    final flow = query['flow'];
    final rows = _fixtureList('GET $path', 'transactions').where((x) {
      final t = x['transaction'] as Map;
      final amount = (t['amount_minor'] as num).toInt();
      return (source.isEmpty || x['source_id'] == source) &&
          (flow != 'income' || amount > 0) &&
          (flow != 'expenses' || amount < 0) &&
          '${t['counterparty_name'] ?? ''} ${t['remittance_info'] ?? ''}'.toLowerCase().contains(search);
    }).toList();
    final limit = int.tryParse(query['limit'] ?? '') ?? 100;
    final offset = (int.tryParse(query['offset'] ?? '') ?? 0).clamp(0, rows.length);
    return _json({
      'transactions': rows.sublist(offset, (offset + limit).clamp(0, rows.length)),
      'total': rows.length,
      'limit': limit,
      'offset': offset,
    });
  }

  /// Moves a pair between the lists and takes it out of, or back into, its months.
  void _decideTransfer(String path, Map<Object?, Object?> body) {
    final target = switch (body['decision']) {
      'confirmed' => 'matched',
      'rejected' => 'rejected',
      _ => 'suggestions',
    };
    String idOf(Object? side) => ((side! as Map)['transaction'] as Map)['id'] as String;
    for (final list in ['matched', 'suggestions', 'rejected']) {
      final pairs = _fixtureList('GET $path', list);
      final i = pairs.indexWhere((p) => idOf(p['from']) == body['from_id'] && idOf(p['to']) == body['to_id']);
      if (i < 0) continue;
      final pair = pairs.removeAt(i);
      target == 'matched' ? pair['reason'] = 'confirmed' : pair.remove('reason');
      ((_fixtures['GET $path']! as Map)[target] as List).insert(0, pair);
      final summary = _fixtures['GET ${path.replaceFirst('/transfers', '/summary')}']! as Map;
      summary['transfers'] = {
        for (final (key, of) in [('matched', 'matched'), ('suggested', 'suggestions')])
          key: _fixtureList('GET $path', of).length,
      };
      final sign = (target == 'matched' ? 1 : 0) - (list == 'matched' ? 1 : 0);
      for (final side in [pair['from']! as Map, pair['to']! as Map]) {
        final t = side['transaction'] as Map;
        final amount = (t['amount_minor'] as num).toInt() * sign;
        side['transfer'] = target == 'matched';
        for (final m in (summary['monthly'] as List).cast<Map<String, Object?>>()) {
          if (!(t['booking_date'] as String).startsWith(m['month']! as String)) continue;
          final field = (t['amount_minor'] as num) > 0 ? 'inflow_minor' : 'outflow_minor';
          m[field] = (m[field]! as int) - (field == 'inflow_minor' ? amount : -amount);
          m['net_minor'] = (m['net_minor']! as int) - amount;
        }
      }
      return;
    }
  }

  Map<String, Object?> _moveResult(Map<String, Object?> account, {required bool dryRun}) {
    final moving = _fixtureList(
      'GET /api/v1/workspaces/ws-demo/transactions',
      'transactions',
    ).where((t) => t['account_id'] == account['id']).toList();
    int count(String field) => moving.where((t) => t[field] != null).length;
    return {
      'dry_run': dryRun,
      'accounts': 1,
      'transactions': moving.length,
      'categorized': count('category_id'),
      'categories_matched': <String>[],
      'categories_created': <String>[],
      'contracts_cleared': count('contract_id'),
      'persons_cleared': count('person_id'),
      'account_persons_cleared': account['person_id'] == null ? 0 : 1,
      'transfers_reopened': moving.where((t) => t['is_internal_transfer'] == true).length * 2,
      'shares_ended': 0,
      'links_split': (account['linked_sources'] as List?)?.length ?? 0,
      'connection_moved': false,
    };
  }

  List<Map<String, Object?>> get _demoTransactions =>
      _fixtureList('GET /api/v1/workspaces/ws-demo/transactions', 'transactions');

  Iterable<Map<String, Object?>> get _openBookings => _demoTransactions.where(
    (t) => t['category_id'] == null && t['is_internal_transfer'] != true && t['duplicate_of'] == null,
  );

  static String _merchantKey(Map<String, Object?> t) => (t['counterparty_name'] as String? ?? '').toLowerCase();

  List<Map<String, Object?>> _openMerchants() {
    final byKey = <String, Map<String, Object?>>{};
    for (final t in _openBookings) {
      final m = byKey.putIfAbsent(
        _merchantKey(t),
        () => {
          'key': _merchantKey(t),
          'name': t['counterparty_name'],
          'money_in': (t['amount_minor'] as num) > 0,
          'bookings': 0,
          'transaction_id': t['id'],
          'ai_withheld': false,
        },
      );
      m['bookings'] = (m['bookings']! as int) + 1;
    }
    return byKey.values.toList()..sort((a, b) => (b['bookings']! as int).compareTo(a['bookings']! as int));
  }

  static String _firstMatch(String text, List<(String, String)> rules) =>
      rules.where((r) => RegExp(r.$1).hasMatch(text)).firstOrNull?.$2 ?? '';

  /// Stands in for model and server: a few words of the question decide, the sums are computed
  /// from the demo's bookings. Other questions are answered with "not understood".
  Map<String, Object?> _answerQuestion(String question, {required bool preview}) {
    final sent = {
      'system': 'Translate the question into one query. Answer with JSON only.',
      'message': jsonEncode({'current_month': '2026-12', 'question': question}),
      'question': question,
    };
    if (preview) return {'sent': sent};
    final q = question.toLowerCase();
    final kind = _firstMatch(q, [
      ('abo|vertr|subscription|contract', 'contracts'),
      ('konten|kontostand|accounts|balance', 'balance'),
      ('verdient|einnahmen|earn|income', 'income'),
      ('ausgegeben|ausgaben|gebe ich|spend|spent|expenses', 'spending'),
    ]);
    if (kind.isEmpty) return {'sent': sent, 'understood': false};
    final period = _firstMatch(q, [
      ('letzten monat|last month', 'last_month'),
      ('monat|month', 'this_month'),
      ('dieses jahr|this year', 'this_year'),
      ('', 'all'),
    ]);
    final category = _firstMatch(q, [('lebensmittel|groceries', 'Groceries'), ('restaurant|dining', 'Dining')]);
    final groupBy = kind == 'spending' && RegExp('wofür|what do i spend').hasMatch(q) ? 'category' : '';

    Map<String, Object?> line(int amount, int count, [String? label]) => {
      'label': ?label,
      'currency': 'EUR',
      'amount_minor': amount,
      'count': count,
    };
    int sum(Iterable<Map<String, Object?>> rows, String field) =>
        rows.fold(0, (total, r) => total + ((r[field] as num?)?.toInt() ?? 0));

    var rows = const <Map<String, Object?>>[];
    final List<Map<String, Object?>> totals;
    var groups = <Map<String, Object?>>[];
    if (kind == 'balance') {
      final accounts = _fixtureList(
        'GET /api/v1/workspaces/ws-demo/accounts',
        'accounts',
      ).where((a) => a['currency'] == 'EUR').toList();
      totals = [line(sum(accounts, 'balance_minor'), accounts.length)];
      groups = [for (final a in accounts) line((a['balance_minor'] as num).toInt(), 1, a['name'] as String?)];
    } else if (kind == 'contracts') {
      const months = {'monthly': 1, 'quarterly': 3, 'yearly': 12};
      final contracts = _fixtureList(
        'GET /api/v1/workspaces/ws-demo/contracts',
        'contracts',
      ).where((c) => c['status'] == 'active' && c['kind'] != 'income' && months.containsKey(c['interval']));
      groups = [
        for (final c in contracts)
          line((c['amount_minor'] as num).toInt().abs() ~/ months[c['interval']]!, 1, c['name'] as String?),
      ]..sort((a, b) => (b['amount_minor']! as int).compareTo(a['amount_minor']! as int));
      totals = [line(sum(groups, 'amount_minor'), groups.length)];
    } else {
      final start = switch (period) {
        'last_month' => '2026-11',
        'this_month' => '2026-12',
        'this_year' => '2026',
        _ => '',
      };
      final names = {
        for (final c in _fixtureList('GET /api/v1/workspaces/ws-demo/categories', 'categories')) c['id']: c['name'],
      };
      rows = _demoTransactions
          .where(
            (t) =>
                t['is_internal_transfer'] != true &&
                t['duplicate_of'] == null &&
                t['currency'] == 'EUR' &&
                ((t['amount_minor'] as num) > 0) == (kind == 'income') &&
                (t['booking_date'] as String).startsWith(start) &&
                (category.isEmpty || names[t['category_id']] == category),
          )
          .toList();
      totals = rows.isEmpty ? [] : [line(sum(rows, 'amount_minor').abs(), rows.length)];
      if (groupBy.isNotEmpty) {
        final byName = <Object?, List<Map<String, Object?>>>{};
        for (final t in rows) {
          byName.putIfAbsent(names[t['category_id']], () => []).add(t);
        }
        groups = [
          for (final e in byName.entries) line(sum(e.value, 'amount_minor').abs(), e.value.length, e.key as String?),
        ]..sort((a, b) => (b['amount_minor']! as int).compareTo(a['amount_minor']! as int));
      }
    }
    return {
      'sent': sent,
      'understood': true,
      'answer': {
        'query': {'kind': kind, 'period': period, 'category': category, 'merchant': '', 'group_by': groupBy},
        'totals': totals,
        'groups': groups,
        'bookings': [
          for (final t in rows.take(50))
            {
              'id': t['id'],
              'date': t['booking_date'],
              'name': t['counterparty_name'] ?? '',
              'amount_minor': t['amount_minor'],
              'currency': t['currency'],
            },
        ],
        'booking_count': rows.length,
      },
    };
  }

  /// Same idea as the server's demo classifier (`internal/demo/sandbox.go`).
  static final _demoCategories = <(RegExp, String)>[
    (RegExp('rewe|edeka|aldi|dm-drogerie|baeckerei|biomarkt'), 'Groceries'),
    (RegExp('shell|db |bahn|bike|ticket'), 'Transport'),
    (RegExp('cafe|espresso|bistro|trattoria|ramen|kino'), 'Dining'),
    (RegExp('apotheke|pharmacy|fitness'), 'Health'),
  ];

  Map<String, Object?> _suggestion(Map<String, Object?> tx) {
    final categories = _fixtureList('GET /api/v1/workspaces/ws-demo/categories', 'categories');
    final name = (tx['counterparty_name'] as String? ?? '').toLowerCase();
    final hit = _demoCategories.where((c) => name.contains(c.$1)).firstOrNull;
    final category = categories.firstWhere((c) => c['name'] == (hit?.$2 ?? 'Shopping'), orElse: () => categories.first);
    return {
      'transaction_id': tx['id'],
      'counterparty_name': tx['counterparty_name'] ?? '',
      'amount_minor': tx['amount_minor'],
      'currency': tx['currency'],
      'category_id': category['id'],
      'category_name': category['name'],
      'confidence': hit != null ? 95 : 88,
      'reason': 'Matched the merchant name',
    };
  }

  List<Map<String, Object?>> _fixtureList(String key, String field) {
    final container = _fixtures[key];
    if (container is! Map) return <Map<String, Object?>>[];
    final raw = container[field];
    if (raw is! List) return <Map<String, Object?>>[];
    return raw.cast<Map<String, Object?>>();
  }

  ApiResponse _handleTransactions(String path, Map<String, String?> query) {
    final all = _fixtureList('GET $path', 'transactions');
    final accounts = _fixtureList('GET /api/v1/workspaces/ws-demo/accounts', 'accounts');
    final accPerson = <String, Object?>{for (final a in accounts) a['id'] as String: a['person_id']};

    final search = (query['search'] ?? '').trim().toLowerCase();
    final accountId = query['account_id'];
    final categoryId = query['category_id'];
    final flow = query['flow'];
    final personId = query['person_id'];
    final excludeTransfers = query['exclude_transfers'] == 'true';
    final duplicates = query['duplicates'];
    final limit = int.tryParse(query['limit'] ?? '') ?? 50;
    final offset = int.tryParse(query['offset'] ?? '') ?? 0;

    final filtered = all.where((t) {
      if (duplicates == 'only') {
        if (t['duplicate_of'] == null && t['duplicate_state'] != 'suspect') return false;
      } else if (t['duplicate_of'] != null) {
        return false;
      }
      if (accountId != null && accountId.isNotEmpty && t['account_id'] != accountId) return false;
      if (categoryId == 'uncategorized') {
        if (t['category_id'] != null) return false;
      } else if (categoryId != null && categoryId.isNotEmpty && t['category_id'] != categoryId) {
        return false;
      }
      final amount = (t['amount_minor'] as num?)?.toInt() ?? 0;
      if (flow == 'income' && amount <= 0) return false;
      if (flow == 'expenses' && amount >= 0) return false;
      if (excludeTransfers && t['is_internal_transfer'] == true) return false;
      if (personId != null && personId.isNotEmpty) {
        final effective = t['person_id'] ?? accPerson[t['account_id']];
        if (effective != personId) return false;
      }
      if (search.isNotEmpty) {
        final cp = (t['counterparty_name'] as String? ?? '').toLowerCase();
        final rem = (t['remittance_info'] as String? ?? '').toLowerCase();
        if (!cp.contains(search) && !rem.contains(search)) return false;
      }
      return true;
    }).toList();

    final start = offset.clamp(0, filtered.length);
    final end = (start + limit).clamp(0, filtered.length);
    return _json({
      'transactions': filtered.sublist(start, end),
      'total': filtered.length,
      'limit': limit,
      'offset': offset,
    });
  }
}

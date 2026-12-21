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
    if (upper == 'POST' && path == '/api/v1/devices/elevate/challenge') {
      return _json({'challenge': 'demo-challenge', 'expires_at': '2026-12-18T10:30:00Z'});
    }
    if (upper == 'POST' && path == '/api/v1/devices/elevate/verify') {
      return _json({'elevated_until': '2026-12-18T10:35:00Z'});
    }

    // Sync simulation.
    if (upper == 'POST' && RegExp(r'^/api/v1/workspaces/[^/]+/connections/[^/]+/sync$').hasMatch(path)) {
      return _json({'status': 'ok', 'transactions_added': 0, 'transactions_updated': 0});
    }

    // Mutate transaction (categorize, person, internal transfer).
    final txPatch = RegExp(r'^/api/v1/workspaces/[^/]+/transactions/([^/]+)$').firstMatch(path);
    if (upper == 'PATCH' && txPatch != null && body is Map) {
      final id = txPatch.group(1)!;
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/transactions', 'transactions');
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

    // Reorder accounts.
    if (upper == 'PUT' && RegExp(r'^/api/v1/workspaces/[^/]+/accounts/order$').hasMatch(path) && body is Map) {
      final order = (body['account_ids'] as List?)?.whereType<String>().toList() ?? const <String>[];
      final list = _fixtureList('GET /api/v1/workspaces/ws-demo/accounts', 'accounts');
      final rank = <String, int>{for (var i = 0; i < order.length; i++) order[i]: i};
      list.sort((a, b) => (rank[a['id']] ?? 9999).compareTo(rank[b['id']] ?? 9999));
      for (var i = 0; i < list.length; i++) {
        list[i]['sort_order'] = i;
      }
      return _json({'status': 'ok'});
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
      return _handleTransactions(query ?? const {});
    }

    // Filtered accounts by person_id.
    if (upper == 'GET' && RegExp(r'^/api/v1/workspaces/[^/]+/accounts$').hasMatch(path)) {
      final raw = _fixtures['GET /api/v1/workspaces/ws-demo/accounts'] as Map?;
      final all = _fixtureList('GET /api/v1/workspaces/ws-demo/accounts', 'accounts');
      final personId = query?['person_id'];
      final filtered = personId == null || personId.isEmpty
          ? all
          : all.where((a) => a['person_id'] == personId).toList();
      return _json({...?raw, 'accounts': filtered});
    }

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

  List<Map<String, Object?>> _fixtureList(String key, String field) {
    final container = _fixtures[key];
    if (container is! Map) return <Map<String, Object?>>[];
    final raw = container[field];
    if (raw is! List) return <Map<String, Object?>>[];
    return raw.cast<Map<String, Object?>>();
  }

  ApiResponse _handleTransactions(Map<String, String?> query) {
    final all = _fixtureList('GET /api/v1/workspaces/ws-demo/transactions', 'transactions');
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
    return _json({'transactions': filtered.sublist(start, end), 'total': filtered.length});
  }
}

import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'api.dart';
import 'preferences.dart';
import 'session.dart';

/// Per-user UI preferences shared with the web UI (person filter, analysis period,
/// dismissed alerts, dashboard layout). Cached on the device for an instant start and,
/// for real servers, synced with `/api/v1/auth/me/preferences`. The shared demo account
/// keeps them on this device only.
final userPrefsProvider = NotifierProvider<UserPrefsController, Map<String, Object?>>(UserPrefsController.new);

class UserPrefsController extends Notifier<Map<String, Object?>> {
  static const _cacheKey = 'user_prefs';
  Timer? _push;

  @override
  Map<String, Object?> build() {
    final session = ref.watch(sessionProvider);
    ref.onDispose(() => _push?.cancel());
    final cached = _readCache();
    if (session != null && !session.demo) Future.microtask(_pull);
    return cached;
  }

  Map<String, Object?> _readCache() {
    final raw = ref.read(sharedPreferencesProvider).getString(_cacheKey);
    if (raw == null) return const {};
    try {
      final v = jsonDecode(raw);
      return v is Map<String, dynamic> ? Map<String, Object?>.from(v) : const {};
    } catch (_) {
      return const {};
    }
  }

  bool get _remote {
    final s = ref.read(sessionProvider);
    return s != null && !s.demo;
  }

  Future<void> _pull() async {
    final api = ref.read(apiProvider);
    if (api == null) return;
    try {
      final server = await api.getPreferences();
      final merged = {...state, ...server};
      final missing = state.keys.any((k) => !server.containsKey(k));
      state = merged;
      await _writeCache();
      if (missing) _schedulePush();
    } catch (_) {
      // Offline or older server: keep the cached values.
    }
  }

  Future<void> _writeCache() => ref.read(sharedPreferencesProvider).setString(_cacheKey, jsonEncode(state));

  void _schedulePush() {
    if (!_remote) return;
    _push?.cancel();
    _push = Timer(const Duration(milliseconds: 500), () async {
      final api = ref.read(apiProvider);
      if (api == null) return;
      try {
        await api.putPreferences(body: Map<String, dynamic>.from(state));
      } catch (_) {
        // Next change retries.
      }
    });
  }

  Future<void> set(String key, Object? value) async {
    state = {...state, key: value};
    await _writeCache();
    _schedulePush();
  }
}

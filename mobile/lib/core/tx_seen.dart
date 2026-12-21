import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/models.dart';
import '../data/providers.dart';
import 'clock.dart';
import 'user_prefs.dart';

/// Per-workspace read state stored in `user_preferences` under `tx_seen.<workspaceId>`.
///
/// Format: `{"before": "<ISO-8601 UTC>", "ids": ["<txId>", ...]}`.
/// Transactions with `createdAt > before` and `id` not in `ids` are considered unread.
class TxSeenState {
  const TxSeenState({required this.before, this.ids = const {}});

  final DateTime before;
  final Set<String> ids;

  bool isUnread(Transaction tx) => tx.createdAt.toUtc().isAfter(before) && !ids.contains(tx.id);

  Map<String, Object?> toJson() => {'before': before.toUtc().toIso8601String(), 'ids': ids.toList()..sort()};

  static TxSeenState? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final b = raw['before'];
    if (b is! String || b.isEmpty) return null;
    final parsed = DateTime.tryParse(b);
    if (parsed == null) return null;
    final rawIds = raw['ids'];
    final ids = rawIds is List ? rawIds.whereType<String>().toSet() : <String>{};
    return TxSeenState(before: parsed.toUtc(), ids: ids);
  }
}

String txSeenPrefKey(String workspaceId) => 'tx_seen.$workspaceId';

/// Current read watermark for the active workspace (null until initialised).
final txSeenProvider = Provider<TxSeenState?>((ref) {
  final ws = ref.watch(activeWorkspaceProvider.select((w) => w?.id));
  if (ws == null) return null;
  final raw = ref.watch(userPrefsProvider.select((p) => p[txSeenPrefKey(ws)]));
  return TxSeenState.tryParse(raw);
});

/// Number of unread transactions in the currently loaded page(s) of the active workspace.
final unreadTxCountProvider = Provider<int>((ref) {
  final seen = ref.watch(txSeenProvider);
  if (seen == null) return 0;
  final first = ref.watch(transactionsProvider).value ?? const <Transaction>[];
  final more = ref.watch(txMoreProvider).items;
  final recent = ref.watch(recentTransactionsProvider).value ?? const <Transaction>[];
  final byId = <String, Transaction>{
    for (final t in recent) t.id: t,
    for (final t in first) t.id: t,
    for (final t in more) t.id: t,
  };
  return byId.values.where(seen.isUnread).length;
});

/// Controller helpers to initialise, mark single, or mark all transactions read.
class TxSeenActions {
  static const _maxIds = 200;

  /// Seeds the initial watermark once so historical transactions do not appear unread on upgrade.
  static Future<void> ensureInitialized(WidgetRef ref, List<Transaction> loaded) async {
    final ws = ref.read(activeWorkspaceProvider)?.id;
    if (ws == null) return;
    final key = txSeenPrefKey(ws);
    if (TxSeenState.tryParse(ref.read(userPrefsProvider)[key]) != null) return;
    final newest = _newestTimestamp(loaded);
    await ref.read(userPrefsProvider.notifier).set(key, TxSeenState(before: newest).toJson());
  }

  static Future<void> markRead(WidgetRef ref, Transaction tx) async {
    final ws = ref.read(activeWorkspaceProvider)?.id;
    if (ws == null) return;
    final key = txSeenPrefKey(ws);
    final current = TxSeenState.tryParse(ref.read(userPrefsProvider)[key]);
    if (current == null || !current.isUnread(tx)) return;
    final nextIds = {...current.ids, tx.id};
    if (nextIds.length > _maxIds) {
      // Advance watermark to the oldest still-kept read timestamp? Simply cap by keeping newest.
      final trimmed = nextIds.skip(nextIds.length - _maxIds).toSet();
      await ref.read(userPrefsProvider.notifier).set(key, TxSeenState(before: current.before, ids: trimmed).toJson());
      return;
    }
    await ref.read(userPrefsProvider.notifier).set(key, TxSeenState(before: current.before, ids: nextIds).toJson());
  }

  static Future<void> markAllRead(WidgetRef ref, List<Transaction> loaded) async {
    final ws = ref.read(activeWorkspaceProvider)?.id;
    if (ws == null) return;
    final key = txSeenPrefKey(ws);
    final newest = _newestTimestamp(loaded);
    await ref.read(userPrefsProvider.notifier).set(key, TxSeenState(before: newest).toJson());
  }

  static DateTime _newestTimestamp(List<Transaction> loaded) {
    var newest = AppClock.now().toUtc();
    for (final t in loaded) {
      final ts = t.createdAt.toUtc();
      if (ts.isAfter(newest)) newest = ts;
    }
    return newest;
  }
}

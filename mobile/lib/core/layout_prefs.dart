import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../data/account_view.dart';
import 'preferences.dart';
import 'user_prefs.dart';

/// Layout choices that stay on this device: how accounts are grouped and which
/// sections and groups are collapsed. Never data, never secrets.
/// Overview sections in their default order.
const dashSections = ['notices', 'free', 'kpis', 'budgets', 'accounts', 'upcoming', 'recent'];

/// Repairs a stored section order: drops unknown ids, appends sections added since.
List<String> normaliseDashOrder(List<String>? stored) {
  final out = <String>[];
  for (final id in stored ?? const <String>[]) {
    if (dashSections.contains(id) && !out.contains(id)) out.add(id);
  }
  for (final id in dashSections) {
    if (!out.contains(id)) out.add(id);
  }
  return out;
}

class LayoutPrefs {
  const LayoutPrefs({
    this.accountGrouping = AccountGrouping.purpose,
    this.collapsed = const {'accounts:__more'},
    this.dashOrder = dashSections,
    this.dashHidden = const {},
  });

  final AccountGrouping accountGrouping;

  /// Overview section order and hidden sections.
  final List<String> dashOrder;
  final Set<String> dashHidden;

  /// Collapsed section and group keys, e.g. `accounts:bank:ing` or `dashboard:budgets`.
  final Set<String> collapsed;

  bool isCollapsed(String key) => collapsed.contains(key);

  LayoutPrefs copyWith({
    AccountGrouping? accountGrouping,
    Set<String>? collapsed,
    List<String>? dashOrder,
    Set<String>? dashHidden,
  }) => LayoutPrefs(
    accountGrouping: accountGrouping ?? this.accountGrouping,
    collapsed: collapsed ?? this.collapsed,
    dashOrder: dashOrder ?? this.dashOrder,
    dashHidden: dashHidden ?? this.dashHidden,
  );
}

class LayoutPrefsController extends Notifier<LayoutPrefs> {
  static const _groupingKey = 'ui.accounts.groupBy';
  static const _collapsedKey = 'ui.collapsed';
  static const _orderKey = 'ui.dashboard.order';
  static const _hiddenKey = 'ui.dashboard.hidden';

  /// Keys shared with the web UI (per-user preferences): account grouping and folded
  /// account groups (web keys have no `accounts:` prefix).
  static const _sharedGrouping = 'accounts.groupBy';
  static const _sharedCollapsed = 'accounts.collapsed';

  @override
  LayoutPrefs build() {
    final p = ref.read(sharedPreferencesProvider);
    final shared = ref.watch(userPrefsProvider.select((u) => (u[_sharedGrouping], u[_sharedCollapsed])));
    final groupName = shared.$1 is String ? shared.$1 as String : p.getString(_groupingKey);
    final grouping = AccountGrouping.values.where((g) => g.name == groupName).firstOrNull;
    var collapsed = p.getStringList(_collapsedKey)?.toSet();
    if (shared.$2 is List) {
      collapsed = {
        ...?collapsed?.where((k) => !k.startsWith('accounts:')),
        for (final k in (shared.$2 as List).whereType<String>()) 'accounts:$k',
      };
    }
    return LayoutPrefs(
      accountGrouping: grouping ?? AccountGrouping.purpose,
      collapsed: collapsed ?? const {'accounts:__more'},
      dashOrder: normaliseDashOrder(p.getStringList(_orderKey)),
      dashHidden: (p.getStringList(_hiddenKey) ?? const []).where(dashSections.contains).toSet(),
    );
  }

  Future<void> setGrouping(AccountGrouping g) async {
    state = state.copyWith(accountGrouping: g);
    await ref.read(sharedPreferencesProvider).setString(_groupingKey, g.name);
    await ref.read(userPrefsProvider.notifier).set(_sharedGrouping, g.name);
  }

  Future<void> toggle(String key) async {
    final next = {...state.collapsed};
    if (!next.remove(key)) next.add(key);
    state = state.copyWith(collapsed: next);
    await ref.read(sharedPreferencesProvider).setStringList(_collapsedKey, next.toList()..sort());
    if (key.startsWith('accounts:')) {
      await ref.read(userPrefsProvider.notifier).set(_sharedCollapsed, [
        for (final k in next)
          if (k.startsWith('accounts:')) k.substring('accounts:'.length),
      ]);
    }
  }

  Future<void> setDashboard(List<String> order, Set<String> hidden) async {
    state = state.copyWith(dashOrder: normaliseDashOrder(order), dashHidden: hidden);
    final p = ref.read(sharedPreferencesProvider);
    await p.setStringList(_orderKey, state.dashOrder);
    await p.setStringList(_hiddenKey, state.dashHidden.toList()..sort());
  }

  Future<void> resetDashboard() => setDashboard(dashSections, const {});
}

final layoutPrefsProvider = NotifierProvider<LayoutPrefsController, LayoutPrefs>(LayoutPrefsController.new);

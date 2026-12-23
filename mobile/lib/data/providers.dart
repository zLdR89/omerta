import 'dart:ui' show Locale;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show ProviderOrFamily;

import 'category_names.dart';

import '../core/clock.dart';

import '../api/generated/models.dart';
import '../core/api.dart';
import '../core/format.dart';
import '../core/preferences.dart';
import '../core/session.dart';
import '../core/user_prefs.dart';
import '../l10n/generated/app_localizations.dart';
import 'access.dart';
import 'views.dart';

// ------------------------------------------------------------- identity --

final meProvider = FutureProvider<Principal>((ref) => ref.api.getMe());
final systemStatusProvider = FutureProvider<SystemStatus>((ref) => ref.api.getSystemStatus());

// ----------------------------------------------------------- workspaces --

/// The user's workspaces and the accounts others share with them.
final workspaceListProvider = FutureProvider<WorkspaceList>((ref) => ref.api.listWorkspaces());

/// Workspaces the user is a member of.
final workspacesProvider = FutureProvider<List<Workspace>>(
  (ref) async => (await ref.watch(workspaceListProvider.future)).workspaces,
);

final sharedEntriesProvider = Provider<List<SharedEntry>>(
  (ref) => ref.watch(workspaceListProvider).value?.shared ?? const <SharedEntry>[],
);

/// Shared accounts as entries of the switcher: read like a workspace, named after who shares.
final sharedWorkspacesProvider = Provider<List<Workspace>>((ref) {
  final l = lookupAppLocalizations(Locale(ref.watch(appLanguageProvider)));
  return [
    for (final s in ref.watch(sharedEntriesProvider))
      Workspace(
        id: s.id,
        name: l.sharedBy(s.sharedBy),
        kind: 'personal',
        defaultCurrency: s.defaultCurrency,
        createdAt: DateTime.fromMillisecondsSinceEpoch(0),
        role: 'viewer',
      ),
  ];
});

/// Active workspace: the stored choice if still accessible, else the first the user owns.
final activeWorkspaceProvider = Provider<Workspace?>((ref) {
  final own = ref.watch(workspacesProvider).value;
  if (own == null) return null;
  final list = [...own, ...ref.watch(sharedWorkspacesProvider)];
  final chosen = ref.watch(preferencesProvider.select((p) => p.workspaceId));
  return list.where((w) => w.id == chosen).firstOrNull ??
      list.where((w) => (w.role ?? 'owner') == 'owner').firstOrNull ??
      list.firstOrNull;
});

/// What may be changed in the active workspace.
final accessProvider = Provider<Access>((ref) {
  final ws = ref.watch(activeWorkspaceProvider);
  final share = ref.watch(sharedEntriesProvider).where((s) => s.id == ws?.id).firstOrNull;
  return Access.of(ws, share);
});

bool _shared(Ref ref) => ref.watch(accessProvider.select((a) => a.isShare));

String _ws(Ref ref) {
  final ws = ref.watch(activeWorkspaceProvider);
  if (ws == null) throw StateError('no workspace');
  return ws.id;
}

String currencyOf(Ref ref) => ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';

final personsProvider = FutureProvider<List<Person>>((ref) async => (await ref.api.listPersons(_ws(ref))).persons);

// ------------------------------------------------------ accounts & money --

final accountsProvider = FutureProvider<List<Account>>((ref) async => (await ref.api.listAccounts(_ws(ref))).accounts);

final categoriesProvider = FutureProvider<List<Category>>(
  (ref) async => (await ref.api.listCategories(_ws(ref))).categories,
);

final categoryNamesProvider = Provider<Map<String, String>>((ref) {
  final cats = ref.watch(categoriesProvider).value ?? const [];
  final lang = ref.watch(appLanguageProvider);
  return {for (final c in cats) c.id: categoryName(c, lang)};
});

/// Transaction list filter (search, direction, uncategorized, account).
class TxFilter {
  const TxFilter({
    this.search = '',
    this.kind = TxKind.all,
    this.accountId,
    this.categoryId,
    this.onlyDuplicates = false,
  });
  final String search;
  final TxKind kind;
  final String? accountId;
  final String? categoryId;

  /// Shows only hidden duplicates and open suspects (bookings another source holds too).
  final bool onlyDuplicates;

  TxFilter copyWith({
    String? search,
    TxKind? kind,
    String? Function()? accountId,
    String? Function()? categoryId,
    bool? onlyDuplicates,
  }) => TxFilter(
    search: search ?? this.search,
    kind: kind ?? this.kind,
    accountId: accountId != null ? accountId() : this.accountId,
    categoryId: categoryId != null ? categoryId() : this.categoryId,
    onlyDuplicates: onlyDuplicates ?? this.onlyDuplicates,
  );

  @override
  bool operator ==(Object other) =>
      other is TxFilter &&
      other.search == search &&
      other.kind == kind &&
      other.accountId == accountId &&
      other.categoryId == categoryId &&
      other.onlyDuplicates == onlyDuplicates;

  @override
  int get hashCode => Object.hash(search, kind, accountId, categoryId, onlyDuplicates);
}

enum TxKind { all, expenses, income, uncategorized }

final txFilterProvider = NotifierProvider<TxFilterController, TxFilter>(TxFilterController.new);

class TxFilterController extends Notifier<TxFilter> {
  @override
  TxFilter build() {
    ref.watch(activeWorkspaceProvider.select((w) => w?.id));
    return const TxFilter();
  }

  void set(TxFilter f) => state = f;
}

const txPageSize = 50;

bool _matchesKind(Transaction t, TxKind kind) => switch (kind) {
  TxKind.all => true,
  TxKind.expenses => t.amountMinor < 0,
  TxKind.income => t.amountMinor > 0,
  TxKind.uncategorized => t.categoryId == null && !t.isInternalTransfer,
};

Future<List<Transaction>> _txPage(Ref ref, TxFilter f, int offset) async {
  final r = await ref.api.listTransactions(
    _ws(ref),
    search: f.search.isEmpty ? null : f.search,
    accountId: f.accountId,
    // Quick filters run on the server so paging stays complete (client check below too).
    categoryId: f.kind == TxKind.uncategorized ? 'uncategorized' : f.categoryId,
    excludeTransfers: f.kind == TxKind.uncategorized ? true : null,
    flow: switch (f.kind) {
      TxKind.income => 'income',
      TxKind.expenses => 'expenses',
      _ => null,
    },
    personId: ref.read(personFilterProvider),
    duplicates: f.onlyDuplicates ? 'only' : null,
    limit: txPageSize,
    offset: offset,
  );
  return r.transactions;
}

/// First page of transactions for the current filter (server search, client-side kind filter).
/// Older pages are appended by [txMoreProvider] while scrolling.
final transactionsProvider = FutureProvider<List<Transaction>>((ref) async {
  final f = ref.watch(txFilterProvider);
  ref.watch(personFilterProvider);
  final page = await _txPage(ref, f, 0);
  ref.read(txMoreProvider.notifier).reset(done: page.length < txPageSize);
  return page.where((t) => _matchesKind(t, f.kind)).toList();
});

class TxMoreState {
  const TxMoreState({this.items = const [], this.loading = false, this.done = false, this.fetched = 0});
  final List<Transaction> items;
  final bool loading;
  final bool done;

  /// Server rows fetched beyond the first page (before the kind filter).
  final int fetched;
}

/// Older transactions appended while scrolling (infinite list).
final txMoreProvider = NotifierProvider<TxMore, TxMoreState>(TxMore.new);

class TxMore extends Notifier<TxMoreState> {
  @override
  TxMoreState build() {
    ref.watch(txFilterProvider);
    ref.watch(personFilterProvider);
    ref.watch(activeWorkspaceProvider.select((w) => w?.id));
    return const TxMoreState();
  }

  void reset({required bool done}) => state = TxMoreState(done: done);

  Future<void> loadMore() async {
    if (state.loading || state.done) return;
    final f = ref.read(txFilterProvider);
    state = TxMoreState(items: state.items, loading: true, fetched: state.fetched);
    try {
      final page = await _txPage(ref, f, txPageSize + state.fetched);
      state = TxMoreState(
        items: [...state.items, ...page.where((t) => _matchesKind(t, f.kind))],
        done: page.length < txPageSize,
        fetched: state.fetched + page.length,
      );
    } catch (_) {
      state = TxMoreState(items: state.items, fetched: state.fetched);
    }
  }
}

/// Uncategorized count shown on the AI banner.
final uncategorizedProvider = FutureProvider<List<Transaction>>((ref) async {
  final r = await ref.api.listTransactions(_ws(ref), limit: 500, excludeTransfers: true);
  return r.transactions.where((t) => t.categoryId == null).toList();
});

// ------------------------------------------------------------ analytics --

/// Dashboard horizon: 7 days, end of month, 30 days.
enum Horizon { week, monthEnd, days30 }

final horizonProvider = NotifierProvider<HorizonController, Horizon>(HorizonController.new);

class HorizonController extends Notifier<Horizon> {
  @override
  Horizon build() => Horizon.monthEnd;
  void set(Horizon h) => state = h;
}

int horizonDays(Horizon h, DateTime now) => switch (h) {
  Horizon.week => 7,
  Horizon.days30 => 30,
  Horizon.monthEnd => DateTime(now.year, now.month + 1, 0).day - now.day + 1,
};

final forecastProvider = FutureProvider<CashflowForecast?>((ref) async {
  final days = horizonDays(ref.watch(horizonProvider), AppClock.now());
  final r = await ref.api.getCashflowForecast(_ws(ref), horizonDays: days, personId: ref.watch(personFilterProvider));
  final cur = currencyOf(ref);
  if (r.forecasts.isEmpty) return null;
  return r.forecasts.firstWhere((f) => f.currency == cur, orElse: () => r.forecasts.first);
});

/// Months of history fetched for the analysis; the period steps back inside it (same as web).
const analyticsHistoryMonths = 24;

final cashflowProvider = FutureProvider<GetCashflowAnalyticsResponse>(
  (ref) =>
      ref.api.getCashflowAnalytics(_ws(ref), months: analyticsHistoryMonths, personId: ref.watch(personFilterProvider)),
);

/// Per-person figures for exactly one period (`from`/`to` as YYYY-MM-DD), everyone included.
final periodPersonsProvider = FutureProvider.family<List<PersonCashflow>, (String, String)>(
  (ref, range) async => (await ref.api.getCashflowAnalytics(_ws(ref), from: range.$1, to: range.$2)).byPerson,
);

final spendingProvider = FutureProvider<List<SpendingSummary>>(
  (ref) async => (await ref.api.getSpendingSummary(_ws(ref), personId: ref.watch(personFilterProvider))).summaries,
);

final priceIncreasesProvider = FutureProvider<List<PriceIncreaseAlert>>(
  (ref) async => (await ref.api.listPriceIncreases(_ws(ref), personId: ref.watch(personFilterProvider))).alerts,
);

/// How many months beyond the running one the booking list forecasts (0–11).
final txForecastMonthsProvider = NotifierProvider<TxForecastMonths, int>(TxForecastMonths.new);

class TxForecastMonths extends Notifier<int> {
  @override
  int build() {
    ref.watch(activeWorkspaceProvider.select((w) => w?.id));
    return 0;
  }

  void more() => state = state >= 11 ? 11 : state + 1;
}

/// Forecast for the booking list: from today to the end of the month `txForecastMonthsProvider` ahead.
final txForecastProvider = FutureProvider<CashflowForecast?>((ref) async {
  final now = AppClock.now();
  final ahead = ref.watch(txForecastMonthsProvider);
  final end = DateTime(now.year, now.month + 1 + ahead, 0);
  final days = end.difference(DateTime(now.year, now.month, now.day)).inDays + 1;
  final r = await ref.api.getCashflowForecast(_ws(ref), horizonDays: days, personId: ref.watch(personFilterProvider));
  final cur = currencyOf(ref);
  if (r.forecasts.isEmpty) return null;
  return r.forecasts.firstWhere((f) => f.currency == cur, orElse: () => r.forecasts.first);
});

final budgetMonthProvider = NotifierProvider<BudgetMonthController, DateTime>(BudgetMonthController.new);

class BudgetMonthController extends Notifier<DateTime> {
  @override
  DateTime build() {
    final n = AppClock.now();
    return DateTime(n.year, n.month);
  }

  void shift(int months) => state = DateTime(state.year, state.month + months);
}

final budgetStatusProvider = FutureProvider<List<BudgetStatus>>((ref) async {
  if (_shared(ref)) return const []; // budgets, portfolio, rules and connections are never shared
  final m = ref.watch(budgetMonthProvider);
  final month = '${m.year.toString().padLeft(4, '0')}-${m.month.toString().padLeft(2, '0')}';
  return (await ref.api.getBudgetStatus(_ws(ref), month: month, personId: ref.watch(personFilterProvider))).statuses;
});

final budgetsProvider = FutureProvider<List<Budget>>(
  (ref) async => _shared(ref) ? const [] : (await ref.api.listBudgets(_ws(ref))).budgets,
);

final netWorthProvider = FutureProvider<GetNetWorthResponse>(
  (ref) => ref.api.getNetWorth(_ws(ref), targetCurrency: currencyOf(ref), personId: ref.watch(personFilterProvider)),
);

final holdingsProvider = FutureProvider<List<HoldingDetail>>(
  (ref) async => _shared(ref)
      ? const []
      : (await ref.api.listHoldings(_ws(ref), personId: ref.watch(personFilterProvider))).holdings,
);

// ------------------------------------------------------------ contracts --

final contractsProvider = FutureProvider<List<Contract>>(
  (ref) async => (await ref.api.listContracts(_ws(ref), personId: ref.watch(personFilterProvider))).contracts,
);

// ------------------------------------------------------------- settings --

final connectionsProvider = FutureProvider<List<Connection>>(
  (ref) async => _shared(ref) ? const [] : (await ref.api.listConnections(_ws(ref))).connections,
);

final rulesProvider = FutureProvider<List<Rule>>(
  (ref) async => _shared(ref) ? const [] : (await ref.api.listRules(_ws(ref))).rules,
);

final notificationChannelsProvider = FutureProvider<List<NotificationChannel>>(
  (ref) async => (await ref.api.listNotificationChannels()).channels,
);

final workspaceTokensProvider = FutureProvider<List<APIToken>>(
  (ref) async => (await ref.api.listWorkspaceTokens(_ws(ref))).tokens,
);

final globalTokensProvider = FutureProvider<List<APIToken>>((ref) async => (await ref.api.listTokens()).tokens);

final devicesProvider = FutureProvider<ListDevicesResponse>((ref) => ref.api.listDevices());

final authStatusProvider = FutureProvider<GetAuthStatusResponse>((ref) => ref.api.getAuthStatus());

/// Members, shares, open invites and history of the active workspace.
final membersProvider = FutureProvider<List<Member>>(
  (ref) async => _shared(ref) ? const [] : (await ref.api.listMembers(_ws(ref))).members,
);
final sharesProvider = FutureProvider<List<Share>>((ref) async => (await ref.api.listShares(_ws(ref))).shares);
final invitesProvider = FutureProvider<List<Invite>>((ref) async => (await ref.api.listInvites(_ws(ref))).invites);
final workspaceAuditProvider = FutureProvider<List<AuditEvent>>(
  (ref) async => (await ref.api.listWorkspaceAuditEvents(_ws(ref), limit: 30)).events,
);

final auditEventsProvider = FutureProvider<List<AuditEvent>>(
  (ref) async => (await ref.api.listAuditEvents(limit: 100)).events,
);

final mergeSuggestionsProvider = FutureProvider<List<AccountMergeSuggestion>>(
  (ref) async => ref.watch(accessProvider.select((a) => a.manage))
      ? (await ref.api.listAccountMergeSuggestions(_ws(ref))).suggestions
      : const [],
);

/// All accounts across every workspace the user has access to.
final allAccountsProvider = FutureProvider<List<Account>>((ref) async => (await ref.api.listAllAccounts()).accounts);

/// Persons belonging to a specific workspace (used when managing accounts across workspaces).
final workspacePersonsProvider = FutureProvider.family<List<Person>, String>(
  (ref, workspaceId) async => (await ref.api.listPersons(workspaceId)).persons,
);

// ------------------------------------------------------------ dashboard --

/// Person scope of the dashboard (null = everyone); resets with the workspace.
final personFilterProvider = NotifierProvider<PersonFilterController, String?>(PersonFilterController.new);

/// Global person filter for the active workspace (null = everyone), shared with the web UI.
class PersonFilterController extends Notifier<String?> {
  String _key() => 'person.${ref.read(activeWorkspaceProvider)?.id ?? ''}';

  @override
  String? build() {
    final ws = ref.watch(activeWorkspaceProvider.select((w) => w?.id));
    final v = ref.watch(userPrefsProvider.select((p) => p['person.${ws ?? ''}']));
    if (v is String) return v.isEmpty ? null : v;
    // Nothing chosen yet: a member linked to a person starts with their own figures.
    // The demo starts with everyone, so it shows the whole picture.
    if (ref.watch(sessionProvider.select((s) => s?.demo ?? false))) return null;
    return ref.watch(activeWorkspaceProvider.select((w) => w?.personId));
  }

  void set(String? personId) => ref.read(userPrefsProvider.notifier).set(_key(), personId ?? '');
}

/// The selected person, or null for everyone (also while persons are loading).
final activePersonProvider = Provider<Person?>((ref) {
  final id = ref.watch(personFilterProvider);
  if (id == null) return null;
  final list = ref.watch(personsProvider).value ?? const <Person>[];
  return list.where((p) => p.id == id).firstOrNull;
});

String _monthKey(DateTime d) => '${d.year.toString().padLeft(4, '0')}-${d.month.toString().padLeft(2, '0')}';

/// Budgets of the current month for the dashboard person scope.
final dashboardBudgetsProvider = FutureProvider<List<BudgetStatus>>((ref) async {
  if (_shared(ref)) return const [];
  final r = await ref.api.getBudgetStatus(
    _ws(ref),
    month: _monthKey(AppClock.now()),
    personId: ref.watch(personFilterProvider),
  );
  return r.statuses;
});

/// Latest bookings for the dashboard person scope.
final recentTransactionsProvider = FutureProvider<List<Transaction>>(
  (ref) async =>
      (await ref.api.listTransactions(_ws(ref), personId: ref.watch(personFilterProvider), limit: 6)).transactions,
);

/// Cash flow of the last months for the dashboard person scope.
final dashboardCashflowProvider = FutureProvider<GetCashflowAnalyticsResponse>(
  (ref) => ref.api.getCashflowAnalytics(_ws(ref), months: 4, personId: ref.watch(personFilterProvider)),
);

/// Net worth for the dashboard person scope.
final dashboardNetWorthProvider = FutureProvider<GetNetWorthResponse>(
  (ref) => ref.api.getNetWorth(_ws(ref), targetCurrency: currencyOf(ref), personId: ref.watch(personFilterProvider)),
);

/// Days without bookings after which an empty account counts as dormant.
const dormantAfter = Duration(days: 90);

/// An account is dormant when it holds no money and had no booking for [dormantAfter]
/// (closed cards, empty currency pockets, old import leftovers). Dormant accounts are
/// folded away in overviews but stay fully usable.
bool isDormantAccount(Account a, DateTime now) {
  if (a.balanceMinor != 0) return false;
  final last = a.lastTransactionAt;
  return last == null || now.difference(last) > dormantAfter;
}

// ------------------------------------------------------------- refresh --

/// Invalidate every workspace-scoped read model after a write or sync.
void refreshWorkspaceData(WidgetRef ref) {
  for (final p in <ProviderOrFamily>[
    accountsProvider,
    allAccountsProvider,
    transactionsProvider,
    uncategorizedProvider,
    forecastProvider,
    cashflowProvider,
    spendingProvider,
    priceIncreasesProvider,
    budgetStatusProvider,
    budgetsProvider,
    netWorthProvider,
    holdingsProvider,
    contractsProvider,
    connectionsProvider,
    categoriesProvider,
    rulesProvider,
    personsProvider,
    dashboardBudgetsProvider,
    recentTransactionsProvider,
    dashboardCashflowProvider,
    dashboardNetWorthProvider,
  ]) {
    ref.invalidate(p);
  }
}

/// Pull-to-refresh = sync: triggers a sync for every active PSD2 connection
/// (FinTS needs the PIN and is synced explicitly), then reloads everything.
Future<int> syncWorkspace(WidgetRef ref) async {
  final ws = ref.read(activeWorkspaceProvider);
  final api = ref.read(apiProvider);
  if (ws == null || api == null) return 0;
  var synced = 0;
  if (!ref.read(accessProvider).edit) {
    // Viewers and shared accounts reload; only members who may edit start a bank sync.
    ref.invalidate(workspaceListProvider);
    refreshWorkspaceData(ref);
    return 0;
  }
  try {
    final conns = (await api.listConnections(ws.id)).connections;
    for (final c in conns.where((c) => c.provider == 'enable_banking' && c.status == 'active')) {
      try {
        await api.triggerSync(ws.id, c.id);
        synced++;
      } catch (_) {}
    }
  } finally {
    ref.invalidate(workspaceListProvider);
    refreshWorkspaceData(ref);
  }
  return synced;
}

/// Sum of account balances in the workspace currency (other currencies ignored).
int totalBalance(List<Account> accounts, String currency) =>
    accounts.where((a) => a.currency == currency).fold(0, (s, a) => s + a.balanceMinor);

/// Month label helper used by analytics (`2026-12` → DateTime).
DateTime parseMonth(String ym) {
  final p = ym.split('-');
  return DateTime(int.parse(p[0]), int.parse(p[1]));
}

String monthLabel(String ym, String locale) => Dates.monthShort(parseMonth(ym), locale);

/// Switches the active workspace (persisted locally; data providers refetch).
void selectWorkspace(WidgetRef ref, String id) {
  ref.read(chosenViewProvider.notifier).set('');
  ref.read(preferencesProvider.notifier).update((p) => p.copyWith(workspaceId: () => id));
}

/// Compact label for person badges: explicit [shortName] when set, otherwise initials
/// (e.g. "Alex" -> "A", "Hans Otto" -> "HO", "Sam-Lee" -> "SL").
String personShortLabel(String name, [String? shortName]) {
  final custom = (shortName ?? '').trim();
  if (custom.isNotEmpty) return custom;
  final parts = name.trim().split(RegExp(r'[\s-]+')).where((p) => p.isNotEmpty).toList();
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  if (parts.length == 1) {
    return parts[0][0].toUpperCase();
  }
  return '?';
}

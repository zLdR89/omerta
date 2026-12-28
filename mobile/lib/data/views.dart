import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/models.dart';
import '../core/api.dart';
import '../core/clock.dart';
import '../core/session.dart';
import '../l10n/generated/app_localizations.dart';
import 'analytics_math.dart';
import 'providers.dart';

// Combined views across workspaces and shares (ADR-0013). The server checks every source
// again on each request; the app keeps no totals of its own.

/// Saved views; loaded again with the workspace list, because sources come and go with it.
final viewsProvider = FutureProvider<List<CombinedView>>((ref) async {
  ref.watch(workspaceListProvider);
  return (await ref.api.listViews()).views;
});

/// What was picked since the app started: a view's id, '' for a workspace, null for nothing.
final chosenViewProvider = NotifierProvider<ChosenView, String?>(ChosenView.new);

class ChosenView extends Notifier<String?> {
  @override
  String? build() {
    ref.watch(sessionProvider.select((s) => s?.serverId));
    return null;
  }

  void set(String id) => state = id;
}

/// The view shown instead of a workspace: the picked one, else the start view.
final activeViewProvider = Provider<CombinedView?>((ref) {
  final views = ref.watch(viewsProvider).value ?? const <CombinedView>[];
  final chosen = ref.watch(chosenViewProvider);
  return views.where((v) => chosen == null ? v.start : v.id == chosen).firstOrNull;
});

String _view(Ref ref) {
  final v = ref.watch(activeViewProvider);
  if (v == null) throw StateError('no view');
  return v.id;
}

final viewSummaryProvider = FutureProvider.autoDispose<ViewSummary>(
  (ref) => ref.api.getViewSummary(_view(ref), months: 12),
);

final viewForecastProvider = FutureProvider.autoDispose<CashflowForecast>(
  (ref) async => (await ref.api.getViewForecast(_view(ref), horizonDays: 30)).forecast,
);

final viewAccountsProvider = FutureProvider.autoDispose<List<ViewAccount>>(
  (ref) async => (await ref.api.listViewAccounts(_view(ref))).accounts,
);

final viewContractsProvider = FutureProvider.autoDispose<ViewContractList>(
  (ref) => ref.api.listViewContracts(_view(ref)),
);

final viewTransfersProvider = FutureProvider.autoDispose<ViewTransferList>(
  (ref) => ref.api.listViewTransfers(_view(ref)),
);

/// What the booking list of a view shows; [limit] grows while scrolling.
typedef ViewTxQuery = ({String search, String sourceId, String flow, int limit});

final viewTransactionsProvider = FutureProvider.autoDispose
    .family<({List<ViewTransaction> items, int total}), ViewTxQuery>((ref, q) async {
      final api = ref.api, view = _view(ref);
      final items = <ViewTransaction>[];
      var total = 0;
      do {
        final page = await api.listViewTransactions(
          view,
          search: q.search.isEmpty ? null : q.search,
          sourceId: q.sourceId.isEmpty ? null : q.sourceId,
          flow: q.flow.isEmpty ? null : q.flow,
          limit: (q.limit - items.length).clamp(1, 500),
          offset: items.length,
        );
        items.addAll(page.transactions);
        total = page.total;
        if (page.transactions.isEmpty) break;
      } while (items.length < q.limit && items.length < total);
      return (items: items, total: total);
    });

/// Loads everything a view shows again.
void refreshViews(WidgetRef ref) {
  ref.invalidate(viewsProvider);
  ref.invalidate(viewSummaryProvider);
  ref.invalidate(viewForecastProvider);
  ref.invalidate(viewAccountsProvider);
  ref.invalidate(viewContractsProvider);
  ref.invalidate(viewTransfersProvider);
  ref.invalidate(viewTransactionsProvider);
}

/// A view's own name, or "Total".
String viewName(AppLocalizations l, CombinedView v) => v.name.isEmpty ? l.viewTotal : v.name;

/// The workspace's name, or whose shared accounts these are.
String sourceName(AppLocalizations l, ViewSource? s) => switch (s) {
  null => '',
  ViewSource(kind: 'share') => l.sharedBy(s.sharedBy ?? ''),
  _ => s.name ?? '',
};

/// Mark of a source, as in the switcher.
String? sourceKind(ViewSource? s) => s?.kind == 'share' ? 'share' : s?.workspaceKind;

/// A merged category as the icons know them.
Category? asCategory(ViewCategory? c) => c == null
    ? null
    : Category(
        id: c.key,
        workspaceId: '',
        name: c.name,
        icon: c.icon ?? '',
        color: c.color ?? '',
        isSystem: true,
        createdAt: DateTime.fromMillisecondsSinceEpoch(0),
      );

/// The running month of a summary.
MonthlyCashflow? currentMonth(ViewSummary s) => s.monthly.where((m) => m.month == monthKey(AppClock.now())).firstOrNull;

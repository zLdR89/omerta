import 'dart:async';
import 'dart:ui' as ui;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/clock.dart';
import '../../core/format.dart';
import '../../core/tx_seen.dart';
import '../../data/account_view.dart';
import '../../data/category_names.dart';
import '../../data/providers.dart';
import '../../data/tx_sections.dart';
import '../../theme/brand_tokens.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/admin.dart';
import '../../ui/bank_avatar.dart';
import '../../ui/bits.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/sheets.dart';
import '../../ui/top_bar.dart';
import '../../ui/tx_icon.dart';
import 'ai_review_sheet.dart';
import 'categorize_sheet.dart';
import 'transaction_detail.dart';
import 'tx_common.dart';

/// Selected transaction in the tablet split view.
final selectedTxProvider = NotifierProvider<_Selected, String?>(_Selected.new);

class _Selected extends Notifier<String?> {
  @override
  String? build() => null;
  void set(String? id) => state = id;
}

class TransactionsScreen extends ConsumerStatefulWidget {
  const TransactionsScreen({super.key});
  @override
  ConsumerState<TransactionsScreen> createState() => _TransactionsScreenState();
}

class _TransactionsScreenState extends ConsumerState<TransactionsScreen> {
  final _search = TextEditingController();
  Timer? _debounce;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final params = GoRouterState.of(context).uri.queryParameters;
    final account = params['account'];
    final q = params['q'];
    final dups = params['duplicates'] == 'only';
    final f = ref.read(txFilterProvider);
    if ((account != null && f.accountId != account) || (dups && !f.onlyDuplicates)) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        ref
            .read(txFilterProvider.notifier)
            .set(f.copyWith(accountId: account != null ? () => account : null, onlyDuplicates: dups ? true : null));
      });
    }
    if (q != null && f.search != q) {
      _search.text = q;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        ref.read(txFilterProvider.notifier).set(ref.read(txFilterProvider).copyWith(search: q));
      });
    }
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _onSearch(String v) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 350), () {
      final f = ref.read(txFilterProvider);
      ref.read(txFilterProvider.notifier).set(f.copyWith(search: v.trim()));
    });
  }

  @override
  Widget build(BuildContext context) {
    final wide = MediaQuery.sizeOf(context).width >= 840;
    final list = _TxList(search: _search, onSearch: _onSearch, split: wide);
    if (!wide) return Scaffold(body: list);
    final selectedId = ref.watch(selectedTxProvider);
    final txs = ref.watch(transactionsProvider).value ?? const <Transaction>[];
    final selected = txs.where((t) => t.id == selectedId).firstOrNull ?? txs.firstOrNull;
    return Scaffold(
      body: Row(
        children: [
          SizedBox(width: 400, child: list),
          VerticalDivider(width: 1, color: context.tokens.hairline),
          Expanded(
            child: selected == null
                ? EmptyState(icon: Icons.receipt_long_outlined, title: context.l10n.txSelect)
                : SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(36, 28, 36, 28),
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 640),
                      child: TransactionDetailPane(
                        key: ValueKey(selected.id),
                        transaction: selected,
                        onNext: () {
                          final i = txs.indexWhere((t) => t.id == selected.id);
                          if (i >= 0 && i + 1 < txs.length) ref.read(selectedTxProvider.notifier).set(txs[i + 1].id);
                        },
                      ),
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}

class _TxList extends ConsumerStatefulWidget {
  const _TxList({required this.search, required this.onSearch, required this.split});
  final TextEditingController search;
  final ValueChanged<String> onSearch;
  final bool split;

  @override
  ConsumerState<_TxList> createState() => _TxListState();
}

class _TxListState extends ConsumerState<_TxList> {
  final _scroll = ScrollController();
  bool _forecastExpanded = false;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_onScroll);
  }

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  void _onScroll() {
    final p = _scroll.position;
    if (p.pixels > p.maxScrollExtent - 600) ref.read(txMoreProvider.notifier).loadMore();
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final search = widget.search;
    final onSearch = widget.onSearch;
    final filter = ref.watch(txFilterProvider);
    final txs = ref.watch(transactionsProvider);
    final more = ref.watch(txMoreProvider);
    final allLoaded = [...?txs.value, ...more.items];
    if (txs.hasValue && ref.watch(txSeenProvider) == null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) TxSeenActions.ensureInitialized(ref, allLoaded);
      });
    }
    final unreadCount = ref.watch(unreadTxCountProvider);
    final uncategorized = ref.watch(uncategorizedProvider).value?.length ?? 0;
    final connections = ref.watch(connectionsProvider).value ?? const <Connection>[];
    final lastSync = connections
        .map((c) => c.lastSyncAt)
        .whereType<DateTime>()
        .fold<DateTime?>(null, (a, b) => a == null || b.isAfter(a) ? b : a);
    final bottom = MediaQuery.paddingOf(context).bottom;
    final header = <Widget>[
      const MobileTopBar(),
      Padding(
        padding: const EdgeInsets.fromLTRB(20, 6, 12, 4),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Semantics(header: true, child: Text(l.navTransactions, style: context.text.headlineMedium)),
                  if (lastSync != null) Text(l.lastSync(_ago(context, lastSync)), style: context.text.bodySmall),
                ],
              ),
            ),
            if (unreadCount > 0)
              IconButton(
                tooltip: l.txMarkAllRead,
                onPressed: () async {
                  Haptics.light();
                  await TxSeenActions.markAllRead(ref, allLoaded);
                  if (context.mounted) toast(context, l.txMarkedAllRead);
                },
                icon: Icon(Icons.done_all_rounded, color: context.colors.primary),
              ),
            IconButton(
              tooltip: l.txJumpToday,
              onPressed: () => _scroll.animateTo(0, duration: const Duration(milliseconds: 300), curve: Curves.easeOut),
              icon: const Icon(Icons.today_rounded),
            ),
            IconButton(
              tooltip: l.filter,
              onPressed: () => _showFilter(context, ref),
              icon: Badge(
                isLabelVisible: filter.accountId != null || filter.categoryId != null,
                smallSize: 8,
                child: const Icon(Icons.tune_rounded),
              ),
            ),
          ],
        ),
      ),
      if (filter.onlyDuplicates)
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 0),
          child: GlassCard(
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(l.txDuplicatesTitle, style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w700)),
                      const SizedBox(height: 2),
                      Text(l.txDuplicatesHint, style: context.text.bodySmall),
                    ],
                  ),
                ),
                TextButton(
                  onPressed: () => ref.read(txFilterProvider.notifier).set(filter.copyWith(onlyDuplicates: false)),
                  child: Text(l.txAllBookings),
                ),
              ],
            ),
          ),
        ),
      if (filter.accountId != null && ref.watch(accountsByIdProvider)[filter.accountId] != null)
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 0),
          child: Align(
            alignment: AlignmentDirectional.centerStart,
            child: Wrap(
              spacing: 8,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                InputChip(
                  avatar: BankAvatar(ref.watch(accountsByIdProvider)[filter.accountId]!, size: 22),
                  label: Text(accountTitle(ref.watch(accountsByIdProvider)[filter.accountId]!, l.accountType)),
                  deleteButtonTooltipMessage: l.accountFilterClear,
                  onDeleted: () => ref.read(txFilterProvider.notifier).set(filter.copyWith(accountId: () => null)),
                ),
                if (!filter.onlyDuplicates &&
                    hiddenDuplicatesOf(ref.watch(accountsByIdProvider)[filter.accountId]!) > 0)
                  ActionChip(
                    avatar: const Icon(Icons.layers_outlined, size: 18),
                    label: Text(
                      l.accountHiddenDuplicates(hiddenDuplicatesOf(ref.watch(accountsByIdProvider)[filter.accountId]!)),
                    ),
                    onPressed: () => ref.read(txFilterProvider.notifier).set(filter.copyWith(onlyDuplicates: true)),
                  ),
              ],
            ),
          ),
        ),
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
        child: TextField(
          controller: search,
          onChanged: onSearch,
          textInputAction: TextInputAction.search,
          decoration: InputDecoration(
            hintText: l.txSearchHint,
            prefixIcon: const Icon(Icons.search_rounded),
            isDense: true,
          ),
        ),
      ),
      SizedBox(
        height: 48,
        child: ListView(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          children: [
            for (final k in TxKind.values)
              Padding(
                padding: const EdgeInsets.only(right: 8),
                child: ChoiceChip(
                  selected: filter.kind == k,
                  showCheckmark: false,
                  label: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(switch (k) {
                        TxKind.all => l.all,
                        TxKind.expenses => l.txExpenses,
                        TxKind.income => l.txIncome,
                        TxKind.uncategorized => l.txUncategorized,
                      }),
                      if (k == TxKind.uncategorized && uncategorized > 0) ...[
                        const SizedBox(width: 6),
                        Text(
                          '$uncategorized',
                          style: dataStyle(
                            context,
                            size: 12,
                            color: filter.kind == k ? context.colors.onPrimary : context.tokens.warning,
                          ),
                        ),
                      ],
                    ],
                  ),
                  onSelected: (_) {
                    Haptics.selection();
                    ref.read(txFilterProvider.notifier).set(filter.copyWith(kind: k));
                  },
                ),
              ),
          ],
        ),
      ),
    ];
    final slivers = switch (txs) {
      AsyncValue(:final value?) => _groups(context, ref, [...value, ...more.items]),
      AsyncError(:final error) => <Widget>[
        SliverToBoxAdapter(
          child: ErrorPanel(error: error, onRetry: () => ref.invalidate(transactionsProvider)),
        ),
      ],
      _ => const <Widget>[
        SliverPadding(
          padding: EdgeInsets.all(16),
          sliver: SliverToBoxAdapter(child: SkeletonList(rows: 8)),
        ),
      ],
    };
    return SafeArea(
      bottom: false,
      child: RefreshIndicator.adaptive(
        onRefresh: () => triggerWorkspaceSync(context, ref),
        color: context.colors.primary,
        child: CustomScrollView(
          controller: _scroll,
          physics: const AlwaysScrollableScrollPhysics(parent: BouncingScrollPhysics()),
          slivers: [
            SliverToBoxAdapter(
              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: header),
            ),
            ...slivers,
            if (more.loading)
              const SliverToBoxAdapter(
                child: Padding(
                  padding: EdgeInsets.all(16),
                  child: Center(child: BrandSpinner(size: 28)),
                ),
              ),
            if (uncategorized > 0)
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                  child: _AiBanner(count: uncategorized),
                ),
              ),
            SliverToBoxAdapter(child: SizedBox(height: bottom + 24)),
          ],
        ),
      ),
    );
  }

  String _ago(BuildContext context, DateTime t) {
    final d = AppClock.now().difference(t);
    final l = context.l10n;
    if (d.inMinutes < 1) return l.justNow;
    if (d.inHours < 1) return l.minutesAgo(d.inMinutes);
    if (d.inDays < 1) return l.hoursAgo(d.inHours);
    return Dates.short(t, context.localeTag);
  }

  List<Widget> _groups(BuildContext context, WidgetRef ref, List<Transaction> txs) {
    final l = context.l10n;
    if (txs.isEmpty) {
      return <Widget>[
        SliverToBoxAdapter(
          child: EmptyState(icon: Icons.receipt_long_outlined, title: l.txNone),
        ),
      ];
    }
    final filter = ref.watch(txFilterProvider);
    final accounts = ref.watch(accountsProvider).value ?? const <Account>[];
    final today = Dates.dateOnly(AppClock.now());
    // A running balance only makes sense for the full, unfiltered list of one currency.
    final person = ref.watch(personFilterProvider);
    final unfiltered = filter.search.isEmpty && filter.kind == TxKind.all && filter.categoryId == null;
    final scope = filter.accountId == null ? accounts : accounts.where((a) => a.id == filter.accountId).toList();
    final currencies = {for (final a in scope) a.currency.toUpperCase()};
    final txCurrencies = {for (final t in txs) t.currency.toUpperCase()};
    final balanceOk =
        unfiltered &&
        person == null &&
        scope.isNotEmpty &&
        currencies.length == 1 &&
        txCurrencies.difference(currencies).isEmpty;
    final balance = balanceOk ? scope.fold<int>(0, (s, a) => s + a.balanceMinor) : null;
    final forecast = unfiltered && filter.accountId == null
        ? forecastItems(ref.watch(txForecastProvider).value, AppClock.now(), ref.watch(txForecastMonthsProvider))
        : const <ForecastItem>[];
    final sections = buildTxSections(txs, balanceMinor: balance, forecast: forecast);
    final selected = widget.split ? ref.watch(selectedTxProvider) ?? txs.first.id : null;
    final cur = currencies.length == 1 ? currencies.first : txs.first.currency;
    Widget group(TxSection sec, {required bool pinned}) => SliverMainAxisGroup(
      slivers: [
        SliverPersistentHeader(
          pinned: pinned,
          delegate: _SectionHeader(
            kind: sec.kind,
            label: switch (sec.kind) {
              TxSectionKind.forecast =>
                sec.month!.year == today.year && sec.month!.month == today.month
                    ? l.txForecast
                    : l.txForecastMonth(Dates.monthYear(sec.month!, context.localeTag)),
              TxSectionKind.pending => l.txPending,
              TxSectionKind.day => _dayLabel(context, sec.day!, today),
            },
            sumMinor: sec.sumMinor,
            balanceMinor: sec.balanceAfter,
            currency: cur,
            background: Theme.of(context).scaffoldBackgroundColor,
          ),
        ),
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 6),
          sliver: SliverToBoxAdapter(
            child: sec.kind == TxSectionKind.forecast
                ? _ForecastCard(items: sec.forecast)
                : _TxCard(items: sec.transactions, selectedId: selected, split: widget.split),
          ),
        ),
      ],
    );
    final future = sections.where((x) => x.kind == TxSectionKind.forecast).toList();
    final rest = sections.where((x) => x.kind != TxSectionKind.forecast).toList();
    final futureSum = future.fold<int>(0, (s, x) => s + x.sumMinor);
    final futureCount = future.fold<int>(0, (s, x) => s + x.forecast.length);
    final months = ref.watch(txForecastMonthsProvider);
    final nextMonth = DateTime(today.year, today.month + 1 + months, 1);
    return <Widget>[
      if (future.isNotEmpty)
        SliverPadding(
          padding: const EdgeInsets.fromLTRB(16, 6, 16, 6),
          sliver: SliverToBoxAdapter(
            child: _DashedForecastCard(
              child: InkWell(
                borderRadius: BrandRadii.lgBorder,
                onTap: () {
                  Haptics.selection();
                  setState(() => _forecastExpanded = !_forecastExpanded);
                },
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                  child: Row(
                    children: [
                      Icon(Icons.auto_graph_rounded, size: 18, color: context.colors.primary),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          '${l.txForecast} · $futureCount',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: overlineStyle(context).copyWith(color: context.colors.primary),
                        ),
                      ),
                      AmountText(futureSum, cur, size: 13, weight: FontWeight.w500, signed: true, colorize: true),
                      const SizedBox(width: 4),
                      Icon(
                        _forecastExpanded ? Icons.expand_less_rounded : Icons.expand_more_rounded,
                        size: 20,
                        color: context.colors.onSurfaceVariant,
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      if (_forecastExpanded) ...[
        if (months < 11)
          SliverToBoxAdapter(
            child: Center(
              child: TextButton.icon(
                onPressed: ref.watch(txForecastProvider).isLoading
                    ? null
                    : () => ref.read(txForecastMonthsProvider.notifier).more(),
                icon: const Icon(Icons.add_rounded, size: 16),
                label: Text(l.txForecastMonth(Dates.monthYear(nextMonth, context.localeTag))),
              ),
            ),
          ),
        for (final sec in future) group(sec, pinned: false),
      ],
      for (final sec in rest) group(sec, pinned: true),
    ];
  }

  String _dayLabel(BuildContext context, DateTime day, DateTime today) {
    final l = context.l10n;
    final diff = today.difference(day).inDays;
    final date = Dates.weekdayLong(day, context.localeTag);
    if (diff == 0) return '${l.today} · $date';
    if (diff == 1) return '${l.yesterday} · $date';
    return date;
  }

  Future<void> _showFilter(BuildContext context, WidgetRef ref) {
    return showOmertaSheet<void>(
      context,
      initial: 0.6,
      builder: (ctx, scroll) => Consumer(
        builder: (ctx, ref, _) {
          final l = ctx.l10n;
          final f = ref.watch(txFilterProvider);
          final accounts = ref.watch(accountsProvider).value ?? const <Account>[];
          final cats = ref.watch(categoriesProvider).value ?? const <Category>[];
          void set(TxFilter n) => ref.read(txFilterProvider.notifier).set(n);
          return ListView(
            controller: scroll,
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
            children: [
              Row(
                children: [
                  Expanded(child: Text(l.filter, style: ctx.text.titleMedium)),
                  TextButton(
                    onPressed: () => set(f.copyWith(accountId: () => null, categoryId: () => null)),
                    child: Text(l.reset),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Overline(l.account),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  ChoiceChip(
                    label: Text(l.all),
                    selected: f.accountId == null,
                    showCheckmark: false,
                    onSelected: (_) => set(f.copyWith(accountId: () => null)),
                  ),
                  for (final a in accounts)
                    ChoiceChip(
                      avatar: BankAvatar(a, size: 22),
                      label: Text(accountTitle(a, l.accountType)),
                      selected: f.accountId == a.id,
                      showCheckmark: false,
                      onSelected: (_) => set(f.copyWith(accountId: () => a.id)),
                    ),
                ],
              ),
              const SizedBox(height: 16),
              Overline(l.category),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  ChoiceChip(
                    label: Text(l.all),
                    selected: f.categoryId == null,
                    showCheckmark: false,
                    onSelected: (_) => set(f.copyWith(categoryId: () => null)),
                  ),
                  for (final c in cats)
                    ChoiceChip(
                      label: Text(categoryLabel(ctx, c)),
                      selected: f.categoryId == c.id,
                      showCheckmark: false,
                      onSelected: (_) => set(f.copyWith(categoryId: () => c.id)),
                    ),
                ],
              ),
            ],
          );
        },
      ),
    );
  }
}

class _TxCard extends ConsumerWidget {
  const _TxCard({required this.items, required this.selectedId, required this.split});
  final List<Transaction> items;
  final String? selectedId;
  final bool split;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final cats = ref.watch(categoryNamesProvider);
    final accounts = ref.watch(accountsByIdProvider);
    return GlassCard(
      padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
      child: Column(
        children: [
          for (var i = 0; i < items.length; i++) ...[
            if (i > 0) Divider(height: 1, indent: 60, color: context.tokens.hairline),
            _TxRow(
              t: items[i],
              subtitle: txSubtitle(context, items[i], cats, accounts),
              selected: items[i].id == selectedId,
              split: split,
            ),
          ],
        ],
      ),
    );
  }
}

/// Upcoming contract payments until the end of the month.
class _ForecastCard extends ConsumerWidget {
  const _ForecastCard({required this.items});
  final List<ForecastItem> items;

  Future<void> _setStatus(BuildContext context, WidgetRef ref, ForecastItem item, String status) async {
    final id = item.contractId;
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (id == null || ws == null || api == null) return;
    final l = context.l10n;
    final r = await runAdmin(
      context,
      ref,
      title: status == 'dismissed' ? l.forecastWrong : l.forecastPause,
      subject: item.name,
      action: () => api.updateContract(
        ws.id,
        id,
        body: ContractRequest(name: '', amountMinor: 0, currency: item.currency, interval: 'monthly', status: status),
      ),
    );
    if (r != null) {
      refreshWorkspaceData(ref);
      ref.invalidate(txForecastProvider);
      if (context.mounted) {
        toast(context, status == 'dismissed' ? l.forecastDismissed : l.forecastPaused);
      }
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    return _DashedForecastCard(
      child: Column(
        children: [
          for (var i = 0; i < items.length; i++) ...[
            if (i > 0) Divider(height: 1, indent: 60, color: context.tokens.hairline),
            InkWell(
              onTap: () => context.go('/contracts'),
              borderRadius: BorderRadius.circular(12),
              child: Opacity(
                opacity: 0.66,
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
                  child: Row(
                    children: [
                      Container(
                        width: 40,
                        height: 40,
                        decoration: BoxDecoration(
                          shape: BoxShape.circle,
                          border: Border.all(color: context.colors.primary.withValues(alpha: 0.5)),
                        ),
                        child: Icon(Icons.event_repeat_rounded, size: 20, color: context.colors.primary),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              items[i].name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                            ),
                            Text(l.txForecastDue(Dates.weekdayLong(items[i].date, loc)), style: context.text.bodySmall),
                          ],
                        ),
                      ),
                      AmountText(
                        items[i].amountMinor,
                        items[i].currency,
                        weight: FontWeight.w500,
                        signed: true,
                        colorize: true,
                      ),
                      if (items[i].contractId != null)
                        PopupMenuButton<String>(
                          padding: EdgeInsets.zero,
                          icon: const Icon(Icons.more_vert_rounded, size: 18),
                          onSelected: (v) {
                            if (v == 'dismiss') {
                              _setStatus(context, ref, items[i], 'dismissed');
                            } else if (v == 'pause') {
                              _setStatus(context, ref, items[i], 'paused');
                            } else if (v == 'open') {
                              context.go('/contracts');
                            }
                          },
                          itemBuilder: (_) => [
                            PopupMenuItem(value: 'dismiss', child: Text(l.forecastWrong)),
                            PopupMenuItem(value: 'pause', child: Text(l.forecastPause)),
                            PopupMenuItem(value: 'open', child: Text(l.forecastOpenContract)),
                          ],
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

/// Recessed translucent container with a dashed border for planned forecast rows.
class _DashedForecastCard extends StatelessWidget {
  const _DashedForecastCard({required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      foregroundPainter: _DashedBorderPainter(color: context.tokens.hairlineStrong, radius: BrandRadii.lg),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
        decoration: BoxDecoration(
          color: context.tokens.raised.withValues(alpha: 0.42),
          borderRadius: BrandRadii.lgBorder,
        ),
        child: child,
      ),
    );
  }
}

class _DashedBorderPainter extends CustomPainter {
  const _DashedBorderPainter({required this.color, required this.radius});
  final Color color;
  final double radius;

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..color = color
      ..strokeWidth = 1.1
      ..style = PaintingStyle.stroke;
    final rrect = RRect.fromRectAndRadius(Offset.zero & size, Radius.circular(radius));
    final path = ui.Path()..addRRect(rrect);
    const dash = 5.0;
    const gap = 4.0;
    for (final metric in path.computeMetrics()) {
      var d = 0.0;
      while (d < metric.length) {
        final end = (d + dash).clamp(0.0, metric.length);
        canvas.drawPath(metric.extractPath(d, end), paint);
        d += dash + gap;
      }
    }
  }

  @override
  bool shouldRepaint(_DashedBorderPainter old) => old.color != color || old.radius != radius;
}

/// Section header that sticks to the top while its block is visible and shows the
/// balance at the end of the block, so the top always shows the balance at the
/// scroll position.
class _SectionHeader extends SliverPersistentHeaderDelegate {
  _SectionHeader({
    required this.kind,
    required this.label,
    required this.sumMinor,
    required this.balanceMinor,
    required this.currency,
    required this.background,
  });
  final TxSectionKind kind;
  final String label;
  final int sumMinor;
  final int? balanceMinor;
  final String currency;
  final Color background;

  static const _height = 46.0;

  @override
  double get minExtent => _height;
  @override
  double get maxExtent => _height;

  @override
  Widget build(BuildContext context, double shrinkOffset, bool overlapsContent) {
    final special = kind != TxSectionKind.day;
    final tone = kind == TxSectionKind.forecast ? context.colors.primary : context.tokens.info;
    return Container(
      color: background.withValues(alpha: 0.96),
      padding: const EdgeInsets.fromLTRB(20, 6, 20, 6),
      child: Row(
        children: [
          if (special) ...[
            Icon(
              kind == TxSectionKind.forecast ? Icons.auto_graph_rounded : Icons.schedule_rounded,
              size: 16,
              color: tone,
            ),
            const SizedBox(width: 6),
          ],
          Expanded(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: special ? overlineStyle(context).copyWith(color: tone) : overlineStyle(context),
                ),
                if (balanceMinor != null)
                  AmountText(sumMinor, currency, size: 11, signed: true, color: context.colors.onSurfaceVariant),
              ],
            ),
          ),
          if (balanceMinor != null)
            Semantics(
              label: context.l10n.txBalanceAfter,
              child: AmountText(balanceMinor!, currency, size: 14, weight: FontWeight.w700),
            )
          else
            AmountText(sumMinor, currency, size: 12, signed: true, color: context.colors.onSurfaceVariant),
        ],
      ),
    );
  }

  @override
  bool shouldRebuild(_SectionHeader old) =>
      old.label != label ||
      old.sumMinor != sumMinor ||
      old.balanceMinor != balanceMinor ||
      old.currency != currency ||
      old.kind != kind ||
      old.background != background;
}

class _TxRow extends ConsumerWidget {
  const _TxRow({required this.t, required this.subtitle, required this.selected, required this.split});
  final Transaction t;
  final String subtitle;
  final bool selected;
  final bool split;

  void _open(BuildContext context, WidgetRef ref) {
    Haptics.selection();
    TxSeenActions.markRead(ref, t);
    if (split) {
      ref.read(selectedTxProvider.notifier).set(t.id);
    } else {
      context.push('/transactions/${t.id}', extra: t);
    }
  }

  Future<void> _menu(BuildContext context, WidgetRef ref, Offset at) async {
    final l = context.l10n;
    Haptics.light();
    final overlay = Overlay.of(context).context.findRenderObject() as RenderBox;
    final choice = await showMenu<String>(
      context: context,
      position: RelativeRect.fromRect(at & const Size(1, 1), Offset.zero & overlay.size),
      items: [
        PopupMenuItem(
          value: 'categorize',
          child: ListTile(leading: const Icon(Icons.sell_outlined), title: Text(l.txCategorize)),
        ),
        PopupMenuItem(
          value: 'transfer',
          child: ListTile(
            leading: const Icon(Icons.compare_arrows_rounded),
            title: Text(t.isInternalTransfer ? l.txUnmarkTransfer : l.txMarkTransfer),
          ),
        ),
        PopupMenuItem(
          value: 'details',
          child: ListTile(leading: const Icon(Icons.open_in_full_rounded), title: Text(l.txDetailTitle)),
        ),
      ],
    );
    if (!context.mounted) return;
    switch (choice) {
      case 'categorize':
        TxSeenActions.markRead(ref, t);
        await showCategorizeSheet(context, ref, t);
      case 'transfer':
        TxSeenActions.markRead(ref, t);
        await patchTransaction(context, ref, t, TransactionUpdateRequest(isInternalTransfer: !t.isInternalTransfer));
      case 'details':
        _open(context, ref);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final seen = ref.watch(txSeenProvider);
    final unread = seen?.isUnread(t) ?? false;
    final pending = t.status == 'pending';
    final row = Material(
      color: selected ? context.tokens.brassFill : Colors.transparent,
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => _open(context, ref),
        onLongPress: null,
        child: GestureDetector(
          onLongPressStart: (d) => _menu(context, ref, d.globalPosition),
          onSecondaryTapDown: (d) => _menu(context, ref, d.globalPosition),
          child: Container(
            decoration: pending
                ? BoxDecoration(
                    border: Border(left: BorderSide(color: context.tokens.info.withValues(alpha: 0.75), width: 2.5)),
                  )
                : null,
            child: Opacity(
              opacity: pending ? 0.72 : 1.0,
              child: Padding(
                padding: EdgeInsets.fromLTRB(pending ? 8 : 10, 10, 10, 10),
                child: Row(
                  children: [
                    Stack(
                      clipBehavior: Clip.none,
                      children: [
                        TxIcon(t),
                        if (unread)
                          Positioned(
                            top: -2,
                            left: -2,
                            child: Semantics(
                              container: true,
                              label: l.txUnreadBadge,
                              child: Container(
                                key: ValueKey('unread-dot-${t.id}'),
                                width: 8,
                                height: 8,
                                decoration: BoxDecoration(shape: BoxShape.circle, color: context.colors.primary),
                              ),
                            ),
                          ),
                      ],
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            txTitle(context, t),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            subtitle,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: context.text.bodySmall?.copyWith(
                              color: t.categoryId == null && !t.isInternalTransfer ? context.tokens.warning : null,
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 8),
                    AmountText(
                      t.amountMinor,
                      t.currency,
                      weight: pending ? FontWeight.w500 : FontWeight.w600,
                      signed: t.amountMinor > 0,
                      colorize: true,
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
    if (split) return row;
    return Dismissible(
      key: ValueKey('tx-${t.id}'),
      direction: DismissDirection.horizontal,
      confirmDismiss: (dir) async {
        Haptics.light();
        TxSeenActions.markRead(ref, t);
        if (dir == DismissDirection.startToEnd) {
          await showCategorizeSheet(context, ref, t);
        } else {
          await patchTransaction(context, ref, t, TransactionUpdateRequest(isInternalTransfer: !t.isInternalTransfer));
        }
        return false;
      },
      background: _SwipeBg(
        icon: Icons.sell_outlined,
        label: l.txCategorize,
        color: context.colors.primary,
        alignStart: true,
      ),
      secondaryBackground: _SwipeBg(
        icon: Icons.compare_arrows_rounded,
        label: t.isInternalTransfer ? l.txUnmarkTransfer : l.txMarkTransfer,
        color: context.tokens.info,
        alignStart: false,
      ),
      child: row,
    );
  }
}

class _SwipeBg extends StatelessWidget {
  const _SwipeBg({required this.icon, required this.label, required this.color, required this.alignStart});
  final IconData icon;
  final String label;
  final Color color;
  final bool alignStart;

  @override
  Widget build(BuildContext context) => Container(
    alignment: alignStart ? Alignment.centerLeft : Alignment.centerRight,
    padding: const EdgeInsets.symmetric(horizontal: 18),
    decoration: BoxDecoration(color: color.withValues(alpha: 0.16), borderRadius: BorderRadius.circular(12)),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(icon, color: color, size: 20),
        const SizedBox(width: 8),
        Text(
          label,
          style: TextStyle(color: color, fontWeight: FontWeight.w700),
        ),
      ],
    ),
  );
}

class _AiBanner extends StatelessWidget {
  const _AiBanner({required this.count});
  final int count;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return GlassCard(
      onTap: () => showAiReviewSheet(context),
      child: Row(
        children: [
          Container(
            width: 40,
            height: 40,
            decoration: BoxDecoration(color: context.tokens.brassFill, borderRadius: BorderRadius.circular(12)),
            child: Icon(Icons.auto_awesome_rounded, color: context.colors.primary, size: 20),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(l.aiBannerTitle(count), style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w700)),
                Text(l.aiBannerSubtitle, style: context.text.bodySmall),
              ],
            ),
          ),
          FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(44, 40)),
            onPressed: () => showAiReviewSheet(context),
            child: Text(l.review),
          ),
        ],
      ),
    );
  }
}

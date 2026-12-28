import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart' show DateFormat;
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/clock.dart';
import '../../core/format.dart';
import '../../data/account_view.dart';
import '../../data/analytics_math.dart';
import '../../data/category_names.dart';
import '../../data/providers.dart';
import '../../data/views.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/bank_avatar.dart';
import '../../ui/bits.dart';
import '../../ui/cashflow_chart.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/top_bar.dart';
import '../../ui/trend_chart.dart';
import '../../ui/tx_icon.dart';
import '../dashboard/workspace_switcher.dart';
import 'view_sheets.dart';

/// A tab that shows the combined view while one is active, else the workspace.
class ViewOr extends ConsumerWidget {
  const ViewOr({super.key, required this.view, required this.workspace});
  final Widget view;
  final Widget workspace;

  @override
  Widget build(BuildContext context, WidgetRef ref) =>
      ref.watch(activeViewProvider.select((v) => v != null)) ? view : workspace;
}

/// Page of a view: title, the read-only note, and a message when every source is gone.
class _ViewPage extends ConsumerWidget {
  const _ViewPage({required this.title, required this.slivers});
  final String title;
  final List<Widget> slivers;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final view = ref.watch(activeViewProvider);
    final edit = IconButton(
      tooltip: l.viewEdit,
      onPressed: view == null ? null : () => showViewEditor(context, view: view),
      icon: const Icon(Icons.tune_rounded),
    );
    return OmertaPage(
      title: title,
      topBar: const MobileTopBar(),
      actions: [edit],
      pinnedActions: [edit],
      onRefresh: () async => refreshViews(ref),
      slivers: view != null && view.sources.isEmpty
          ? [SliverBox(EmptyState(icon: Icons.layers_outlined, title: l.viewEmpty, message: l.viewEmptyHint))]
          : [...slivers, SliverBox(Text(l.viewReadOnly, style: context.text.bodySmall, textAlign: TextAlign.center))],
    );
  }
}

class ViewOverviewScreen extends ConsumerWidget {
  const ViewOverviewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final view = ref.watch(activeViewProvider);
    if (view == null) return const SizedBox.shrink();
    final accounts = ref.watch(viewAccountsProvider).value ?? const <ViewAccount>[];
    return _ViewPage(
      title: viewName(l, view),
      slivers: [
        SliverToBoxAdapter(
          child: AsyncBody(
            value: ref.watch(viewSummaryProvider),
            onRetry: () => refreshViews(ref),
            builder: (s) {
              final month = currentMonth(s);
              // The sources of this answer, not those the saved view had earlier.
              final sources = {for (final x in s.view.sources) x.id: x};
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  FeaturedCard(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Overline(l.viewWealth),
                        const SizedBox(height: 4),
                        HeroAmount(s.netWorth.totalNetWorthMinor, s.view.targetCurrency),
                        if (s.missingCurrencies.isNotEmpty) ...[
                          const SizedBox(height: 6),
                          Text(l.viewMissing(s.missingCurrencies.join(', ')), style: context.text.bodySmall),
                        ],
                        const SizedBox(height: 12),
                        Row(
                          children: [
                            Expanded(child: _Figure(l.income, month?.inflowMinor ?? 0, s.view.targetCurrency)),
                            Expanded(child: _Figure(l.expenses, -(month?.outflowMinor ?? 0), s.view.targetCurrency)),
                          ],
                        ),
                        const SizedBox(height: 4),
                        Text(l.viewThisMonth, style: context.text.bodySmall),
                      ],
                    ),
                  ),
                  const SizedBox(height: 14),
                  if (s.transfers.suggested > 0) ...[
                    GlassCard(
                      color: context.tokens.infoFill,
                      onTap: () => showViewTransfers(context),
                      child: Row(
                        children: [
                          Icon(Icons.swap_horiz_rounded, color: context.tokens.info),
                          const SizedBox(width: 12),
                          Expanded(child: Text(l.viewSuggest(s.transfers.suggested), style: context.text.bodySmall)),
                          const Icon(Icons.chevron_right_rounded),
                        ],
                      ),
                    ),
                    const SizedBox(height: 14),
                  ],
                  for (final b in s.bySource) ...[
                    SectionCard(
                      children: [
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 10),
                          child: Row(
                            children: [
                              WorkspaceMark(kind: sourceKind(sources[b.sourceId])),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Text(
                                  sourceName(l, sources[b.sourceId]),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: context.text.titleSmall,
                                ),
                              ),
                              AmountText(b.totalMinor, s.view.targetCurrency, size: 15, weight: FontWeight.w700),
                            ],
                          ),
                        ),
                        for (final a in accounts)
                          if (a.sourceId == b.sourceId && a.account.hidden != true)
                            Padding(
                              padding: const EdgeInsets.symmetric(vertical: 8),
                              child: Row(
                                children: [
                                  BankAvatar(a.account, size: 28),
                                  const SizedBox(width: 12),
                                  Expanded(
                                    child: Text(
                                      accountTitle(a.account, l.accountType),
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                  ),
                                  AmountText(a.account.balanceMinor, a.account.currency),
                                ],
                              ),
                            ),
                      ],
                    ),
                    const SizedBox(height: 14),
                  ],
                  const _ForecastCard(),
                  TextButton.icon(
                    onPressed: () => showViewTransfers(context),
                    icon: const Icon(Icons.swap_horiz_rounded),
                    label: Text(l.viewTransfers),
                  ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }
}

/// What is left after the contracts due in the next 30 days.
class _ForecastCard extends ConsumerWidget {
  const _ForecastCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    return Padding(
      padding: const EdgeInsets.only(bottom: 14),
      child: SectionCard(
        title: l.viewForecast,
        children: [
          AsyncBody(
            value: ref.watch(viewForecastProvider),
            onRetry: () => ref.invalidate(viewForecastProvider),
            loading: const SkeletonList(rows: 3),
            builder: (f) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    Expanded(child: Text(l.viewForecastFree)),
                    AmountText(f.freeToSpendMinor, f.currency, size: 16, weight: FontWeight.w700),
                  ],
                ),
                const SizedBox(height: 4),
                Text(l.viewForecastHint, style: context.text.bodySmall),
                const SizedBox(height: 8),
                if (f.upcomingObligations.isEmpty) Text(l.dashNoUpcoming, style: context.text.bodySmall),
                for (final o in f.upcomingObligations.take(6))
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 8),
                    child: Row(
                      children: [
                        Expanded(child: Text(o.providerName, maxLines: 1, overflow: TextOverflow.ellipsis)),
                        const SizedBox(width: 8),
                        Text(Dates.shortDay(o.dueDate, context.localeTag), style: context.text.bodySmall),
                        const SizedBox(width: 12),
                        AmountText(-o.amountMinor, o.currency),
                      ],
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _Figure extends StatelessWidget {
  const _Figure(this.label, this.minor, this.currency);
  final String label;
  final int minor;
  final String currency;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text(label, style: context.text.bodySmall),
      AmountText(minor, currency, size: 16, signed: true, colorize: true),
    ],
  );
}

class ViewTransactionsScreen extends ConsumerStatefulWidget {
  const ViewTransactionsScreen({super.key});

  @override
  ConsumerState<ViewTransactionsScreen> createState() => _ViewTransactionsScreenState();
}

class _ViewTransactionsScreenState extends ConsumerState<ViewTransactionsScreen> {
  static const _page = 50;
  Timer? _typing;
  ViewTxQuery _q = (search: '', sourceId: '', flow: '', limit: _page);

  @override
  void dispose() {
    _typing?.cancel();
    super.dispose();
  }

  void _filter({String? search, String? sourceId, String? flow}) => setState(
    () => _q = (search: search ?? _q.search, sourceId: sourceId ?? _q.sourceId, flow: flow ?? _q.flow, limit: _page),
  );

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final sources = {for (final s in ref.watch(activeViewProvider)?.sources ?? const <ViewSource>[]) s.id: s};
    // A source that is gone cannot stay the filter.
    if (_q.sourceId.isNotEmpty && !sources.containsKey(_q.sourceId)) {
      _q = (search: _q.search, sourceId: '', flow: _q.flow, limit: _page);
    }
    Widget chip(String label, bool selected, VoidCallback onTap) => Padding(
      padding: const EdgeInsets.only(right: 8),
      child: ChoiceChip(label: Text(label), selected: selected, onSelected: (_) => onTap()),
    );
    return _ViewPage(
      title: l.navTransactions,
      slivers: [
        SliverBox(
          TextField(
            decoration: InputDecoration(hintText: l.search, prefixIcon: const Icon(Icons.search_rounded)),
            onChanged: (v) {
              _typing?.cancel();
              _typing = Timer(const Duration(milliseconds: 300), () => _filter(search: v.trim()));
            },
          ),
        ),
        SliverBox(
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              children: [
                chip(l.expenses, _q.flow == 'expenses', () => _filter(flow: _q.flow == 'expenses' ? '' : 'expenses')),
                chip(l.income, _q.flow == 'income', () => _filter(flow: _q.flow == 'income' ? '' : 'income')),
                for (final s in sources.values)
                  chip(sourceName(l, s), _q.sourceId == s.id, () => _filter(sourceId: _q.sourceId == s.id ? '' : s.id)),
              ],
            ),
          ),
        ),
        SliverBox(
          AsyncBody(
            value: ref.watch(viewTransactionsProvider(_q)),
            onRetry: () => refreshViews(ref),
            loading: const SkeletonList(rows: 8),
            builder: (data) => data.items.isEmpty
                ? EmptyState(icon: Icons.swap_horiz_rounded, title: l.noData)
                : Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      GlassCard(
                        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                        child: Column(
                          children: [
                            for (final (i, x) in data.items.indexed) ...[
                              if (i > 0) Divider(height: 1, indent: 60, color: context.tokens.hairline),
                              _BookingRow(x, sources),
                            ],
                          ],
                        ),
                      ),
                      if (data.items.length < data.total)
                        Padding(
                          padding: const EdgeInsets.only(top: 12),
                          child: OutlinedButton(
                            onPressed: () => setState(
                              () => _q = (
                                search: _q.search,
                                sourceId: _q.sourceId,
                                flow: _q.flow,
                                limit: _q.limit + _page,
                              ),
                            ),
                            child: Text(l.viewMore),
                          ),
                        ),
                    ],
                  ),
          ),
        ),
      ],
    );
  }
}

class _BookingRow extends ConsumerWidget {
  const _BookingRow(this.x, this.sources);
  final ViewTransaction x;
  final Map<String, ViewSource> sources;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final t = x.transaction;
    final name = (t.merchantName ?? t.counterpartyName ?? '').trim();
    return InkWell(
      borderRadius: BorderRadius.circular(12),
      onTap: () => showViewBooking(context, ref, x, sources),
      child: Padding(
        padding: const EdgeInsets.all(10),
        child: Row(
          children: [
            TxIcon(t, category: asCategory(x.category)),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    name.isNotEmpty ? name : (t.remittanceInfo ?? l.txUnknownCounterparty),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.text.titleSmall,
                  ),
                  const SizedBox(height: 2),
                  SourceLabel(
                    sources[x.sourceId],
                    suffix: x.transfer
                        ? l.txTransfer
                        : x.category == null
                        ? l.txUncategorized
                        : categoryText(context, x.category!.name),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 8),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                AmountText(t.amountMinor, t.currency, signed: true, colorize: !x.transfer),
                Text(Dates.short(t.bookingDate, context.localeTag), style: context.text.bodySmall),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class ViewContractsScreen extends ConsumerWidget {
  const ViewContractsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final sources = {for (final s in ref.watch(activeViewProvider)?.sources ?? const <ViewSource>[]) s.id: s};
    return _ViewPage(
      title: l.navContracts,
      slivers: [
        SliverBox(
          AsyncBody(
            value: ref.watch(viewContractsProvider),
            onRetry: () => refreshViews(ref),
            builder: (data) {
              final list =
                  data.contracts
                      .where((c) => c.contract.status != 'dismissed' && c.contract.status != 'cancelled')
                      .toList()
                    ..sort(
                      (a, b) =>
                          a.transfer == b.transfer ? b.monthlyMinor.compareTo(a.monthlyMinor) : (a.transfer ? 1 : -1),
                    );
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  FeaturedCard(
                    child: Row(
                      children: [
                        Expanded(child: _Figure(l.expenses, -data.monthlyExpensesMinor, data.targetCurrency)),
                        Expanded(child: _Figure(l.income, data.monthlyIncomeMinor, data.targetCurrency)),
                        Text(l.perMonth, style: context.text.bodySmall),
                      ],
                    ),
                  ),
                  if (data.missingCurrencies.isNotEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Text(l.viewMissing(data.missingCurrencies.join(', ')), style: context.text.bodySmall),
                    ),
                  const SizedBox(height: 14),
                  if (list.isEmpty)
                    EmptyState(icon: Icons.description_outlined, title: l.noData)
                  else
                    SectionCard(
                      children: [
                        for (final c in list)
                          Padding(
                            padding: const EdgeInsets.symmetric(vertical: 10),
                            child: Row(
                              children: [
                                TxIcon.forContract(c.contract, category: asCategory(c.category)),
                                const SizedBox(width: 12),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        c.contract.name,
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: context.text.titleSmall,
                                      ),
                                      SourceLabel(sources[c.sourceId], suffix: c.transfer ? l.txTransfer : ''),
                                    ],
                                  ),
                                ),
                                const SizedBox(width: 8),
                                Column(
                                  crossAxisAlignment: CrossAxisAlignment.end,
                                  children: [
                                    AmountText(c.monthlyMinor, data.targetCurrency),
                                    Text(l.perMonth, style: context.text.bodySmall),
                                  ],
                                ),
                              ],
                            ),
                          ),
                      ],
                    ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }
}

class ViewAnalyticsScreen extends ConsumerWidget {
  const ViewAnalyticsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    return _ViewPage(
      title: l.navAnalytics,
      slivers: [
        SliverBox(
          AsyncBody(
            value: ref.watch(viewSummaryProvider),
            onRetry: () => refreshViews(ref),
            builder: (s) {
              final cur = s.view.targetCurrency;
              final byMonth = {for (final m in s.monthly) m.month: m};
              final points = balanceSeries(s.balanceHistory, s.monthly, cur);
              final month = monthKey(AppClock.now());
              final spend = s.byCategory.where((c) => c.month == month).toList()
                ..sort((a, b) => b.outflowMinor.compareTo(a.outflowMinor));
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  GlassCard(
                    child: CashflowChart(
                      currency: cur,
                      bars: [
                        for (final m in monthList(6, AppClock.now()))
                          CashflowBar(
                            label: monthLabel(m, loc),
                            income: byMonth[m]?.inflowMinor ?? 0,
                            expense: byMonth[m]?.outflowMinor ?? 0,
                          ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 14),
                  if (points.length > 1) ...[
                    GlassCard(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(l.viewOverTime, style: context.text.titleSmall),
                          const SizedBox(height: 10),
                          TrendChart(
                            currency: cur,
                            points: [
                              for (final p in points)
                                TrendPoint(
                                  DateFormat('MMM', loc).format(parseMonth(p.month)),
                                  p.minor,
                                  '${DateFormat('MMMM y', loc).format(parseMonth(p.month))}: ${Money.format(p.minor, cur, loc)}',
                                ),
                            ],
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 14),
                  ],
                  SectionCard(
                    title: l.viewTopCategories,
                    children: [
                      if (spend.isEmpty)
                        Padding(padding: const EdgeInsets.symmetric(vertical: 12), child: Text(l.noData)),
                      for (final c in spend.take(10))
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 10),
                          child: Row(
                            children: [
                              Expanded(
                                child: Text(
                                  c.categoryId == null ? l.txUncategorized : categoryText(context, c.categoryName),
                                ),
                              ),
                              AmountText(c.outflowMinor, cur),
                            ],
                          ),
                        ),
                    ],
                  ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }
}

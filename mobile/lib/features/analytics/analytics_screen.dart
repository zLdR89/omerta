import 'package:go_router/go_router.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/cashflow_chart.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/top_bar.dart';
import '../../core/clock.dart';
import '../../data/account_view.dart';
import '../../data/analytics_math.dart';
import '../../data/wealth.dart';
import '../../ui/trend_chart.dart';
import '../../core/user_prefs.dart';
import 'budget_sheet.dart';

/// Period size of the analysis in months (1/3/6/12), stored per user like on the web.
final analysisPeriodProvider = NotifierProvider<AnalysisPeriod, int>(AnalysisPeriod.new);

class AnalysisPeriod extends Notifier<int> {
  static const _key = 'analytics.period';

  @override
  int build() {
    final v = ref.watch(userPrefsProvider.select((p) => p[_key]));
    return v is num && analysisPeriods.contains(v.toInt()) ? v.toInt() : 1;
  }

  void set(int size) => ref.read(userPrefsProvider.notifier).set(_key, size);
}

/// How many periods back from the running one (0 = current).
final analysisOffsetProvider = NotifierProvider<AnalysisOffset, int>(AnalysisOffset.new);

class AnalysisOffset extends Notifier<int> {
  @override
  int build() {
    ref.watch(analysisPeriodProvider);
    return 0;
  }

  void step(int by) => state = (state + by).clamp(0, 1 << 20);
}

/// Category chosen for the trend chart (null = automatic).
final _trendKeyProvider = NotifierProvider<_TrendKey, String?>(_TrendKey.new);

class _TrendKey extends Notifier<String?> {
  @override
  String? build() => null;
  void set(String? k) => state = k;
}

class AnalyticsScreen extends ConsumerStatefulWidget {
  const AnalyticsScreen({super.key});

  @override
  ConsumerState<AnalyticsScreen> createState() => _AnalyticsScreenState();
}

class _AnalyticsScreenState extends ConsumerState<AnalyticsScreen> {
  final _trendKey = GlobalKey();

  void _showTrend(String key) {
    ref.read(_trendKeyProvider.notifier).set(key);
    final ctx = _trendKey.currentContext;
    if (ctx != null) Scrollable.ensureVisible(ctx, duration: const Duration(milliseconds: 300), alignment: 0.05);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final loc = context.localeTag;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final cashflow = ref.watch(cashflowProvider);
    final size = ref.watch(analysisPeriodProvider);
    final offset = ref.watch(analysisOffsetProvider);
    final person = ref.watch(personFilterProvider);
    final now = AppClock.now();
    final months = periodWindow(size, offset, now);
    final label = size == 1
        ? _monthLong(months.first, loc)
        : '${DateFormat('MMM yy', loc).format(_monthDate(months.first))} – ${DateFormat('MMM yy', loc).format(_monthDate(months.last))}';
    final wide = MediaQuery.sizeOf(context).width >= 840;

    final periodControl = GlassCard(
      padding: const EdgeInsets.fromLTRB(10, 10, 10, 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SegmentedButton<int>(
            showSelectedIcon: false,
            segments: [for (final p in analysisPeriods) ButtonSegment(value: p, label: Text(l.analysisPeriodShort(p)))],
            selected: {size},
            onSelectionChanged: (v) {
              Haptics.selection();
              ref.read(analysisPeriodProvider.notifier).set(v.first);
            },
          ),
          Row(
            children: [
              IconButton(
                tooltip: l.analysisPrevPeriod,
                onPressed: canStepBack(size, offset, now)
                    ? () {
                        Haptics.selection();
                        ref.read(analysisOffsetProvider.notifier).step(1);
                      }
                    : null,
                icon: const Icon(Icons.chevron_left_rounded),
              ),
              Expanded(
                child: Text(label, textAlign: TextAlign.center, style: context.text.titleSmall),
              ),
              IconButton(
                tooltip: l.analysisNextPeriod,
                onPressed: offset > 0
                    ? () {
                        Haptics.selection();
                        ref.read(analysisOffsetProvider.notifier).step(-1);
                      }
                    : null,
                icon: const Icon(Icons.chevron_right_rounded),
              ),
            ],
          ),
        ],
      ),
    );

    Widget tile(String title, Widget value, {Widget? caption}) => Expanded(
      child: GlassCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Overline(title, size: 10),
            const SizedBox(height: 6),
            value,
            if (caption != null) ...[const SizedBox(height: 4), caption],
          ],
        ),
      ),
    );

    final body = AsyncBody<GetCashflowAnalyticsResponse>(
      value: cashflow,
      onRetry: () => ref.invalidate(cashflowProvider),
      builder: (cf) {
        final totals = periodTotals(cf.monthly, cur, months);
        final chartMonths = periodWindow(size < 6 ? 6 : size, 0, _monthDate(months.last));
        final inWindow = months.toSet();
        final byMonth = {
          for (final m in cf.monthly)
            if (m.currency == cur) m.month: m,
        };
        final hasData = chartMonths.any((m) => byMonth[m] != null);
        final pieces = <Widget>[
          IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                tile(l.income, AmountText(totals.inflow, cur, size: 17, color: context.tokens.positive)),
                const SizedBox(width: 8),
                tile(l.expenses, AmountText(-totals.outflow, cur, size: 17, color: context.tokens.critical)),
              ],
            ),
          ),
          const SizedBox(height: 8),
          IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                tile(
                  l.analysisNet,
                  AmountText(totals.net, cur, size: 17, signed: true, colorize: true),
                  caption: Text(
                    totals.savingsRateBps == null
                        ? '${l.savingsRate} –'
                        : '${l.savingsRate} ${Money.percentFromBasisPoints(totals.savingsRateBps!, loc)}',
                    style: context.text.bodySmall,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 14),
          _AveragesCard(cf: cf, months: months),
          const SizedBox(height: 14),
          GlassCard(
            child: !hasData
                ? EmptyState(icon: Icons.bar_chart_rounded, title: l.noData)
                : CashflowChart(
                    currency: cur,
                    bars: [
                      for (final m in chartMonths)
                        CashflowBar(
                          label: monthLabel(m, loc),
                          income: byMonth[m]?.inflowMinor.abs() ?? 0,
                          expense: byMonth[m]?.outflowMinor.abs() ?? 0,
                          active: inWindow.contains(m),
                        ),
                    ],
                  ),
          ),
          const SizedBox(height: 14),
          _WealthCard(cf: cf, upTo: months.last),
        ];
        final second = <Widget>[
          _CategoriesCard(cf: cf, months: months, onPick: _showTrend),
          const SizedBox(height: 14),
          KeyedSubtree(
            key: _trendKey,
            child: _CategoryTrendCard(cf: cf, end: months.last, size: size),
          ),
          const SizedBox(height: 14),
          const _BudgetsCard(),
          if (person == null) ...[const SizedBox(height: 14), _PeriodPersonsCard(from: months.first, to: months.last)],
        ];
        if (wide) {
          return Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: pieces),
              ),
              const SizedBox(width: 16),
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: second),
              ),
            ],
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [...pieces, const SizedBox(height: 14), ...second],
        );
      },
    );

    return OmertaPage(
      title: l.navAnalytics,
      topBar: const MobileTopBar(),
      onRefresh: () async => refreshWorkspaceData(ref),
      maxContentWidth: 1180,
      slivers: [SliverBox(periodControl), SliverBox(body)],
    );
  }
}

class _BudgetsCard extends ConsumerWidget {
  const _BudgetsCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final statuses = ref.watch(budgetStatusProvider);
    final access = ref.watch(accessProvider);
    if (access.isShare) return const SizedBox.shrink();
    return SectionCard(
      title: l.analysisBudgetsCurrent,
      trailing: access.edit ? TextButton(onPressed: () => showBudgetEditor(context), child: Text(l.edit)) : null,
      children: [
        AsyncBody<List<BudgetStatus>>(
          value: statuses,
          onRetry: () => ref.invalidate(budgetStatusProvider),
          loading: const SkeletonList(rows: 3),
          builder: (list) => list.isEmpty
              ? EmptyState(icon: Icons.savings_outlined, title: l.budgetNone, message: l.budgetNoneHint)
              : Column(children: [for (final b in list) _BudgetRow(b: b)]),
        ),
      ],
    );
  }
}

class _BudgetRow extends StatelessWidget {
  const _BudgetRow({required this.b});
  final BudgetStatus b;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final tone = switch (b.status) {
      'exceeded' => Tone.critical,
      'warning' => Tone.warning,
      _ => Tone.positive,
    };
    final loc = context.localeTag;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  categoryText(context, b.categoryName),
                  style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
              ),
              Text.rich(
                TextSpan(
                  children: [
                    TextSpan(text: Money.format(b.spentMinor, b.currency, loc), style: dataStyle(context, size: 13)),
                    TextSpan(
                      text: ' / ${Money.format(b.limitMinor, b.currency, loc, compact: true)}',
                      style: dataStyle(
                        context,
                        size: 12,
                        weight: FontWeight.w500,
                        color: context.colors.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          ProgressMeter(value: b.limitMinor == 0 ? 0 : b.spentMinor / b.limitMinor, tone: tone),
          if (b.status != 'ok') ...[
            const SizedBox(height: 6),
            Row(
              children: [
                Icon(
                  b.status == 'exceeded' ? Icons.error_outline_rounded : Icons.warning_amber_rounded,
                  size: 14,
                  color: tone.ink(context),
                ),
                const SizedBox(width: 4),
                Text(
                  b.status == 'exceeded'
                      ? l.budgetExceeded(Money.percent(b.percentUsed, loc))
                      : l.budgetWarning(Money.percent(b.percentUsed, loc)),
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: tone.ink(context)),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _CategoriesCard extends ConsumerWidget {
  const _CategoriesCard({required this.cf, required this.months, required this.onPick});
  final GetCashflowAnalyticsResponse cf;
  final List<String> months;
  final ValueChanged<String> onPick;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final cats = periodCategories(cf.byCategory, cur, months);
    final max = cats.isEmpty ? 0 : cats.first.total;
    return SectionCard(
      title: l.spendingByCategory,
      children: [
        if (cats.isEmpty)
          EmptyState(icon: Icons.pie_chart_outline_rounded, title: l.noData)
        else
          for (final c in cats.take(8))
            InkWell(
              borderRadius: BorderRadius.circular(10),
              onTap: () {
                Haptics.selection();
                onPick(c.key);
              },
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 2),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            c.key == uncategorisedKey || c.name.isEmpty
                                ? l.txUncategorized
                                : categoryText(context, c.name),
                            style: context.text.bodyMedium,
                          ),
                        ),
                        AmountText(c.total, cur, size: 13),
                        Icon(Icons.chevron_right_rounded, size: 18, color: context.colors.onSurfaceVariant),
                      ],
                    ),
                    const SizedBox(height: 6),
                    ProgressMeter(value: max == 0 ? 0 : c.total / max, height: 6),
                  ],
                ),
              ),
            ),
      ],
    );
  }
}

/// Income and spending per person inside the period (shown without a person filter).
class _PeriodPersonsCard extends ConsumerWidget {
  const _PeriodPersonsCard({required this.from, required this.to});
  final String from;
  final String to;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final start = '$from-01';
    final endDay = DateTime(int.parse(to.substring(0, 4)), int.parse(to.substring(5, 7)) + 1, 0);
    final end = '$to-${endDay.day.toString().padLeft(2, '0')}';
    final people = (ref.watch(periodPersonsProvider((start, end))).value ?? const <PersonCashflow>[])
        .where((p) => p.currency == cur)
        .toList();
    if (people.length < 2) return const SizedBox.shrink();
    return _PersonsCard(people: people);
  }
}

class _PersonsCard extends StatelessWidget {
  const _PersonsCard({required this.people});
  final List<PersonCashflow> people;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return SectionCard(
      title: l.cashflowByPerson,
      children: [
        for (final p in people)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 10),
            child: Row(
              children: [
                InitialBadge(
                  InitialBadge.initialOf(p.personName),
                  size: 34,
                  circle: true,
                  tone: p.isShared ? Tone.info : Tone.brass,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(p.personName, style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600)),
                      Text(l.txCount(p.txCount), style: context.text.bodySmall),
                    ],
                  ),
                ),
                AmountText(p.netMinor, p.currency, signed: true, colorize: true),
              ],
            ),
          ),
      ],
    );
  }
}

DateTime _monthDate(String key) => DateTime(int.parse(key.substring(0, 4)), int.parse(key.substring(5, 7)));

String _monthLong(String key, String loc) => DateFormat('MMMM yyyy', loc).format(_monthDate(key));

/// Averages over complete months and the emergency fund.
class _AveragesCard extends ConsumerWidget {
  const _AveragesCard({required this.cf, required this.months});
  final GetCashflowAnalyticsResponse cf;
  final List<String> months;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final now = AppClock.now();
    final a = periodAverages(cf.monthly, cur, months, now);
    final nw = ref.watch(netWorthProvider).value;
    final own = nw?.netWorth.where((n) => n.currency == cur).firstOrNull;
    final cash = nw?.consolidated?.cashBalanceMinor ?? own?.cashBalanceMinor ?? 0;
    final avgOut = avgMonthlyOutflow(cf.monthly, cur, now);
    final fund = emergencyFundTenths(cash, avgOut);
    Widget tile(String label, Widget value, String caption, {IconData? icon}) => Expanded(
      child: GlassCard(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Overline(label, size: 10),
            const SizedBox(height: 6),
            value,
            const SizedBox(height: 4),
            Text(caption, style: context.text.bodySmall, maxLines: 2),
          ],
        ),
      ),
    );
    final basis = l.analyticsAvgBasis(a.months);
    return Column(
      children: [
        IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              tile(l.analyticsAvgIncome, AmountText(a.inflow, cur, size: 18, weight: FontWeight.w700), basis),
              const SizedBox(width: 10),
              tile(l.analyticsAvgSpending, AmountText(a.outflow, cur, size: 18, weight: FontWeight.w700), basis),
            ],
          ),
        ),
        const SizedBox(height: 10),
        IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              tile(
                l.analyticsLeftPerMonth,
                AmountText(a.net, cur, size: 18, weight: FontWeight.w700, signed: true, colorize: true),
                a.savingsRateBps == null
                    ? '–'
                    : '${l.savingsRate} ${Money.percentFromBasisPoints(a.savingsRateBps!, loc)}',
              ),
              const SizedBox(width: 10),
              tile(
                l.dashEmergencyFund,
                Text(
                  fund == null ? '–' : l.dashEmergencyMonths(Money.tenths(fund, loc)),
                  style: dataStyle(
                    context,
                    size: 18,
                    weight: FontWeight.w700,
                    color: fund != null && emergencyFundLow(fund) ? context.tokens.warning : null,
                  ),
                ),
                fund == null
                    ? l.dashEmergencyNoData
                    : l.dashEmergencyCaption(Money.format(avgOut, cur, loc, compact: true)),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

/// Balances at each month end plus today's depot, and where the money sits now.
class _WealthCard extends ConsumerWidget {
  const _WealthCard({required this.cf, required this.upTo});
  final GetCashflowAnalyticsResponse cf;

  /// Last month of the selected period; the line ends there.
  final String upTo;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final nw = ref.watch(netWorthProvider).value;
    final own = nw?.netWorth.where((n) => n.currency == cur).firstOrNull;
    final depot = own?.portfolioMarketMinor ?? 0;
    final accounts = ref.watch(accountsProvider).value ?? const <Account>[];
    final series = balanceSeries(
      cf.balanceHistory,
      cf.monthly,
      cur,
    ).where((p) => p.month.compareTo(upTo) <= 0).toList();
    final split = wealthSplit(accounts, cur, depot);
    final total = split.values.fold<int>(0, (s, v) => s + v);
    final colors = seriesColors(context);
    return SectionCard(
      title: l.analyticsWealthOverTime,
      // The depot has its own page (under More), as on the desktop.
      trailing: ref.watch(accessProvider).isShare
          ? null
          : TextButton.icon(
              onPressed: () => context.push('/open/portfolio'),
              iconAlignment: IconAlignment.end,
              icon: const Icon(Icons.chevron_right_rounded, size: 18),
              label: Text(l.portfolioDepot),
            ),
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (series.length < 2)
                EmptyState(icon: Icons.show_chart_rounded, title: l.noData)
              else ...[
                Text(
                  l.analyticsSince(
                    Money.format(series.last.minor - series.first.minor, cur, loc, signed: true),
                    _monthLong(series.first.month, loc),
                  ),
                  style: context.text.bodySmall,
                ),
                const SizedBox(height: 10),
                TrendChart(
                  currency: cur,
                  points: [
                    for (final p in series)
                      TrendPoint(
                        DateFormat('MMM', loc).format(_monthDate(p.month)),
                        p.minor + depot,
                        '${_monthLong(p.month, loc)}: ${Money.format(p.minor + depot, cur, loc)}',
                      ),
                  ],
                ),
              ],
              const SizedBox(height: 18),
              Overline(l.analyticsWealthSplit),
              const SizedBox(height: 6),
              AmountText(total, cur, size: 20, weight: FontWeight.w700),
              const SizedBox(height: 10),
              StackBar(
                parts: [for (final (i, p) in AccountPurpose.values.indexed) (minor: split[p]!, color: colors[i])],
              ),
              const SizedBox(height: 10),
              for (final (i, p) in AccountPurpose.values.indexed)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  child: Row(
                    children: [
                      Container(
                        width: 10,
                        height: 10,
                        decoration: BoxDecoration(color: colors[i], borderRadius: BorderRadius.circular(2)),
                      ),
                      const SizedBox(width: 8),
                      Expanded(child: Text(l.accountPurpose(p.name), style: context.text.bodyMedium)),
                      AmountText(split[p]!, cur),
                      SizedBox(
                        width: 44,
                        child: Text(
                          total > 0 && split[p]! > 0 ? '${(split[p]! * 100 / total).round()} %' : '–',
                          textAlign: TextAlign.end,
                          style: dataStyle(context, size: 11, color: context.colors.onSurfaceVariant),
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

/// One category per month with its average; housing first when there is one.
class _CategoryTrendCard extends ConsumerWidget {
  const _CategoryTrendCard({required this.cf, required this.end, required this.size});
  final GetCashflowAnalyticsResponse cf;

  /// Last month shown and the period size (at least six months are shown).
  final String end;
  final int size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final widget = this;
    final picked = ref.watch(_trendKeyProvider);
    final l = context.l10n;
    final loc = context.localeTag;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final ranked = topCategories(widget.cf.byCategory, cur);
    if (ranked.isEmpty) return const SizedBox.shrink();
    String name(({String key, String name, int total}) c) =>
        c.key == uncategorisedKey || c.name.isEmpty ? l.txUncategorized : categoryText(context, c.name);
    final key = ranked.any((c) => c.key == picked)
        ? picked!
        : (ranked.where((c) => RegExp('housing|wohnen|miete', caseSensitive: false).hasMatch(c.name)).firstOrNull ??
                  ranked.first)
              .key;
    final now = AppClock.now();
    final months = periodWindow(size < 6 ? 6 : size, 0, _monthDate(end));
    final series = categorySeries(widget.cf.byCategory, cur, key, months);
    final done = series.where((p) => p.month.compareTo(monthKey(now)) < 0).toList();
    final avg = done.isEmpty ? 0 : (done.fold<int>(0, (s, p) => s + p.minor) / done.length).round();
    final top = series.fold(series.first, (b, p) => p.minor > b.minor ? p : b);
    Widget stat(String label, int v) => Expanded(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: context.text.bodySmall, maxLines: 1, overflow: TextOverflow.ellipsis),
          const SizedBox(height: 2),
          AmountText(v, cur, size: 15),
        ],
      ),
    );
    return SectionCard(
      title: l.analyticsCategoryTrend,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(
                height: 40,
                child: ListView(
                  scrollDirection: Axis.horizontal,
                  children: [
                    for (final c in ranked.take(8))
                      Padding(
                        padding: const EdgeInsets.only(right: 8),
                        child: ChoiceChip(
                          label: Text(name(c)),
                          selected: c.key == key,
                          showCheckmark: false,
                          onSelected: (_) {
                            Haptics.selection();
                            ref.read(_trendKeyProvider.notifier).set(c.key);
                          },
                        ),
                      ),
                  ],
                ),
              ),
              const SizedBox(height: 14),
              Row(
                children: [
                  stat(l.analyticsAvgPerMonth, avg),
                  stat(l.analyticsThisMonth, series.last.minor),
                  stat(l.analyticsHighestMonth, top.minor),
                ],
              ),
              const SizedBox(height: 14),
              TrendChart(
                bars: true,
                currency: cur,
                average: avg,
                points: [
                  for (final p in series)
                    TrendPoint(
                      DateFormat('MMM', loc).format(_monthDate(p.month)),
                      p.minor,
                      '${_monthLong(p.month, loc)}: ${Money.format(p.minor, cur, loc)}',
                    ),
                ],
              ),
            ],
          ),
        ),
      ],
    );
  }
}

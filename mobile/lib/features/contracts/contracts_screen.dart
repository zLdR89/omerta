import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/clock.dart';
import '../../core/format.dart';
import '../../core/layout_prefs.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/top_bar.dart';
import '../../ui/tx_icon.dart';
import 'contract_math.dart';
import 'contract_sheet.dart';
import 'price_alert_card.dart';

class ContractsScreen extends ConsumerWidget {
  const ContractsScreen({super.key});

  Future<void> _create(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final body = await showContractForm(context);
    if (body == null || !context.mounted) return;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final r = await runAdmin(
      context,
      ref,
      title: l.contractNew,
      subject: body.name,
      action: () => api.createContract(ws.id, body: body),
    );
    if (r != null) ref.invalidate(contractsProvider);
  }

  Future<void> _detect(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final r = await runAdmin(context, ref, title: l.contractDetect, action: () => api.detectContracts(ws.id));
    if (r == null) return;
    ref.invalidate(contractsProvider);
    ref.invalidate(priceIncreasesProvider);
    if (context.mounted) toast(context, l.contractDetected(r.newlySaved.length, r.priceIncreases.length));
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final contracts = ref.watch(contractsProvider);
    final alerts = ref.watch(priceIncreasesProvider).value ?? const <PriceIncreaseAlert>[];
    final dismissed = ref.watch(dismissedAlertsProvider);
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    return OmertaPage(
      title: l.navContracts,
      topBar: const MobileTopBar(),
      onRefresh: () async {
        ref.invalidate(contractsProvider);
        ref.invalidate(priceIncreasesProvider);
      },
      actions: [
        if (ref.watch(accessProvider).edit) ...[
          IconButton(
            tooltip: l.contractDetect,
            onPressed: () => _detect(context, ref),
            icon: const Icon(Icons.auto_fix_high_outlined),
          ),
          IconButton(
            tooltip: l.contractNew,
            onPressed: () => _create(context, ref),
            icon: const Icon(Icons.add_rounded),
          ),
        ],
      ],
      slivers: [
        SliverToBoxAdapter(
          child: AsyncBody<List<Contract>>(
            value: contracts,
            onRetry: () => ref.invalidate(contractsProvider),
            builder: (list) {
              final sum = summariseContracts(list, cur);
              final loc = context.localeTag;
              final increase = alerts.where((a) => a.currency == cur).fold<int>(0, (s, a) => s + a.deltaMinor) * 12;
              final visibleAlerts = alerts.where((a) => !dismissed.contains(alertKey(a))).toList();
              final groups = groupContracts(list);
              final counted = list.where(countsForTotals).where((c) => !isIncome(c)).length;
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  for (final a in visibleAlerts) ...[
                    PriceAlertCard(alert: a, contract: list.where((c) => c.id == a.contractId).firstOrNull),
                    const SizedBox(height: 12),
                  ],
                  IntrinsicHeight(
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Expanded(
                          child: _Tile(
                            label: l.contractAvgPerMonth,
                            value: AmountText(sum.monthlyCost, cur, size: 20, weight: FontWeight.w700),
                            caption: Text(
                              l.contractYearValue(Money.format(sum.yearlyCost, cur, loc), counted),
                              style: context.text.bodySmall,
                            ),
                          ),
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: sum.monthlyIncome > 0
                              ? _Tile(
                                  label: l.contractIncomePerMonth,
                                  value: AmountText(
                                    sum.monthlyIncome,
                                    cur,
                                    size: 20,
                                    weight: FontWeight.w700,
                                    signed: true,
                                    colorize: true,
                                  ),
                                  caption: Text(
                                    l.contractLeftOver(Money.format(sum.monthlyIncome - sum.monthlyCost, cur, loc)),
                                    style: context.text.bodySmall,
                                  ),
                                )
                              : _Tile(
                                  label: l.contractPerYear,
                                  value: AmountText(sum.yearlyCost, cur, size: 20, weight: FontWeight.w700),
                                  caption: increase > 0
                                      ? Text(
                                          l.contractIncreaseYear(Money.format(increase, cur, loc)),
                                          style: dataStyle(
                                            context,
                                            size: 12,
                                            weight: FontWeight.w500,
                                            color: context.tokens.warning,
                                          ),
                                        )
                                      : Text(l.contractNoIncrease, style: context.text.bodySmall),
                                ),
                        ),
                      ],
                    ),
                  ),
                  if (sum.byInterval.isNotEmpty) ...[
                    const SizedBox(height: 10),
                    Wrap(
                      spacing: 8,
                      runSpacing: 8,
                      children: [
                        for (final x in sum.byInterval)
                          Container(
                            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                            decoration: BoxDecoration(
                              borderRadius: BorderRadius.circular(10),
                              border: Border.all(color: context.tokens.hairline),
                            ),
                            child: Text.rich(
                              TextSpan(
                                style: context.text.bodySmall,
                                children: [
                                  TextSpan(text: '${l.contractGroup(x.interval)} '),
                                  TextSpan(
                                    text: Money.format(x.minor, cur, loc),
                                    style: dataStyle(context, size: 12, weight: FontWeight.w600),
                                  ),
                                  TextSpan(text: ' ${l.contractPer(x.interval == 'custom' ? 'monthly' : x.interval)}'),
                                ],
                              ),
                            ),
                          ),
                      ],
                    ),
                  ],
                  const SizedBox(height: 14),
                  if (list.isEmpty)
                    EmptyState(icon: Icons.description_outlined, title: l.contractNone, message: l.contractNoneHint)
                  else
                    for (final g in groups) ...[
                      if (g.key == 'suggestions')
                        _Suggestions(contracts: g.value)
                      else
                        _ContractGroup(groupKey: g.key, contracts: g.value),
                      const SizedBox(height: 12),
                    ],
                ],
              );
            },
          ),
        ),
      ],
    );
  }
}

/// Detected contracts that are not confirmed yet: one card each with the two
/// answers and a menu for details.
class _Suggestions extends ConsumerWidget {
  const _Suggestions({required this.contracts});
  final List<Contract> contracts;

  Future<void> _answer(BuildContext context, WidgetRef ref, Contract c, {required bool accept}) async {
    final l = context.l10n;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final body = accept
        ? requestFrom(c, detectionSource: 'manual', confidence: 100)
        : requestFrom(c, status: 'cancelled');
    final r = await runAdmin(
      context,
      ref,
      title: accept ? l.contractAccept : l.contractDismiss,
      subject: c.name,
      action: () => api.updateContract(ws.id, c.id, body: body),
    );
    if (r != null) {
      ref.invalidate(contractsProvider);
      ref.invalidate(forecastProvider);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final edit = ref.watch(accessProvider).edit;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(4, 0, 4, 8),
          child: Row(
            children: [
              Icon(Icons.auto_awesome_outlined, size: 18, color: context.tokens.info),
              const SizedBox(width: 6),
              Expanded(child: Text(l.contractGroup('suggestions'), style: context.text.titleSmall)),
              Text(l.contractCount(contracts.length), style: context.text.bodySmall),
            ],
          ),
        ),
        for (final c in contracts) ...[
          GlassCard(
            padding: const EdgeInsets.fromLTRB(14, 12, 6, 8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    TxIcon.forContract(c),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            c.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                          ),
                          Text(
                            [
                              l.contractInterval(c.interval),
                              if (c.nextDueDate != null) l.contractDue(Dates.dayMonth(c.nextDueDate!, loc)),
                              l.contractConfidence(c.confidenceScore),
                            ].join(' · '),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: context.text.bodySmall,
                          ),
                        ],
                      ),
                    ),
                    AmountText(isIncome(c) ? c.amountMinor : -c.amountMinor, c.currency, signed: true, colorize: true),
                    PopupMenuButton<String>(
                      tooltip: l.contractActions,
                      onSelected: (v) => switch (v) {
                        'details' => showContractSheet(context, c),
                        'accept' => _answer(context, ref, c, accept: true),
                        _ => _answer(context, ref, c, accept: false),
                      },
                      itemBuilder: (_) => [
                        if (edit) ...[
                          PopupMenuItem(value: 'accept', child: Text(l.contractAccept)),
                          PopupMenuItem(value: 'dismiss', child: Text(l.contractDismiss)),
                        ],
                        PopupMenuItem(value: 'details', child: Text(l.contractDetails)),
                      ],
                    ),
                  ],
                ),
                if (edit) const SizedBox(height: 6),
                if (edit)
                  Row(
                    mainAxisAlignment: MainAxisAlignment.end,
                    children: [
                      TextButton(
                        onPressed: () => _answer(context, ref, c, accept: false),
                        child: Text(l.contractDismiss),
                      ),
                      const SizedBox(width: 4),
                      FilledButton.tonal(
                        onPressed: () => _answer(context, ref, c, accept: true),
                        child: Text(l.contractAccept),
                      ),
                    ],
                  ),
              ],
            ),
          ),
          const SizedBox(height: 8),
        ],
      ],
    );
  }
}

/// One payment interval: header with the total in that interval and its monthly
/// equivalent; collapses and stays collapsed on this device.
class _ContractGroup extends ConsumerWidget {
  const _ContractGroup({required this.groupKey, required this.contracts});
  final String groupKey;
  final List<Contract> contracts;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final key = 'contracts:$groupKey';
    final closed = ref.watch(layoutPrefsProvider).isCollapsed(key);
    final cur = contracts.first.currency;
    final same = contracts.where((c) => c.currency == cur);
    final native = same.fold<int>(0, (s, c) => s + c.amountMinor);
    final monthly = same.fold<int>(0, (s, c) => s + monthlyMinor(c));
    final showNative = const {'monthly', 'quarterly', 'yearly'}.contains(groupKey);
    final income = groupKey == 'income';
    return GlassCard(
      padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
      child: Column(
        children: [
          Semantics(
            button: true,
            expanded: !closed,
            child: InkWell(
              key: ValueKey('group:$key'),
              borderRadius: BorderRadius.circular(12),
              onTap: () {
                Haptics.selection();
                ref.read(layoutPrefsProvider.notifier).toggle(key);
              },
              child: Padding(
                padding: const EdgeInsets.fromLTRB(8, 12, 10, 12),
                child: Row(
                  children: [
                    Icon(closed ? Icons.chevron_right_rounded : Icons.expand_more_rounded, size: 20),
                    const SizedBox(width: 6),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            l.contractGroup(groupKey),
                            style: context.text.titleSmall?.copyWith(fontWeight: FontWeight.w700),
                          ),
                          Text(l.contractCount(contracts.length), style: context.text.bodySmall),
                        ],
                      ),
                    ),
                    if (groupKey == 'lapsed')
                      Flexible(
                        child: Text(l.contractLapsedHint, textAlign: TextAlign.end, style: context.text.bodySmall),
                      )
                    else if (groupKey != 'inactive')
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          if (showNative)
                            Text(
                              '${Money.format(native, cur, loc)} ${l.contractPer(groupKey)}',
                              style: dataStyle(context, size: 14, weight: FontWeight.w600),
                            ),
                          if (income)
                            Text(
                              '+${Money.format(monthly, cur, loc)}${l.perMonthShort}',
                              style: dataStyle(
                                context,
                                size: 14,
                                weight: FontWeight.w600,
                                color: context.tokens.positive,
                              ),
                            )
                          else if (groupKey != 'monthly')
                            Text(
                              l.contractEquivalent(Money.format(monthly, cur, loc)),
                              style: dataStyle(context, size: 11, color: context.colors.onSurfaceVariant),
                            ),
                        ],
                      ),
                  ],
                ),
              ),
            ),
          ),
          if (!closed)
            for (final c in contracts) ...[
              Divider(height: 1, indent: 60, color: context.tokens.hairline),
              _ContractRow(contract: c),
            ],
        ],
      ),
    );
  }
}

class _Tile extends StatelessWidget {
  const _Tile({required this.label, required this.value, required this.caption});
  final String label;
  final Widget value;
  final Widget caption;

  @override
  Widget build(BuildContext context) => GlassCard(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [Overline(label, size: 10), const SizedBox(height: 6), value, const SizedBox(height: 4), caption],
    ),
  );
}

class _ContractRow extends ConsumerWidget {
  const _ContractRow({required this.contract});
  final Contract contract;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final c = contract;
    final cats = ref.watch(categoryNamesProvider);
    final deadline = cancellationDeadline(c);
    final soon =
        deadline != null && deadline.difference(AppClock.now()).inDays <= 30 && deadline.isAfter(AppClock.now());
    final meta = [
      if (c.categoryId != null && cats[c.categoryId] != null) cats[c.categoryId]!,
      if (c.providerName.isNotEmpty && c.providerName != c.name && c.categoryId == null) c.providerName,
      if (c.nextDueDate != null) l.contractDue(Dates.dayMonth(c.nextDueDate!, context.localeTag)),
      if (isSuggestion(c)) l.contractConfidence(c.confidenceScore),
    ].join(' · ');
    return InkWell(
      borderRadius: BorderRadius.circular(12),
      onTap: () => showContractSheet(context, c),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
        child: Row(
          children: [
            Opacity(opacity: c.status == 'active' && !(c.lapsed ?? false) ? 1 : 0.5, child: TxIcon.forContract(c)),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    c.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                  ),
                  const SizedBox(height: 2),
                  Text(meta, maxLines: 1, overflow: TextOverflow.ellipsis, style: context.text.bodySmall),
                  if (soon) ...[
                    const SizedBox(height: 4),
                    StatusPill(l.contractCancelUntil(Dates.dayMonth(deadline, context.localeTag)), tone: Tone.warning),
                  ],
                  if (c.status == 'paused') ...[
                    const SizedBox(height: 4),
                    StatusPill(l.contractStatus('paused'), tone: Tone.neutral),
                  ],
                ],
              ),
            ),
            const SizedBox(width: 8),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                AmountText(c.amountMinor, c.currency, color: isIncome(c) ? context.tokens.positive : null),
                Text(
                  l.contractPer(c.interval),
                  style: dataStyle(context, size: 11, weight: FontWeight.w500, color: context.colors.onSurfaceVariant),
                ),
                if (c.interval != 'monthly')
                  Text(
                    Money.format(monthlyMinor(c), c.currency, context.localeTag) + l.perMonthShort,
                    style: dataStyle(
                      context,
                      size: 11,
                      weight: FontWeight.w500,
                      color: context.colors.onSurfaceVariant,
                    ),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

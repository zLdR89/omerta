import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/clock.dart';

import '../../api/generated/client.dart';
import '../../api/generated/models.dart';
import '../../core/format.dart';
import '../../core/layout_prefs.dart';
import '../../core/tx_seen.dart';
import '../../data/access.dart';
import '../../data/account_view.dart';
import '../../data/wealth.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../contracts/contract_math.dart';
import '../settings/move_account.dart';
import '../transactions/tx_common.dart';
import '../../core/api.dart';
import '../../ui/access_banner.dart';
import '../../ui/admin.dart';
import '../../ui/bank_avatar.dart';
import '../../ui/sheets.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/top_bar.dart';
import '../../ui/tx_icon.dart';
import '../contracts/price_alert_card.dart';

class DashboardScreen extends ConsumerWidget {
  const DashboardScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final ws = ref.watch(activeWorkspaceProvider);
    final workspaces = ref.watch(workspacesProvider);
    if (ws == null) {
      return Scaffold(
        body: SafeArea(
          child: AsyncBody(
            value: workspaces,
            onRetry: () => ref.invalidate(workspaceListProvider),
            builder: (_) => EmptyState(icon: Icons.folder_off_outlined, title: l.workspaceNone),
          ),
        ),
      );
    }
    final alerts = ref.watch(priceIncreasesProvider).value ?? const <PriceIncreaseAlert>[];
    final dismissed = ref.watch(dismissedAlertsProvider);
    final contracts = ref.watch(contractsProvider).value ?? const <Contract>[];
    final topBar = MobileTopBar(
      extraAction: TopBarIconButton(
        icon: Icons.dashboard_customize_outlined,
        label: l.dashCustomize,
        onTap: () => showDashboardCustomizer(context),
      ),
    );
    final wide = MediaQuery.sizeOf(context).width >= 840;
    final now = AppClock.now();
    final access = ref.watch(accessProvider);
    final consent = !access.manage
        ? const <Connection>[]
        : (ref.watch(connectionsProvider).value ?? const <Connection>[])
              .where(
                (c) =>
                    c.status == 'error' ||
                    (c.consentExpiresAt != null && c.consentExpiresAt!.difference(now).inDays <= 14),
              )
              .toList();
    final layout = ref.watch(layoutPrefsProvider);
    List<Widget> section(String id) => switch (id) {
      'notices' => [
        for (final c in consent.take(2)) _ConsentBanner(connection: c),
        for (final a in alerts.where((a) => !dismissed.contains(alertKey(a))).take(2))
          PriceAlertCard(alert: a, contract: contracts.where((c) => c.id == a.contractId).firstOrNull),
      ],
      'free' => [const _FreeToSpendCard()],
      'kpis' => [const _KpiGrid()],
      'budgets' => [const _BudgetsCard()],
      'accounts' => [const _AccountsCard()],
      'upcoming' => [const _UpcomingCard()],
      'recent' => [const _RecentCard()],
      _ => const <Widget>[],
    };
    // On wide screens the first four default sections fill the left column, the rest the right one.
    const leftIds = {'notices', 'free', 'kpis', 'budgets'};
    final shown = layout.dashOrder.where((id) => !layout.dashHidden.contains(id)).toList();
    final left = <Widget>[for (final id in shown.where(leftIds.contains)) ...section(id)];
    final right = <Widget>[for (final id in shown.where((id) => !leftIds.contains(id))) ...section(id)];
    final single = <Widget>[for (final id in shown) ...section(id)];
    List<Widget> spaced(List<Widget> ws) => [
      for (final w in ws) Padding(padding: const EdgeInsets.only(bottom: 14), child: w),
    ];
    return OmertaPage(
      title: l.navDashboard,
      topBar: topBar,
      showTitle: false,
      glow: true,
      onRefresh: () => triggerWorkspaceSync(context, ref),
      maxContentWidth: 1180,
      slivers: [
        const SliverGap(14),
        if (access.isShare || access.readOnly) const SliverBox(AccessBanner()),
        if (wide)
          SliverToBoxAdapter(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(child: Column(children: spaced(left))),
                const SizedBox(width: 16),
                Expanded(child: Column(children: spaced(right))),
              ],
            ),
          )
        else
          SliverList.list(children: spaced(single)),
      ],
    );
  }
}

class _FreeToSpendCard extends ConsumerWidget {
  const _FreeToSpendCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final forecast = ref.watch(forecastProvider);
    final horizon = ref.watch(horizonProvider);
    final cashflow = ref.watch(cashflowProvider).value;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final now = AppClock.now();
    final days = horizonDays(horizon, now);
    final until = now.add(Duration(days: days - 1));
    final thisMonth = '${now.year}-${now.month.toString().padLeft(2, '0')}';
    final spent =
        cashflow?.monthly
            .where((m) => m.month == thisMonth && m.currency == cur)
            .fold<int>(0, (s, m) => s + m.outflowMinor.abs()) ??
        0;
    return FeaturedCard(
      child: AsyncBody<CashflowForecast?>(
        value: forecast,
        onRetry: () => ref.invalidate(forecastProvider),
        loading: const SizedBox(height: 180, child: Center(child: BrandSpinner(size: 40))),
        builder: (f) {
          final free = f?.freeToSpendMinor ?? 0;
          final fixed = f?.upcomingFixedMinor ?? 0;
          final total = spent + (free > 0 ? free : 0);
          final ratio = total == 0 ? 0.0 : spent / total;
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Expanded(child: Overline(l.dashFreeUntil(Dates.shortDay(until, context.localeTag)))),
                  StatusPill(l.daysCount(days), tone: free >= 0 ? Tone.positive : Tone.critical),
                ],
              ),
              const SizedBox(height: 12),
              HeroAmount(free, f?.currency ?? cur),
              const SizedBox(height: 14),
              ProgressMeter(value: ratio, gradient: true),
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: _Caption(label: l.dashSpent, minor: spent, currency: cur),
                  ),
                  _Caption(label: l.dashFixedOpen, minor: fixed.abs(), currency: cur),
                ],
              ),
            ],
          );
        },
      ),
    );
  }
}

class _Caption extends StatelessWidget {
  const _Caption({required this.label, required this.minor, required this.currency});
  final String label;
  final int minor;
  final String currency;

  @override
  Widget build(BuildContext context) => Text.rich(
    TextSpan(
      style: context.text.bodySmall,
      children: [
        TextSpan(text: '$label '),
        TextSpan(
          text: Money.format(minor, currency, context.localeTag),
          style: dataStyle(context, size: 12, weight: FontWeight.w500),
        ),
      ],
    ),
  );
}

class _KpiGrid extends ConsumerWidget {
  const _KpiGrid();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final cashflow = ref.watch(dashboardCashflowProvider).value;
    final nw = ref.watch(dashboardNetWorthProvider).value;
    final person = ref.watch(personFilterProvider);
    final now = AppClock.now();
    final key = '${now.year}-${now.month.toString().padLeft(2, '0')}';
    final month = cashflow?.monthly.where((m) => m.month == key && m.currency == cur).firstOrNull;
    final net = month?.netMinor ?? 0;
    final inflow = month?.inflowMinor ?? 0;
    final savingsBp = inflow > 0 ? (net * 10000) ~/ inflow : 0;
    final own = nw?.netWorth.where((n) => n.currency == cur).firstOrNull;
    final total = nw?.consolidated?.totalNetWorthMinor ?? own?.totalNetWorthMinor ?? 0;
    final gainBp = nw?.consolidated?.portfolioGainBps ?? own?.portfolioGainBps ?? 0;
    final cashNw = nw?.consolidated?.cashBalanceMinor ?? own?.cashBalanceMinor;
    final depot = nw?.consolidated?.portfolioMarketMinor ?? own?.portfolioMarketMinor ?? 0;
    final avgOut = avgMonthlyOutflow(cashflow?.monthly ?? const [], cur, now);
    final accounts = (ref.watch(accountsProvider).value ?? const <Account>[])
        .where((a) => person == null || a.personId == person)
        .where((a) => !isDormantAccount(a, now))
        .toList();
    final cash = cashNw ?? totalBalance(accounts, cur);
    final fund = emergencyFundTenths(cash, avgOut);
    final contracts = (ref.watch(contractsProvider).value ?? const <Contract>[])
        .where((c) => countsForTotals(c) && !isIncome(c) && c.currency == cur)
        .toList();
    final fixedMonthly = contracts.fold<int>(0, (s, c) => s + monthlyMinor(c));
    Widget pair(Widget a, Widget b) => IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(child: a),
          const SizedBox(width: 10),
          Expanded(child: b),
        ],
      ),
    );
    return Column(
      children: [
        pair(
          _Kpi(
            icon: Icons.calendar_month_outlined,
            label: l.dashBalanceMonth(Dates.monthShort(now, loc)),
            value: AmountText(net, cur, size: 19, weight: FontWeight.w700, signed: true, colorize: true),
            caption: Text(
              l.dashSavingsRate(Money.percentFromBasisPoints(savingsBp, loc)),
              style: context.text.bodySmall,
            ),
            onTap: () => context.go('/analytics'),
          ),
          _Kpi(
            icon: Icons.account_balance_wallet_outlined,
            label: l.dashNetWorth,
            value: AmountText(total, cur, size: 19, weight: FontWeight.w700, compact: true),
            caption: depot > 0
                ? Text(
                    l.dashWealthSplit(
                      Money.format(cash, cur, loc, compact: true),
                      Money.format(depot, cur, loc, compact: true),
                      Money.percentFromBasisPoints(gainBp, loc, signed: true),
                    ),
                    style: context.text.bodySmall,
                  )
                : Text(l.dashAccountsCount(accounts.length), style: context.text.bodySmall),
            onTap: ref.watch(accessProvider).isShare ? null : () => context.push('/open/portfolio'),
          ),
        ),
        const SizedBox(height: 10),
        pair(
          _Kpi(
            icon: Icons.shield_outlined,
            label: l.dashEmergencyFund,
            value: Text(
              fund == null ? '—' : l.dashEmergencyMonths(Money.tenths(fund, loc)),
              style: dataStyle(
                context,
                size: 19,
                weight: FontWeight.w700,
                color: fund != null && emergencyFundLow(fund) ? context.tokens.warning : null,
              ),
            ),
            caption: Text(
              avgOut > 0 ? l.dashEmergencyCaption(Money.format(avgOut, cur, loc)) : l.dashEmergencyNoData,
              style: context.text.bodySmall,
            ),
            onTap: () => context.go('/analytics'),
          ),
          _Kpi(
            icon: Icons.autorenew_rounded,
            label: l.dashContracts,
            value: Text('${contracts.length}', style: dataStyle(context, size: 19, weight: FontWeight.w700)),
            caption: Text(l.dashContractsMonthly(Money.format(fixedMonthly, cur, loc)), style: context.text.bodySmall),
            onTap: () => context.go('/contracts'),
          ),
        ),
      ],
    );
  }
}

class _Kpi extends StatelessWidget {
  const _Kpi({required this.icon, required this.label, required this.value, required this.caption, this.onTap});
  final IconData icon;
  final String label;
  final Widget value;
  final Widget caption;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => GlassCard(
    onTap: onTap,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(child: Overline(label, size: 10)),
            const SizedBox(width: 6),
            Container(
              width: 26,
              height: 26,
              decoration: BoxDecoration(
                color: context.colors.primary.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(8),
              ),
              child: Icon(icon, size: 15, color: context.colors.primary),
            ),
          ],
        ),
        const SizedBox(height: 6),
        value,
        const SizedBox(height: 6),
        caption,
      ],
    ),
  );
}

class _AccountsCard extends ConsumerWidget {
  const _AccountsCard();

  static const _moreKey = 'accounts:__more';

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final ws = ref.watch(activeWorkspaceProvider);
    final person = ref.watch(personFilterProvider);
    final accounts = ref.watch(accountsProvider);
    final persons = ref.watch(personsProvider).value ?? const <Person>[];
    final prefs = ref.watch(layoutPrefsProvider);
    final merges = ref.watch(mergeSuggestionsProvider).value ?? const <AccountMergeSuggestion>[];
    final cur = ws?.defaultCurrency ?? 'EUR';
    final now = AppClock.now();
    final scoped = (accounts.value ?? const <Account>[]).where((a) => person == null || a.personId == person).toList();
    // Currency pockets are listed under their main account, not as accounts of their own.
    final pockets = pocketsByParent(scoped);
    final pocketIds = {
      for (final list in pockets.values)
        for (final p in list) p.id,
    };
    final listed = scoped.where((a) => !pocketIds.contains(a.id)).toList();
    final visible = listed.where((a) => !isFoldedAccount(a, now)).toList();
    final folded = listed.where((a) => isFoldedAccount(a, now)).toList();
    List<Account> withPockets(List<Account> list) => [...list, for (final a in list) ...?pockets[a.id]];
    final groups = groupAccounts(
      visible,
      prefs.accountGrouping,
      typeLabel: l.accountType,
      unknownBank: l.accountsUnknownBank,
      unassigned: l.personUnassigned,
      personName: (id) => persons.where((p) => p.id == id).firstOrNull?.name,
      purposeLabel: (p) => l.accountPurpose(p.name),
    );
    final ids = scoped.map((a) => a.id).toList();
    final mode = prefs.accountGrouping;
    final access = ref.watch(accessProvider);
    final canDrag = access.edit && (mode != AccountGrouping.none || scoped.length > 1);

    Future<void> dropInto(String id, String groupKey, String label, {String? beforeId}) async {
      final acc = scoped.where((a) => a.id == id).firstOrNull;
      final api = ref.read(apiProvider);
      if (acc == null || ws == null || api == null) return;
      final from = groups.where((g) => g.accounts.any((a) => a.id == id)).firstOrNull?.key;
      final next = beforeId == null ? ids : moveAccountBefore(ids, id, beforeId);
      String? groupName;
      String? personId;
      if (from != groupKey) {
        if (mode == AccountGrouping.purpose) groupName = groupNameForKey(acc, groupKey, label);
        if (mode == AccountGrouping.person && groupKey.startsWith('person:')) {
          personId = groupKey.substring('person:'.length);
        }
      }
      if (groupName == null && personId == null && identical(next, ids)) return;
      final ok = await runAdmin(
        context,
        ref,
        title: l.accountMoveTo(label),
        action: () async {
          if (groupName != null || personId != null) {
            await api.updateAccount(
              ws.id,
              id,
              body: AccountUpdateRequest(groupName: groupName, personId: personId),
            );
          }
          if (!identical(next, ids)) await api.reorderAccounts(ws.id, body: AccountOrderRequest(accountIds: next));
          return true;
        },
      );
      if (ok != null) {
        ref.invalidate(accountsProvider);
        refreshWorkspaceData(ref);
      }
    }

    // The portfolio sits with the investment accounts (and stays under More).
    final holdings = ref.watch(holdingsProvider).value ?? const <HoldingDetail>[];
    final nw = ref.watch(dashboardNetWorthProvider).value;
    final depotMinor =
        nw?.consolidated?.portfolioMarketMinor ??
        nw?.netWorth.where((n) => n.currency == cur).firstOrNull?.portfolioMarketMinor ??
        0;
    final Widget? depot = holdings.isEmpty
        ? null
        : InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: () => context.push('/open/portfolio'),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
              child: Row(
                children: [
                  Container(
                    width: 40,
                    height: 40,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: context.colors.primary.withValues(alpha: 0.12),
                    ),
                    child: Icon(Icons.show_chart_rounded, size: 20, color: context.colors.primary),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(l.portfolioDepot, style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600)),
                        Text(l.portfolioPositions(holdings.length), style: context.text.bodySmall),
                      ],
                    ),
                  ),
                  AmountText(depotMinor, cur, size: 15, weight: FontWeight.w700),
                  Icon(Icons.chevron_right_rounded, color: context.colors.onSurfaceVariant),
                ],
              ),
            ),
          );
    final hasInvestGroup = groups.any((g) => g.key == 'purpose:invest');

    Widget group(String key, String label, List<Account> list, {String? hint}) {
      final fullKey = key == _moreKey ? key : 'accounts:$key';
      final closed = prefs.isCollapsed(fullKey);
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (label.isNotEmpty)
            _DropZone(
              enabled: canDrag && key != _moreKey,
              onAccept: (id) => dropInto(id, key, label),
              child: _GroupHeader(
                key: ValueKey('group:$fullKey'),
                label: label,
                hint: hint,
                total: totalBalance(withPockets(list), cur),
                currency: cur,
                collapsed: closed,
                onTap: () {
                  Haptics.selection();
                  ref.read(layoutPrefsProvider.notifier).toggle(fullKey);
                },
              ),
            ),
          if (!closed && key == 'purpose:invest' && depot != null) ...[
            if (list.isNotEmpty || label.isNotEmpty) Divider(height: 1, color: context.tokens.hairline),
            depot,
          ],
          if (!closed)
            for (var i = 0; i < list.length; i++) ...[
              if (i > 0 || label.isNotEmpty) Divider(height: 1, color: context.tokens.hairline),
              _DropZone(
                enabled: canDrag && key != _moreKey,
                onAccept: (id) => dropInto(id, key, label, beforeId: list[i].id),
                rejectId: list[i].id,
                child: _DraggableAccount(
                  account: list[i],
                  enabled: canDrag && key != _moreKey,
                  child: _AccountRow(account: list[i], order: ids, folded: key == _moreKey),
                ),
              ),
              if (pockets[list[i].id] != null) _PocketRows(pockets: pockets[list[i].id]!),
            ],
        ],
      );
    }

    return SectionCard(
      title: access.isShare ? ws?.name ?? '' : l.dashAccounts(ws?.name ?? ''),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (accounts.hasValue)
            AmountText(totalBalance(withPockets(visible), cur), cur, size: 16, weight: FontWeight.w700),
          PopupMenuButton<AccountGrouping>(
            tooltip: l.accountsGroupBy,
            icon: const Icon(Icons.tune_rounded, size: 20),
            initialValue: prefs.accountGrouping,
            onSelected: (g) => ref.read(layoutPrefsProvider.notifier).setGrouping(g),
            itemBuilder: (_) => [
              for (final g in AccountGrouping.values)
                CheckedPopupMenuItem(
                  value: g,
                  checked: g == prefs.accountGrouping,
                  child: Text(switch (g) {
                    AccountGrouping.purpose => l.accountsGroupPurpose,
                    AccountGrouping.bank => l.accountsGroupBank,
                    AccountGrouping.person => l.accountsGroupPerson,
                    AccountGrouping.type => l.accountsGroupType,
                    AccountGrouping.none => l.accountsGroupNone,
                  }),
                ),
            ],
          ),
        ],
      ),
      footer: !access.manage
          ? null
          : Align(
              alignment: AlignmentDirectional.centerEnd,
              child: TextButton.icon(
                onPressed: () => context.push('/open/connections'),
                icon: const Icon(Icons.add_rounded, size: 18),
                label: Text(l.dashConnectAccount),
              ),
            ),
      children: [
        AsyncBody<List<Account>>(
          value: accounts,
          onRetry: () => ref.invalidate(accountsProvider),
          loading: const SkeletonList(rows: 3),
          builder: (_) => scoped.isEmpty
              ? EmptyState(
                  icon: Icons.account_balance_outlined,
                  title: l.dashNoAccounts,
                  message: access.manage ? l.dashNoAccountsHint : null,
                )
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (merges.isNotEmpty) _MergeBanner(count: merges.length),
                    for (var i = 0; i < groups.length; i++) ...[
                      if (i > 0) Divider(height: 1, color: context.tokens.hairline),
                      group(groups[i].key, groups[i].label, groups[i].accounts),
                    ],
                    if (mode == AccountGrouping.purpose && !hasInvestGroup && depot != null) ...[
                      Divider(height: 1, color: context.tokens.hairline),
                      group('purpose:invest', l.accountPurpose('invest'), const <Account>[]),
                    ],
                    if (folded.isNotEmpty) ...[
                      Divider(height: 1, color: context.tokens.hairline),
                      group(_moreKey, l.accountsMore(folded.length), folded, hint: l.accountsMoreHint),
                    ],
                  ],
                ),
        ),
      ],
    );
  }
}

/// Long-press an account to drag it onto another account (insert before it) or a
/// group header (move into that group).
class _DraggableAccount extends StatelessWidget {
  const _DraggableAccount({required this.account, required this.enabled, required this.child});
  final Account account;
  final bool enabled;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (!enabled) return child;
    final l = context.l10n;
    return LongPressDraggable<String>(
      data: account.id,
      hapticFeedbackOnStart: true,
      onDragStarted: Haptics.selection,
      feedback: Material(
        color: Colors.transparent,
        child: Container(
          width: 260,
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          decoration: BoxDecoration(
            color: context.colors.surfaceContainerHigh,
            borderRadius: BorderRadius.circular(14),
            boxShadow: const [BoxShadow(blurRadius: 18, color: Color(0x55000000))],
          ),
          child: Row(
            children: [
              BankAvatar(account, size: 32),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  accountTitle(account, l.accountType),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
              ),
            ],
          ),
        ),
      ),
      childWhenDragging: Opacity(opacity: 0.35, child: child),
      child: child,
    );
  }
}

class _DropZone extends StatelessWidget {
  const _DropZone({required this.enabled, required this.onAccept, required this.child, this.rejectId});
  final bool enabled;
  final void Function(String id) onAccept;
  final String? rejectId;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (!enabled) return child;
    return DragTarget<String>(
      onWillAcceptWithDetails: (d) => d.data != rejectId,
      onAcceptWithDetails: (d) => onAccept(d.data),
      builder: (context, candidates, _) => AnimatedContainer(
        duration: const Duration(milliseconds: 120),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(10),
          border: Border(
            top: BorderSide(color: candidates.isNotEmpty ? context.colors.primary : Colors.transparent, width: 2),
          ),
          color: candidates.isNotEmpty ? context.colors.primary.withValues(alpha: 0.06) : null,
        ),
        child: child,
      ),
    );
  }
}

class _GroupHeader extends StatelessWidget {
  const _GroupHeader({
    super.key,
    required this.label,
    required this.total,
    required this.currency,
    required this.collapsed,
    required this.onTap,
    this.hint,
  });
  final String label;
  final String? hint;
  final int total;
  final String currency;
  final bool collapsed;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      expanded: !collapsed,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(10),
        child: Container(
          margin: const EdgeInsets.symmetric(vertical: 4),
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
          decoration: BoxDecoration(
            color: context.tokens.raised.withValues(alpha: 0.45),
            borderRadius: BorderRadius.circular(10),
          ),
          child: Row(
            children: [
              Icon(collapsed ? Icons.chevron_right_rounded : Icons.expand_more_rounded, size: 20),
              const SizedBox(width: 6),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(label, style: context.text.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                    if (hint != null) Text(hint!, style: context.text.bodySmall),
                  ],
                ),
              ),
              AmountText(total, currency, size: 15, weight: FontWeight.w700),
            ],
          ),
        ),
      ),
    );
  }
}

class _MergeBanner extends StatelessWidget {
  const _MergeBanner({required this.count});
  final int count;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          Icon(Icons.merge_rounded, size: 20, color: context.colors.primary),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  l.accountsMergeBanner(count),
                  style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
                Text(l.accountsMergeHint, style: context.text.bodySmall),
              ],
            ),
          ),
          TextButton(onPressed: () => context.push('/open/import'), child: Text(l.accountsReview)),
        ],
      ),
    );
  }
}

class _AccountRow extends ConsumerWidget {
  const _AccountRow({required this.account, required this.order, this.folded = false});
  final Account account;
  final List<String> order;
  final bool folded;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final persons = ref.watch(personsProvider).value ?? const <Person>[];
    final person = persons.where((p) => p.id == account.personId).firstOrNull;
    final grouping = ref.watch(layoutPrefsProvider).accountGrouping;
    final title = accountTitle(account, l.accountType);
    final meta = [
      accountSubtitle(account, l.accountType, homeCurrency: cur),
      if (person != null && grouping != AccountGrouping.person) personShortLabel(person.name, person.shortName),
    ].join(' · ');
    return InkWell(
      onTap: () {
        Haptics.selection();
        context.go(Uri(path: '/transactions', queryParameters: {'account': account.id}).toString());
      },
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Row(
          children: [
            BankAvatar(account),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Text(
                          title,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                        ),
                      ),
                      if (account.hidden ?? false) ...[
                        const SizedBox(width: 4),
                        Icon(Icons.visibility_off_outlined, size: 14, color: context.colors.onSurfaceVariant),
                      ],
                      if ((account.linkedSources ?? const []).isNotEmpty) ...[
                        const SizedBox(width: 6),
                        _LinkedBadge(count: account.linkedSources!.length),
                      ],
                    ],
                  ),
                  const SizedBox(height: 2),
                  Text(meta, maxLines: 1, overflow: TextOverflow.ellipsis, style: context.text.bodySmall),
                ],
              ),
            ),
            const SizedBox(width: 8),
            AmountText(
              account.balanceMinor,
              account.currency,
              size: 15,
              weight: folded ? FontWeight.w600 : FontWeight.w700,
              color: folded ? context.colors.onSurfaceVariant : null,
            ),
            IconButton(
              tooltip: l.accountActions,
              visualDensity: VisualDensity.compact,
              icon: const Icon(Icons.more_vert_rounded, size: 20),
              onPressed: () => showAccountSheet(context, ref, account, order: order),
            ),
          ],
        ),
      ),
    );
  }
}

/// "+1 source": the account shows the bookings of linked sources (e.g. an import) too.
class _LinkedBadge extends StatelessWidget {
  const _LinkedBadge({required this.count});
  final int count;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: context.tokens.hairline),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.merge_rounded, size: 11, color: context.colors.onSurfaceVariant),
          const SizedBox(width: 2),
          Text(context.l10n.accountLinkedBadge(count), style: context.text.labelSmall),
        ],
      ),
    );
  }
}

/// Currency pockets under their main account: pockets with money always, empty ones
/// behind "+N currencies".
class _PocketRows extends StatefulWidget {
  const _PocketRows({required this.pockets});
  final List<Account> pockets;

  @override
  State<_PocketRows> createState() => _PocketRowsState();
}

class _PocketRowsState extends State<_PocketRows> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final empty = widget.pockets.where((p) => p.balanceMinor == 0).length;
    final shown = widget.pockets.where((p) => p.balanceMinor != 0 || _open).toList();
    return Padding(
      padding: const EdgeInsetsDirectional.only(start: 52),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final p in shown)
            InkWell(
              borderRadius: BorderRadius.circular(8),
              onTap: () {
                Haptics.selection();
                context.go(Uri(path: '/transactions', queryParameters: {'account': p.id}).toString());
              },
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 6),
                child: Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                      decoration: BoxDecoration(
                        color: context.colors.surfaceContainerHighest,
                        borderRadius: BorderRadius.circular(6),
                      ),
                      child: Text(p.currency, style: context.text.labelSmall?.copyWith(fontWeight: FontWeight.w700)),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        accountTitle(p, l.accountType),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: context.text.bodySmall,
                      ),
                    ),
                    AmountText(p.balanceMinor, p.currency, size: 13, weight: FontWeight.w500),
                    const SizedBox(width: 48),
                  ],
                ),
              ),
            ),
          if (empty > 0)
            TextButton.icon(
              style: TextButton.styleFrom(
                visualDensity: VisualDensity.compact,
                padding: const EdgeInsets.symmetric(horizontal: 4),
              ),
              onPressed: () => setState(() => _open = !_open),
              icon: const Icon(Icons.layers_outlined, size: 16),
              label: Text(_open ? l.accountPocketsHide : l.accountPockets(empty)),
            ),
        ],
      ),
    );
  }
}

class _UpcomingCard extends ConsumerWidget {
  const _UpcomingCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final forecast = ref.watch(forecastProvider);
    return SectionCard(
      title: l.dashUpcoming,
      trailing: TextButton(onPressed: () => context.go('/contracts'), child: Text(l.all)),
      children: [
        AsyncBody<CashflowForecast?>(
          value: forecast,
          onRetry: () => ref.invalidate(forecastProvider),
          loading: const SkeletonList(rows: 3),
          builder: (f) {
            final items = f?.upcomingObligations ?? const [];
            if (items.isEmpty) return EmptyState(icon: Icons.event_available_outlined, title: l.dashNoUpcoming);
            return Column(
              children: [
                for (var i = 0; i < items.length && i < 6; i++) ...[
                  if (i > 0) Divider(height: 1, color: context.tokens.hairline),
                  _UpcomingRow(item: items[i]),
                ],
              ],
            );
          },
        ),
      ],
    );
  }
}

class _UpcomingRow extends StatelessWidget {
  const _UpcomingRow({required this.item});
  final UpcomingObligation item;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final due = item.dueDate.toLocal();
    final today = Dates.dateOnly(AppClock.now());
    final inDays = Dates.dateOnly(due).difference(today).inDays;
    return Opacity(
      opacity: 0.72,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Row(
          children: [
            Container(
              width: 42,
              height: 42,
              decoration: BoxDecoration(color: context.tokens.raised, borderRadius: BorderRadius.circular(12)),
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Text('${due.day}', style: dataStyle(context, size: 15)),
                  Text(
                    Dates.monthShort(due, context.localeTag),
                    style: TextStyle(fontSize: 9, fontWeight: FontWeight.w700, color: context.colors.onSurfaceVariant),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.providerName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                  ),
                  const SizedBox(height: 2),
                  Text(l.inDays(inDays), style: context.text.bodySmall),
                ],
              ),
            ),
            AmountText(-item.amountMinor.abs(), item.currency, weight: FontWeight.w500, colorize: true),
          ],
        ),
      ),
    );
  }
}

/// Bank consent that expires soon or a connection in error.
class _ConsentBanner extends StatelessWidget {
  const _ConsentBanner({required this.connection});
  final Connection connection;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final t = context.tokens;
    final exp = connection.consentExpiresAt;
    final days = exp?.difference(AppClock.now()).inDays;
    final critical = connection.status == 'error' || (days != null && days < 0);
    final ink = critical ? t.critical : t.warning;
    final subtitle = connection.status == 'error'
        ? l.connectionNeedsAttention
        : (days! < 0 ? l.consentExpired : l.consentExpiresIn(days));
    return Material(
      color: critical ? t.criticalFill : t.warningFill,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: ink.withValues(alpha: 0.3)),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: () => context.push('/open/connections'),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
          child: Row(
            children: [
              Icon(Icons.account_balance_outlined, color: ink, size: 22),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(connection.name, style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w700)),
                    const SizedBox(height: 2),
                    Text(subtitle, style: context.text.bodySmall),
                  ],
                ),
              ),
              Text(
                l.consentRenew,
                style: context.text.labelLarge?.copyWith(color: context.colors.primary, fontWeight: FontWeight.w700),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Budgets of the current month, most used first.
class _BudgetsCard extends ConsumerWidget {
  const _BudgetsCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final budgets = ref.watch(dashboardBudgetsProvider);
    final list = [...?budgets.value]..sort((a, b) => b.percentUsed.compareTo(a.percentUsed));
    if (budgets.hasValue && list.isEmpty) return const SizedBox.shrink();
    return SectionCard(
      title: l.dashBudgets,
      trailing: TextButton(onPressed: () => context.go('/analytics'), child: Text(l.all)),
      children: [
        AsyncBody<List<BudgetStatus>>(
          value: budgets,
          onRetry: () => ref.invalidate(dashboardBudgetsProvider),
          loading: const SkeletonList(rows: 2),
          builder: (_) => Column(
            children: [
              for (final b in list.take(4))
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 9),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              categoryText(context, b.categoryName),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                            ),
                          ),
                          Text(
                            '${Money.format(b.spentMinor, b.currency, loc)} / ${Money.format(b.limitMinor, b.currency, loc)}',
                            style: dataStyle(context, size: 12, weight: FontWeight.w500),
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      ProgressMeter(
                        value: b.percentUsed / 100,
                        tone: switch (b.status) {
                          'exceeded' => Tone.critical,
                          'warning' => Tone.warning,
                          _ => Tone.positive,
                        },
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

/// Latest bookings with a link to the full list.
class _RecentCard extends ConsumerWidget {
  const _RecentCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final txs = ref.watch(recentTransactionsProvider);
    final categories = ref.watch(categoryNamesProvider);
    final accounts = ref.watch(accountsByIdProvider);
    final seen = ref.watch(txSeenProvider);
    return SectionCard(
      title: l.dashRecent,
      trailing: TextButton(onPressed: () => context.go('/transactions'), child: Text(l.all)),
      children: [
        AsyncBody<List<Transaction>>(
          value: txs,
          onRetry: () => ref.invalidate(recentTransactionsProvider),
          loading: const SkeletonList(rows: 3),
          builder: (list) => list.isEmpty
              ? EmptyState(icon: Icons.receipt_long_outlined, title: l.txNone)
              : Column(
                  children: [
                    for (var i = 0; i < list.length; i++) ...[
                      if (i > 0) Divider(height: 1, color: context.tokens.hairline),
                      Builder(
                        builder: (context) {
                          final tx = list[i];
                          final unread = seen?.isUnread(tx) ?? false;
                          final pending = tx.status == 'pending';
                          return InkWell(
                            onTap: () {
                              TxSeenActions.markRead(ref, tx);
                              context.go('/transactions/${tx.id}', extra: tx);
                            },
                            child: Opacity(
                              opacity: pending ? 0.72 : 1.0,
                              child: Padding(
                                padding: const EdgeInsets.symmetric(vertical: 10),
                                child: Row(
                                  children: [
                                    Stack(
                                      clipBehavior: Clip.none,
                                      children: [
                                        TxIcon(tx),
                                        if (unread)
                                          Positioned(
                                            top: -2,
                                            left: -2,
                                            child: Container(
                                              width: 8,
                                              height: 8,
                                              decoration: BoxDecoration(
                                                shape: BoxShape.circle,
                                                color: context.colors.primary,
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
                                            txTitle(context, tx),
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                                          ),
                                          const SizedBox(height: 2),
                                          Text(
                                            '${Dates.dayMonth(tx.bookingDate, loc)} · '
                                            '${txSubtitle(context, tx, categories, accounts)}',
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: context.text.bodySmall,
                                          ),
                                        ],
                                      ),
                                    ),
                                    const SizedBox(width: 8),
                                    AmountText(
                                      tx.amountMinor,
                                      tx.currency,
                                      weight: pending ? FontWeight.w500 : FontWeight.w600,
                                      signed: tx.amountMinor > 0,
                                      colorize: true,
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          );
                        },
                      ),
                    ],
                  ],
                ),
        ),
      ],
    );
  }
}

/// Account actions: rename, person, order, hide, bookings, merge.
Future<void> showAccountSheet(BuildContext context, WidgetRef ref, Account account, {List<String>? order}) {
  return showOmertaSheet<void>(
    context,
    initial: 0.7,
    detents: const [0.7, 0.94],
    builder: (ctx, scroll) => _AccountSheet(account: account, order: order, scroll: scroll),
  );
}

class _AccountSheet extends ConsumerStatefulWidget {
  const _AccountSheet({required this.account, required this.scroll, this.order});
  final Account account;
  final List<String>? order;
  final ScrollController scroll;

  @override
  ConsumerState<_AccountSheet> createState() => _AccountSheetState();
}

class _AccountSheetState extends ConsumerState<_AccountSheet> {
  late String? _person = widget.account.personId;
  late String _group = widget.account.groupName ?? '';
  late final _name = TextEditingController(text: widget.account.nickname ?? '');
  bool _saving = false;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<bool> _run<T>(String title, Future<T> Function(OmertaApi api, String ws) action) async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || _saving) return false;
    setState(() => _saving = true);
    final ok = await runAdmin(context, ref, title: title, action: () => action(api, ws.id));
    if (!mounted) return false;
    setState(() => _saving = false);
    if (ok != null) {
      ref.invalidate(accountsProvider);
      ref.invalidate(mergeSuggestionsProvider);
      refreshWorkspaceData(ref);
      return true;
    }
    return false;
  }

  Future<void> _assign(String? personId) async {
    setState(() => _person = personId);
    final ok = await _run(
      context.l10n.accountAssignPerson,
      (api, ws) => api.updateAccount(ws, widget.account.id, body: AccountUpdateRequest(personId: personId ?? '')),
    );
    if (!ok && mounted) setState(() => _person = widget.account.personId);
  }

  Future<void> _setGroup(String groupName) async {
    final before = _group;
    setState(() => _group = groupName);
    final ok = await _run(
      context.l10n.accountGroup,
      (api, ws) => api.updateAccount(ws, widget.account.id, body: AccountUpdateRequest(groupName: groupName)),
    );
    if (!ok && mounted) setState(() => _group = before);
  }

  Future<void> _newGroup() async {
    final l = context.l10n;
    final ctl = TextEditingController();
    final name = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(l.accountNewGroup),
        content: TextField(
          controller: ctl,
          autofocus: true,
          maxLength: 40,
          decoration: InputDecoration(hintText: l.accountNewGroupHint, counterText: ''),
          onSubmitted: (v) => Navigator.pop(ctx, v),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(l.cancel)),
          FilledButton(onPressed: () => Navigator.pop(ctx, ctl.text), child: Text(l.save)),
        ],
      ),
    );
    ctl.dispose();
    final n = (name ?? '').trim();
    if (n.isEmpty || n.startsWith('@')) return;
    await _setGroup(n);
  }

  Future<void> _rename() async {
    FocusScope.of(context).unfocus();
    final ok = await _run(
      context.l10n.accountRename,
      (api, ws) => api.updateAccount(ws, widget.account.id, body: AccountUpdateRequest(nickname: _name.text.trim())),
    );
    if (ok && mounted) toast(context, context.l10n.saved);
  }

  Future<void> _move(int delta) async {
    final ids = widget.order;
    if (ids == null) return;
    final next = moveAccountId(ids, widget.account.id, delta);
    if (identical(next, ids)) return;
    final ok = await _run(
      delta < 0 ? context.l10n.accountMoveUp : context.l10n.accountMoveDown,
      (api, ws) => api.reorderAccounts(ws, body: AccountOrderRequest(accountIds: next)),
    );
    if (ok && mounted) Navigator.pop(context);
  }

  Future<void> _moveWorkspace(Workspace target) async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || target.id == ws.id) return;
    if (!await confirmMove(context, ref, api, workspaceId: ws.id, accountId: widget.account.id, target: target) ||
        !mounted) {
      return;
    }
    final ok = await _run(
      context.l10n.accountMoveWorkspace,
      (api, curWs) => api.moveAccount(curWs, widget.account.id, body: MoveTargetRequest(targetWorkspaceId: target.id)),
    );
    if (ok && mounted) {
      toast(context, context.l10n.accountMoved(target.name));
      Navigator.pop(context);
    }
  }

  Future<void> _toggleHidden() async {
    final hide = !(widget.account.hidden ?? false);
    final ok = await _run(
      hide ? context.l10n.accountHide : context.l10n.accountUnhide,
      (api, ws) => api.updateAccount(ws, widget.account.id, body: AccountUpdateRequest(hidden: hide)),
    );
    if (ok && mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final loc = context.localeTag;
    final a = widget.account;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final persons = ref.watch(personsProvider).value ?? const <Person>[];
    final last = a.lastTransactionAt;
    final ids = widget.order ?? const <String>[];
    final idx = ids.indexOf(a.id);
    final hidden = a.hidden ?? false;
    final access = ref.watch(accessProvider);
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Row(
          children: [
            BankAvatar(a, size: 44),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(accountTitle(a, l.accountType), style: context.text.titleLarge),
                  Text(accountSubtitle(a, l.accountType, homeCurrency: cur), style: context.text.bodySmall),
                ],
              ),
            ),
          ],
        ),
        const SizedBox(height: 16),
        HeroAmount(a.balanceMinor, a.currency),
        const SizedBox(height: 6),
        Text(
          last == null ? l.accountNoBookings : l.accountLastBooking(Dates.short(last, loc)),
          style: context.text.bodySmall,
        ),
        const SizedBox(height: 16),
        FilledButton.icon(
          onPressed: () {
            Navigator.pop(context);
            context.go(Uri(path: '/transactions', queryParameters: {'account': a.id}).toString());
          },
          icon: const Icon(Icons.receipt_long_outlined),
          label: Text(l.accountShowBookings),
        ),
        if (access.edit) ...[
          const SizedBox(height: 24),
          Overline(l.accountRename),
          const SizedBox(height: 8),
          Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _name,
                  maxLength: 80,
                  textInputAction: TextInputAction.done,
                  onSubmitted: (_) => _rename(),
                  decoration: InputDecoration(
                    labelText: l.accountNickname,
                    hintText: accountTitle(Account.fromJson({...a.toJson(), 'nickname': ''}), l.accountType),
                    helperText: l.accountRenameHint,
                    counterText: '',
                  ),
                ),
              ),
              const SizedBox(width: 8),
              IconButton.filledTonal(
                tooltip: l.save,
                onPressed: _saving ? null : _rename,
                icon: const Icon(Icons.check_rounded),
              ),
            ],
          ),
          const SizedBox(height: 20),
          Overline(l.accountGroup),
          const SizedBox(height: 8),
          Builder(
            builder: (context) {
              final all = ref.watch(accountsProvider).value ?? const <Account>[];
              final current = Account.fromJson({...a.toJson(), 'group_name': _group});
              final purpose = accountPurpose(current);
              final custom = accountCustomGroup(current);
              final names = {...customGroupNames(all), ?custom}.toList();
              return Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final p in AccountPurpose.values)
                    ChoiceChip(
                      label: Text(l.accountPurpose(p.name)),
                      selected: purpose == p,
                      showCheckmark: false,
                      onSelected: _saving
                          ? null
                          : (_) => _setGroup(p == typePurpose(a.accountType) ? '' : '@${p.name}'),
                    ),
                  for (final g in names)
                    ChoiceChip(
                      label: Text(g),
                      selected: custom?.toLowerCase() == g.toLowerCase(),
                      showCheckmark: false,
                      onSelected: _saving ? null : (_) => _setGroup(g),
                    ),
                  ActionChip(
                    avatar: const Icon(Icons.add_rounded, size: 18),
                    label: Text(l.accountNewGroup),
                    onPressed: _saving ? null : _newGroup,
                  ),
                ],
              );
            },
          ),
          if (persons.isNotEmpty) ...[
            const SizedBox(height: 20),
            Overline(l.accountPerson),
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                ChoiceChip(
                  label: Text(l.personUnassigned),
                  selected: _person == null,
                  showCheckmark: false,
                  onSelected: _saving ? null : (_) => _assign(null),
                ),
                for (final p in persons)
                  ChoiceChip(
                    label: Text(p.name),
                    selected: _person == p.id,
                    showCheckmark: false,
                    onSelected: _saving ? null : (_) => _assign(p.id),
                  ),
              ],
            ),
          ],
          Builder(
            builder: (context) {
              // Moving needs both workspaces to be the user's own.
              final workspaces = [
                for (final w in ref.watch(workspacesProvider).value ?? const <Workspace>[])
                  if (Access.of(w).manage) w,
              ];
              final activeWsId = ref.watch(activeWorkspaceProvider)?.id;
              if (!access.manage || workspaces.length < 2) return const SizedBox.shrink();
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  const SizedBox(height: 20),
                  Overline(l.workspace),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final w in workspaces)
                        ChoiceChip(
                          label: Text(w.name),
                          selected: w.id == activeWsId,
                          showCheckmark: false,
                          onSelected: _saving ? null : (_) => _moveWorkspace(w),
                        ),
                    ],
                  ),
                ],
              );
            },
          ),
        ],
        if ((a.linkedSources ?? const []).isNotEmpty) ...[
          const SizedBox(height: 20),
          Overline(l.accountSources),
          const SizedBox(height: 4),
          Text(l.accountSourcesHint, style: context.text.bodySmall),
          const SizedBox(height: 8),
          for (final src in a.linkedSources!)
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.merge_rounded),
              title: Text(
                '${src.name} · ${src.provider == 'manual_import' ? l.accountSourceImport : l.accountSourceBank}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
              subtitle: Text(l.accountSourceLine(src.transactionCount, src.hiddenDuplicates)),
              trailing: !access.manage
                  ? null
                  : OutlinedButton(
                      onPressed: _saving
                          ? null
                          : () async {
                              final ok = await _run(l.accountUnlink, (api, ws) => api.unlinkAccount(ws, src.accountId));
                              if (ok && mounted) Navigator.pop(this.context);
                            },
                      child: Text(l.accountUnlink),
                    ),
            ),
          if (access.manage) Text(l.accountUnlinkHint, style: context.text.bodySmall),
          if (hiddenDuplicatesOf(a) > 0)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                onPressed: () {
                  Navigator.pop(context);
                  context.go(
                    Uri(path: '/transactions', queryParameters: {'account': a.id, 'duplicates': 'only'}).toString(),
                  );
                },
                icon: const Icon(Icons.layers_outlined, size: 18),
                label: Text(l.accountShowHidden),
              ),
            ),
        ],
        const SizedBox(height: 16),
        if (access.edit && idx >= 0) ...[
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.arrow_upward_rounded),
            title: Text(l.accountMoveUp),
            enabled: !_saving && idx > 0,
            onTap: () => _move(-1),
          ),
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.arrow_downward_rounded),
            title: Text(l.accountMoveDown),
            enabled: !_saving && idx < ids.length - 1,
            onTap: () => _move(1),
          ),
        ],
        if (access.edit)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: Icon(hidden ? Icons.visibility_outlined : Icons.visibility_off_outlined),
            title: Text(hidden ? l.accountUnhide : l.accountHide),
            enabled: !_saving,
            onTap: _toggleHidden,
          ),
        if (access.manage)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.merge_rounded),
            title: Text(l.accountMerge),
            onTap: () {
              Navigator.pop(context);
              context.push('/open/import');
            },
          ),
      ],
    );
  }
}

/// Order and show the overview sections; stored on this device.
Future<void> showDashboardCustomizer(BuildContext context) {
  return showOmertaSheet<void>(context, initial: 0.7, builder: (ctx, scroll) => _DashCustomizer(scroll: scroll));
}

class _DashCustomizer extends ConsumerWidget {
  const _DashCustomizer({required this.scroll});
  final ScrollController scroll;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final layout = ref.watch(layoutPrefsProvider);
    final ctl = ref.read(layoutPrefsProvider.notifier);
    final order = layout.dashOrder;
    return ListView(
      controller: scroll,
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
      children: [
        Row(
          children: [
            Expanded(child: Text(l.dashCustomize, style: context.text.titleLarge)),
            TextButton(onPressed: ctl.resetDashboard, child: Text(l.reset)),
          ],
        ),
        Text(l.dashCustomizeHint, style: context.text.bodySmall),
        const SizedBox(height: 12),
        ReorderableListView(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          buildDefaultDragHandles: false,
          onReorderItem: (from, to) {
            Haptics.selection();
            final next = [...order];
            final id = next.removeAt(from);
            next.insert(to, id);
            ctl.setDashboard(next, layout.dashHidden);
          },
          children: [
            for (var i = 0; i < order.length; i++)
              ListTile(
                key: ValueKey(order[i]),
                contentPadding: EdgeInsets.zero,
                leading: ReorderableDragStartListener(
                  index: i,
                  child: const Padding(padding: EdgeInsets.all(8), child: Icon(Icons.drag_indicator_rounded)),
                ),
                title: Text(l.dashSection(order[i])),
                trailing: Switch.adaptive(
                  value: !layout.dashHidden.contains(order[i]),
                  onChanged: (on) {
                    final hidden = {...layout.dashHidden};
                    on ? hidden.remove(order[i]) : hidden.add(order[i]);
                    ctl.setDashboard(order, hidden);
                  },
                ),
              ),
          ],
        ),
      ],
    );
  }
}

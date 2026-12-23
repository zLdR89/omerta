import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/clock.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../../l10n/generated/app_localizations.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../contracts/contract_math.dart';
import '../contracts/price_alert_card.dart';

class AlertItem {
  const AlertItem({
    required this.tone,
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.route,
  });
  final Tone tone;
  final IconData icon;
  final String title;
  final String subtitle;
  final String route;
}

/// Everything that needs attention, computed from data the app already loads.
List<AlertItem> buildAlerts(WidgetRef ref, AppLocalizations l, String loc) {
  final now = AppClock.now();
  final items = <AlertItem>[];
  final dismissed = ref.watch(dismissedAlertsProvider);
  // Only owners can renew a bank consent.
  final manage = ref.watch(accessProvider).manage;
  for (final c in manage ? ref.watch(connectionsProvider).value ?? const <Connection>[] : const <Connection>[]) {
    final exp = c.consentExpiresAt;
    if (exp == null) continue;
    final days = exp.difference(now).inDays;
    if (days <= 14) {
      items.add(
        AlertItem(
          tone: days < 0 ? Tone.critical : Tone.warning,
          icon: Icons.account_balance_outlined,
          title: c.name,
          subtitle: days < 0 ? l.consentExpired : l.consentExpiresIn(days),
          route: '/open/connections',
        ),
      );
    }
  }
  for (final b in ref.watch(budgetStatusProvider).value ?? const <BudgetStatus>[]) {
    if (b.status == 'ok') continue;
    items.add(
      AlertItem(
        tone: b.status == 'exceeded' ? Tone.critical : Tone.warning,
        icon: Icons.savings_outlined,
        title: categoryTextIn(l.localeName, b.categoryName),
        subtitle: b.status == 'exceeded'
            ? l.budgetExceeded(Money.percent(b.percentUsed, loc))
            : l.budgetWarning(Money.percent(b.percentUsed, loc)),
        route: '/analytics',
      ),
    );
  }
  for (final a in ref.watch(priceIncreasesProvider).value ?? const <PriceIncreaseAlert>[]) {
    if (dismissed.contains(alertKey(a))) continue;
    items.add(
      AlertItem(
        tone: Tone.warning,
        icon: Icons.trending_up_rounded,
        title: a.providerName,
        subtitle: l.priceIncreaseAlert(
          Money.percentFromBasisPoints(a.increaseBps, loc, signed: true),
          Money.format(a.currentAmountMinor, a.currency, loc),
        ),
        route: '/contracts',
      ),
    );
  }
  for (final c in ref.watch(contractsProvider).value ?? const <Contract>[]) {
    if (c.status != 'active') continue;
    final d = cancellationDeadline(c);
    if (d == null || d.isBefore(now) || d.difference(now).inDays > 30) continue;
    items.add(
      AlertItem(
        tone: Tone.info,
        icon: Icons.event_outlined,
        title: c.name,
        subtitle: l.contractCancelUntil(Dates.dayMonth(d, loc)),
        route: '/contracts',
      ),
    );
  }
  int rank(Tone t) => switch (t) {
    Tone.critical => 0,
    Tone.warning => 1,
    _ => 2,
  };
  items.sort((a, b) => rank(a.tone).compareTo(rank(b.tone)));
  return items;
}

class AlertsScreen extends ConsumerWidget {
  const AlertsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final items = buildAlerts(ref, l, context.localeTag);
    return Scaffold(
      appBar: AppBar(title: Text(l.alertsTitle)),
      body: RefreshIndicator.adaptive(
        onRefresh: () async => refreshWorkspaceData(ref),
        child: items.isEmpty
            ? ListView(
                children: [
                  EmptyState(icon: Icons.notifications_none_rounded, title: l.alertsNone, message: l.alertsNoneHint),
                ],
              )
            : ListView(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
                children: [
                  GlassCard(
                    padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                    child: Column(
                      children: [
                        for (var i = 0; i < items.length; i++) ...[
                          if (i > 0) Divider(height: 1, indent: 60, color: context.tokens.hairline),
                          ListTile(
                            leading: Icon(items[i].icon, color: items[i].tone.ink(context)),
                            title: Text(items[i].title),
                            subtitle: Text(items[i].subtitle),
                            trailing: const Icon(Icons.chevron_right_rounded),
                            onTap: () => items[i].route.startsWith('/open/')
                                ? context.push(items[i].route)
                                : context.go(items[i].route),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
      ),
    );
  }
}

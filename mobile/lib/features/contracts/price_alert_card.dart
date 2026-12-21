import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/format.dart';
import '../../core/user_prefs.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import 'contract_sheet.dart';

/// Preference key of the dismissed price alerts (shared with the web UI).
const dismissedAlertsPref = 'alerts.dismissed';

/// Same key as the web UI: a new increase of the same contract shows up again.
String alertKey(PriceIncreaseAlert a) =>
    '${(a.contractId ?? '').isNotEmpty ? a.contractId : a.providerName}@${a.currentAmountMinor}';

/// Price alerts the user dismissed, stored in the per-user preferences.
final dismissedAlertsProvider = NotifierProvider<DismissedAlerts, Set<String>>(DismissedAlerts.new);

class DismissedAlerts extends Notifier<Set<String>> {
  @override
  Set<String> build() {
    final v = ref.watch(userPrefsProvider.select((p) => p[dismissedAlertsPref]));
    return v is List ? v.whereType<String>().toSet() : <String>{};
  }

  Future<void> dismiss(String key) => ref.read(userPrefsProvider.notifier).set(dismissedAlertsPref, [...state, key]);
}

/// Amber card for one price increase with the same actions as on the web: view the
/// notice period, ignore, and a menu (open contract, show bookings, ignore).
class PriceAlertCard extends ConsumerWidget {
  const PriceAlertCard({super.key, required this.alert, required this.contract});
  final PriceIncreaseAlert alert;
  final Contract? contract;

  void _dismiss(WidgetRef ref) {
    Haptics.light();
    ref.read(dismissedAlertsProvider.notifier).dismiss(alertKey(alert));
  }

  void _open(BuildContext context) {
    if (contract != null) {
      showContractSheet(context, contract!);
    } else {
      context.go('/contracts');
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final t = context.tokens;
    final loc = context.localeTag;
    return Material(
      color: t.warningFill,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(color: t.warning.withValues(alpha: 0.35)),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: () => _open(context),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 14, 6, 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Icon(Icons.trending_up_rounded, color: t.warning),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          alert.providerName,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: context.text.titleSmall,
                        ),
                        Text(
                          l.contractIncreaseSince(Dates.short(alert.detectedAt, loc)),
                          style: context.text.bodySmall,
                        ),
                      ],
                    ),
                  ),
                  StatusPill(Money.percentFromBasisPoints(alert.increaseBps, loc, signed: true), tone: Tone.warning),
                  const SizedBox(width: 10),
                ],
              ),
              const SizedBox(height: 10),
              Row(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(
                    Money.format(alert.previousAmountMinor, alert.currency, loc),
                    style: dataStyle(
                      context,
                      size: 13,
                      color: context.colors.onSurfaceVariant,
                    ).copyWith(decoration: TextDecoration.lineThrough),
                  ),
                  const SizedBox(width: 8),
                  AmountText(alert.currentAmountMinor, alert.currency, size: 19),
                  const SizedBox(width: 4),
                  Text(l.perMonth, style: context.text.bodySmall),
                ],
              ),
              const SizedBox(height: 10),
              Row(
                children: [
                  Flexible(
                    flex: 100,
                    child: OutlinedButton(
                      style: OutlinedButton.styleFrom(
                        foregroundColor: t.warning,
                        side: BorderSide(color: t.warning.withValues(alpha: 0.6)),
                        visualDensity: VisualDensity.compact,
                        padding: const EdgeInsets.symmetric(horizontal: 12),
                      ),
                      onPressed: () => _open(context),
                      child: Text(l.alertNotice, overflow: TextOverflow.ellipsis),
                    ),
                  ),
                  const SizedBox(width: 4),
                  TextButton(onPressed: () => _dismiss(ref), child: Text(l.alertIgnore)),
                  const Spacer(),
                  PopupMenuButton<String>(
                    tooltip: l.alertActions,
                    icon: const Icon(Icons.more_horiz_rounded),
                    onSelected: (v) => switch (v) {
                      'open' => _open(context),
                      'bookings' => context.go('/transactions?q=${Uri.encodeQueryComponent(alert.providerName)}'),
                      _ => _dismiss(ref),
                    },
                    itemBuilder: (_) => [
                      PopupMenuItem(value: 'open', child: Text(l.alertOpenContract)),
                      PopupMenuItem(value: 'bookings', child: Text(l.alertShowBookings)),
                      PopupMenuItem(value: 'ignore', child: Text(l.alertIgnore)),
                    ],
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

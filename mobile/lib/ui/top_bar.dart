import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../data/providers.dart';
import '../features/alerts/alerts_screen.dart';
import '../features/dashboard/workspace_switcher.dart';
import '../theme/omerta_theme.dart';
import 'adaptive.dart';
import 'brand_mark.dart';
import 'common.dart';

/// Shared sync busy indicator across all top-level tabs.
final workspaceSyncingProvider = NotifierProvider<_SyncBusy, bool>(_SyncBusy.new);

class _SyncBusy extends Notifier<bool> {
  @override
  bool build() => false;
  void set(bool v) => state = v;
}

/// Triggers a workspace sync with shared busy state and toast feedback.
Future<void> triggerWorkspaceSync(BuildContext context, WidgetRef ref) async {
  if (ref.read(workspaceSyncingProvider)) return;
  ref.read(workspaceSyncingProvider.notifier).set(true);
  Haptics.light();
  try {
    final n = await syncWorkspace(ref);
    if (context.mounted) toast(context, context.l10n.syncDone(n));
  } finally {
    ref.read(workspaceSyncingProvider.notifier).set(false);
  }
}

/// Global top bar shown across all five main mobile tabs:
/// `[Workspace · Person ▾]` on the left, optional contextual button + `[Sync]` + `[Alerts]` on the right.
class MobileTopBar extends ConsumerWidget {
  const MobileTopBar({super.key, this.extraAction});

  /// Single optional contextual button (e.g. Customise on Dashboard).
  final Widget? extraAction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final syncing = ref.watch(workspaceSyncingProvider);
    final alertCount = buildAlerts(ref, l, context.localeTag).length;
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 12, 16, 4),
      child: Row(
        children: [
          const Expanded(
            child: Align(alignment: Alignment.centerLeft, child: WorkspaceButton()),
          ),
          if (extraAction != null) ...[extraAction!, const SizedBox(width: 8)],
          TopBarIconButton(
            icon: Icons.sync_rounded,
            label: l.sync,
            busy: syncing,
            onTap: () => triggerWorkspaceSync(context, ref),
          ),
          const SizedBox(width: 8),
          TopBarIconButton(
            icon: Icons.notifications_none_rounded,
            label: alertCount > 0 ? l.alertsWithCount(alertCount) : l.alerts,
            dot: alertCount > 0,
            onTap: () => context.push('/alerts'),
          ),
        ],
      ),
    );
  }
}

/// 44x44 frosted square icon button used in [MobileTopBar].
class TopBarIconButton extends StatelessWidget {
  const TopBarIconButton({
    super.key,
    required this.icon,
    required this.label,
    required this.onTap,
    this.dot = false,
    this.busy = false,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final bool dot;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: Material(
        color: t.glass,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(12),
          side: BorderSide(color: t.hairline),
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(12),
          onTap: busy ? null : onTap,
          child: SizedBox(
            width: 44,
            height: 44,
            child: Stack(
              alignment: Alignment.center,
              children: [
                busy ? const BrandSpinner(size: 20) : Icon(icon, size: 20),
                if (dot)
                  Positioned(
                    top: 9,
                    right: 10,
                    child: Container(
                      width: 8,
                      height: 8,
                      decoration: BoxDecoration(shape: BoxShape.circle, color: t.critical),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

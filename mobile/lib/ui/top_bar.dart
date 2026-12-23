import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../data/providers.dart';
import '../data/views.dart';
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
    // A combined view is read only: sync and alerts belong to a workspace.
    if (ref.watch(activeViewProvider) != null) {
      return const Padding(
        padding: EdgeInsets.fromLTRB(20, 12, 16, 4),
        child: Align(alignment: Alignment.centerLeft, child: WorkspaceButton()),
      );
    }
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

/// Plain sync button for the slim bar; spins while a sync runs.
class SyncIconButton extends ConsumerWidget {
  const SyncIconButton({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final busy = ref.watch(workspaceSyncingProvider);
    return IconButton(
      tooltip: context.l10n.sync,
      onPressed: busy ? null : () => triggerWorkspaceSync(context, ref),
      icon: busy ? const BrandSpinner(size: 20) : const Icon(Icons.sync_rounded),
    );
  }
}

/// Bell with a dot while alerts are open; opens the alert list.
class AlertsIconButton extends ConsumerWidget {
  const AlertsIconButton({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final count = buildAlerts(ref, l, context.localeTag).length;
    return IconButton(
      tooltip: count > 0 ? l.alertsWithCount(count) : l.alerts,
      onPressed: () => context.push('/alerts'),
      icon: Badge(
        isLabelVisible: count > 0,
        smallSize: 8,
        backgroundColor: context.tokens.critical,
        child: const Icon(Icons.notifications_none_rounded),
      ),
    );
  }
}

/// Slim bar that stays at the top once the page header has scrolled away: the workspace
/// mark (opens the switcher), the page title and at most a couple of page actions
/// (sync and the bell when [actions] is null).
class CompactTopBar extends StatelessWidget {
  const CompactTopBar({super.key, required this.title, this.actions, this.safeArea = true});
  final String title;
  final List<Widget>? actions;

  /// Pads for the status bar; off when the parent already does.
  final bool safeArea;

  @override
  Widget build(BuildContext context) {
    final bar = Container(
      height: 52,
      padding: const EdgeInsetsDirectional.fromSTEB(16, 0, 8, 0),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: context.tokens.hairline)),
      ),
      child: Row(
        children: [
          const WorkspaceButton(compact: true),
          const SizedBox(width: 12),
          Expanded(
            child: Semantics(
              header: true,
              child: Text(
                title,
                style: context.text.titleLarge?.copyWith(fontWeight: FontWeight.w700),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ),
          ...(actions ?? const [SyncIconButton(), AlertsIconButton()]),
        ],
      ),
    );
    return Material(
      color: context.theme.scaffoldBackgroundColor,
      child: safeArea ? SafeArea(bottom: false, child: bar) : bar,
    );
  }
}

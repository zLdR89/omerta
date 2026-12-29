import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../api/transport.dart';
import '../core/elevation.dart';
import '../core/session.dart';
import '../theme/omerta_theme.dart';
import 'adaptive.dart';
import 'common.dart';

/// Runs a write action. A paired device has the rights of the web session, so
/// [action] is tried directly; only when the server asks for an elevation
/// (critical actions such as bank connections, tokens or backups, ADR-0009)
/// the confirmation sheet is shown, the server challenge is signed with the
/// biometric-bound hardware key and [action] is retried. Returns null when
/// cancelled or failed (the user has been informed).
Future<T?> runAdmin<T>(
  BuildContext context,
  WidgetRef ref, {
  required String title,
  String? subject,
  String? note,
  required Future<T> Function() action,
}) async {
  final l = context.l10n;
  final elevation = ref.read(elevationProvider.notifier);
  Future<T?> attempt() async {
    try {
      final r = await action();
      Haptics.success();
      return r;
    } on ApiException catch (e) {
      if (e.needsElevation) {
        elevation.expire();
        rethrow;
      }
      if (context.mounted) toast(context, describeError(context, e));
      return null;
    } catch (e) {
      if (context.mounted) toast(context, describeError(context, e));
      return null;
    }
  }

  try {
    return await attempt();
  } on ApiException {
    // Critical action without (or with an expired) elevation: confirm biometrically.
  }
  if (!context.mounted) return null;
  final session = ref.read(sessionProvider);
  if (session == null || !session.hasBiometricKey) {
    await showAdaptiveDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog.adaptive(
        title: Text(l.adminNoKeyTitle),
        content: Text(l.adminNoKeyBody),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(l.cancel)),
          TextButton(
            onPressed: () {
              Navigator.pop(ctx);
              context.go('/more/security');
            },
            child: Text(l.adminKeySetUp),
          ),
        ],
      ),
    );
    return null;
  }
  final confirmed = await showModalBottomSheet<bool>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (ctx) => _AdminSheet(title: title, subject: subject, note: note),
  );
  if (confirmed != true || !context.mounted) return null;
  try {
    await elevation.elevate(prompt: l.adminBiometricPrompt(title), cancel: l.cancel);
  } on ElevationException catch (e) {
    if (context.mounted && e.reason != ElevationFailure.cancelled) {
      toast(context, switch (e.reason) {
        ElevationFailure.noKey => l.adminNoKeyBody,
        ElevationFailure.network => l.errorNetwork,
        _ => l.adminRejected,
      });
    }
    return null;
  }
  try {
    return await attempt();
  } on ApiException catch (e) {
    if (context.mounted) toast(context, describeError(context, e));
    return null;
  }
}

class _AdminSheet extends StatelessWidget {
  const _AdminSheet({required this.title, this.subject, this.note});
  final String title;
  final String? subject;
  final String? note;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final t = context.tokens;
    Widget row(String label, String value, {bool mono = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 10),
      child: Row(
        children: [
          Expanded(child: Text(label, style: context.text.bodySmall)),
          Flexible(
            child: Text(
              value,
              textAlign: TextAlign.right,
              style: mono
                  ? dataStyle(context, size: 14)
                  : context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
            ),
          ),
        ],
      ),
    );
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Container(
                  width: 44,
                  height: 44,
                  decoration: BoxDecoration(color: t.warningFill, borderRadius: BorderRadius.circular(12)),
                  child: Icon(Icons.admin_panel_settings_outlined, color: t.warning),
                ),
                const SizedBox(width: 12),
                Expanded(child: Text(title, style: context.text.titleMedium)),
              ],
            ),
            const SizedBox(height: 14),
            Text(
              note ?? l.adminExplain,
              style: context.text.bodyMedium?.copyWith(height: 1.45, color: context.colors.onSurfaceVariant),
            ),
            const SizedBox(height: 10),
            if (subject != null) row(l.adminSubject, subject!),
            Divider(color: t.hairline),
            row(l.adminValidFor, l.adminMinutes(5), mono: true),
            Divider(color: t.hairline),
            row(l.adminLog, l.adminLogValue),
            const SizedBox(height: 18),
            FilledButton.icon(
              onPressed: () => Navigator.pop(context, true),
              icon: const Icon(Icons.fingerprint_rounded),
              label: Text(l.adminConfirm),
            ),
            const SizedBox(height: 8),
            TextButton(onPressed: () => Navigator.pop(context, false), child: Text(l.cancel)),
          ],
        ),
      ),
    );
  }
}

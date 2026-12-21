import 'package:cupertino_ui/cupertino_ui.dart';
import 'package:material_ui/material_ui.dart';

import 'adaptive.dart';
import 'common.dart';

/// Modal sheet with detents (medium/large) and drag handle, scrollable content.
Future<T?> showOmertaSheet<T>(
  BuildContext context, {
  required Widget Function(BuildContext context, ScrollController scroll) builder,
  double initial = 0.6,
  List<double> detents = const [0.6, 0.94],
}) {
  Haptics.light();
  return showModalBottomSheet<T>(
    context: context,
    useRootNavigator: true,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (ctx) => DraggableScrollableSheet(
      expand: false,
      initialChildSize: initial,
      minChildSize: detents.first * 0.6,
      maxChildSize: detents.last,
      snap: true,
      snapSizes: detents,
      builder: (c, scroll) => builder(c, scroll),
    ),
  );
}

/// Platform-adaptive confirmation dialog. Returns true when confirmed.
Future<bool> confirmAction(
  BuildContext context, {
  required String title,
  String? message,
  required String confirmLabel,
  bool destructive = false,
}) async {
  final l = context.l10n;
  final result = await showAdaptiveDialog<bool>(
    context: context,
    builder: (ctx) {
      if (ctx.isApple) {
        return CupertinoAlertDialog(
          title: Text(title),
          content: message == null ? null : Text(message),
          actions: [
            CupertinoDialogAction(onPressed: () => Navigator.pop(ctx, false), child: Text(l.cancel)),
            CupertinoDialogAction(
              isDestructiveAction: destructive,
              isDefaultAction: !destructive,
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(confirmLabel),
            ),
          ],
        );
      }
      return AlertDialog(
        title: Text(title),
        content: message == null ? null : Text(message),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(l.cancel)),
          FilledButton(
            style: destructive
                ? FilledButton.styleFrom(
                    backgroundColor: Theme.of(ctx).colorScheme.error,
                    foregroundColor: Theme.of(ctx).colorScheme.onError,
                  )
                : null,
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(confirmLabel),
          ),
        ],
      );
    },
  );
  return result ?? false;
}

/// Single text input dialog (rename, create).
Future<String?> promptText(
  BuildContext context, {
  required String title,
  String? initial,
  String? label,
  required String confirmLabel,
  TextInputType? keyboardType,
  String? message,
  bool obscure = false,
}) {
  final controller = TextEditingController(text: initial);
  return showDialog<String>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text(title),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (message != null) Padding(padding: const EdgeInsets.only(bottom: 12), child: Text(message)),
          TextField(
            controller: controller,
            autofocus: true,
            obscureText: obscure,
            autocorrect: !obscure,
            enableSuggestions: !obscure,
            keyboardType: keyboardType,
            decoration: InputDecoration(labelText: label),
            onSubmitted: (v) => Navigator.pop(ctx, obscure ? v : v.trim()),
          ),
        ],
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx), child: Text(ctx.l10n.cancel)),
        FilledButton(
          onPressed: () => Navigator.pop(ctx, obscure ? controller.text : controller.text.trim()),
          child: Text(confirmLabel),
        ),
      ],
    ),
  );
}

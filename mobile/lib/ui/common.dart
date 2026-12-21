import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api/transport.dart';
import '../l10n/generated/app_localizations.dart';
import '../theme/omerta_theme.dart';
import 'glass.dart';

extension L10nContext on BuildContext {
  AppLocalizations get l10n => AppLocalizations.of(this);
  String get localeTag => Localizations.localeOf(this).toLanguageTag();
}

/// Card with a bold title row and divided rows (dashboard lists, settings groups).
class SectionCard extends StatelessWidget {
  const SectionCard({
    super.key,
    this.title,
    this.trailing,
    required this.children,
    this.padding = const EdgeInsets.fromLTRB(14, 6, 14, 6),
    this.footer,
  });

  final String? title;
  final Widget? trailing;
  final List<Widget> children;
  final EdgeInsetsGeometry padding;
  final Widget? footer;

  @override
  Widget build(BuildContext context) {
    final rows = <Widget>[];
    for (var i = 0; i < children.length; i++) {
      if (i > 0 || title != null) rows.add(Divider(height: 1, color: context.tokens.hairline));
      rows.add(children[i]);
    }
    if (footer != null) {
      rows
        ..add(Divider(height: 1, color: context.tokens.hairline))
        ..add(footer!);
    }
    return GlassCard(
      padding: padding,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (title != null)
            ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 44),
              child: Row(
                children: [
                  Expanded(
                    child: Semantics(header: true, child: Text(title!, style: context.text.titleSmall)),
                  ),
                  ?trailing,
                ],
              ),
            ),
          ...rows,
        ],
      ),
    );
  }
}

/// Group header above settings sections.
class GroupHeader extends StatelessWidget {
  const GroupHeader(this.text, {super.key, this.trailing});
  final String text;
  final Widget? trailing;
  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.fromLTRB(4, trailing == null ? 18 : 8, 4, trailing == null ? 8 : 0),
    child: Row(
      children: [
        Expanded(
          child: Semantics(header: true, child: Text(text.toUpperCase(), style: overlineStyle(context))),
        ),
        ?trailing,
      ],
    ),
  );
}

class EmptyState extends StatelessWidget {
  const EmptyState({super.key, required this.icon, required this.title, this.message, this.action});
  final IconData icon;
  final String title;
  final String? message;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 40, horizontal: 24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 56,
            height: 56,
            decoration: BoxDecoration(color: context.tokens.brassFill, borderRadius: BorderRadius.circular(16)),
            child: Icon(icon, color: context.colors.primary),
          ),
          const SizedBox(height: 14),
          Text(title, style: context.text.titleSmall, textAlign: TextAlign.center),
          if (message != null) ...[
            const SizedBox(height: 6),
            Text(message!, style: context.text.bodySmall, textAlign: TextAlign.center),
          ],
          if (action != null) ...[const SizedBox(height: 16), action!],
        ],
      ),
    );
  }
}

/// Human-readable error text for API/network failures.
String describeError(BuildContext context, Object error) {
  final l = context.l10n;
  if (error is NetworkException) return l.errorNetwork;
  if (error is ApiException) {
    if (error.needsElevation) return l.errorElevationRequired;
    if (error.status == 403) return l.errorForbidden;
    if (error.status >= 500) return l.errorServer;
    return error.message;
  }
  return l.errorGeneric;
}

class ErrorPanel extends StatelessWidget {
  const ErrorPanel({super.key, required this.error, this.onRetry});
  final Object error;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) => EmptyState(
    icon: Icons.cloud_off_rounded,
    title: context.l10n.errorTitle,
    message: describeError(context, error),
    action: onRetry == null
        ? null
        : OutlinedButton.icon(
            onPressed: onRetry,
            icon: const Icon(Icons.refresh_rounded, size: 18),
            label: Text(context.l10n.retry),
          ),
  );
}

/// Renders an [AsyncValue] with skeleton, error panel (retry) or data.
class AsyncBody<T> extends StatelessWidget {
  const AsyncBody({super.key, required this.value, required this.builder, this.onRetry, this.loading});
  final AsyncValue<T> value;
  final Widget Function(T data) builder;
  final VoidCallback? onRetry;
  final Widget? loading;

  @override
  Widget build(BuildContext context) {
    return switch (value) {
      AsyncData(:final value) => builder(value),
      AsyncError(:final error) when !value.hasValue => ErrorPanel(error: error, onRetry: onRetry),
      _ when value.hasValue => builder(value.requireValue),
      _ => loading ?? const SkeletonList(),
    };
  }
}

/// Calm shimmer-free placeholder rows (respects reduced motion by design).
class SkeletonList extends StatelessWidget {
  const SkeletonList({super.key, this.rows = 4});
  final int rows;

  @override
  Widget build(BuildContext context) {
    final c = context.tokens.raised;
    return Semantics(
      label: context.l10n.loading,
      child: Column(
        children: List.generate(
          rows,
          (i) => Padding(
            padding: const EdgeInsets.symmetric(vertical: 10),
            child: Row(
              children: [
                Container(
                  width: 40,
                  height: 40,
                  decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(12)),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Container(height: 12, width: 140.0 + (i % 3) * 30, color: c),
                      const SizedBox(height: 8),
                      Container(height: 10, width: 90, color: c),
                    ],
                  ),
                ),
                Container(height: 12, width: 64, color: c),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Shows a floating snackbar.
void toast(BuildContext context, String message) {
  ScaffoldMessenger.maybeOf(context)
    ?..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(message)));
}

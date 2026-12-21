import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/preferences.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';

/// Header button showing "Workspace · Person"; opens one sheet for both choices.
class WorkspaceButton extends ConsumerWidget {
  const WorkspaceButton({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final ws = ref.watch(activeWorkspaceProvider);
    final person = ref.watch(activePersonProvider);
    final l = context.l10n;
    return Semantics(
      button: true,
      label: l.workspaceSwitch('${ws?.name ?? ''} · ${person?.name ?? l.personAll}'),
      excludeSemantics: true,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => showWorkspaceSwitcher(context, ref),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 44),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 34,
                height: 34,
                alignment: Alignment.center,
                decoration: BoxDecoration(color: context.colors.primary, borderRadius: BorderRadius.circular(10)),
                child: Text(
                  InitialBadge.initialOf(ws?.name),
                  style: TextStyle(color: context.colors.onPrimary, fontWeight: FontWeight.w800, fontSize: 15),
                ),
              ),
              const SizedBox(width: 10),
              Flexible(
                child: Text.rich(
                  TextSpan(
                    children: [
                      TextSpan(text: ws?.name ?? '…', style: context.text.titleMedium),
                      TextSpan(
                        text: ' · ${person?.name ?? l.personAll}',
                        style: context.text.titleMedium?.copyWith(
                          color: person != null ? context.colors.primary : context.colors.onSurfaceVariant,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              const Icon(Icons.keyboard_arrow_down_rounded, size: 18),
            ],
          ),
        ),
      ),
    );
  }
}

Future<void> showWorkspaceSwitcher(BuildContext context, WidgetRef ref) {
  Haptics.light();
  return showModalBottomSheet<void>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (ctx) => Consumer(
      builder: (ctx, ref, _) {
        final list = ref.watch(workspacesProvider).value ?? const [];
        final active = ref.watch(activeWorkspaceProvider);
        final persons = ref.watch(personsProvider).value ?? const <Person>[];
        final person = ref.watch(personFilterProvider);
        void pick(String? id) {
          Haptics.selection();
          ref.read(personFilterProvider.notifier).set(id);
          Navigator.pop(ctx);
        }

        return SafeArea(
          child: ListView(
            shrinkWrap: true,
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(8, 0, 8, 8),
                child: Text(ctx.l10n.workspaceChoose, style: ctx.text.titleMedium),
              ),
              for (final w in list)
                ListTile(
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                  leading: InitialBadge(InitialBadge.initialOf(w.name), size: 36),
                  title: Text(w.name),
                  subtitle: Text('${ctx.l10n.workspaceKind(w.kind)} · ${w.defaultCurrency}'),
                  trailing: w.id == active?.id ? Icon(Icons.check_rounded, color: ctx.colors.primary) : null,
                  onTap: () {
                    Haptics.selection();
                    ref.read(preferencesProvider.notifier).update((p) => p.copyWith(workspaceId: () => w.id));
                    Navigator.pop(ctx);
                  },
                ),
              if (persons.isNotEmpty) ...[
                const Divider(height: 24),
                Padding(
                  padding: const EdgeInsets.fromLTRB(8, 0, 8, 8),
                  child: Text(ctx.l10n.personChoose, style: ctx.text.titleMedium),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      ChoiceChip(
                        label: Text(ctx.l10n.personAll),
                        selected: person == null,
                        showCheckmark: false,
                        onSelected: (_) => pick(null),
                      ),
                      for (final p in persons)
                        ChoiceChip(
                          avatar: const Icon(Icons.person_outline_rounded, size: 18),
                          label: Text(p.name),
                          selected: person == p.id,
                          showCheckmark: false,
                          onSelected: (_) => pick(p.id),
                        ),
                    ],
                  ),
                ),
              ],
            ],
          ),
        );
      },
    ),
  );
}

/// Brass chip naming the active person filter; tapping the cross shows everyone again.
/// Renders nothing while no person is selected.
class ActivePersonChip extends ConsumerWidget {
  const ActivePersonChip({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final person = ref.watch(activePersonProvider);
    if (person == null) return const SizedBox.shrink();
    final ink = context.colors.primary;
    return Semantics(
      label: context.l10n.personActive(person.name),
      child: Container(
        padding: const EdgeInsetsDirectional.fromSTEB(8, 2, 2, 2),
        decoration: BoxDecoration(
          color: ink.withValues(alpha: 0.12),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: ink.withValues(alpha: 0.4)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.person_outline_rounded, size: 14, color: ink),
            const SizedBox(width: 4),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 120),
              child: Text(
                person.name,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: context.text.labelMedium?.copyWith(color: ink, fontWeight: FontWeight.w600),
              ),
            ),
            SizedBox(
              width: 28,
              height: 28,
              child: IconButton(
                padding: EdgeInsets.zero,
                iconSize: 14,
                tooltip: context.l10n.personClear,
                onPressed: () => ref.read(personFilterProvider.notifier).set(null),
                icon: Icon(Icons.close_rounded, color: ink),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

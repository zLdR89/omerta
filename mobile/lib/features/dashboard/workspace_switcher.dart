import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/providers.dart';
import '../../data/views.dart';
import '../../l10n/generated/app_localizations.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/brand_mark.dart';
import '../../ui/glass.dart';
import '../settings/workspaces_screen.dart';
import '../views/view_sheets.dart';

/// Icon and colour of a workspace kind, from the theme's tokens.
({IconData icon, Color color}) workspaceKindLook(BuildContext context, String? kind) => switch (kind) {
  'business' => (icon: Icons.business_center_rounded, color: context.tokens.chartIncome),
  'household' => (icon: Icons.home_rounded, color: context.tokens.info),
  'share' => (icon: Icons.share_rounded, color: context.tokens.info),
  _ => (icon: Icons.person_rounded, color: context.colors.primary),
};

/// Rounded square with the workspace kind's icon.
class WorkspaceMark extends StatelessWidget {
  const WorkspaceMark({super.key, required this.kind, this.size = 34});
  final String? kind;
  final double size;

  @override
  Widget build(BuildContext context) {
    final look = workspaceKindLook(context, kind);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: look.color, borderRadius: BorderRadius.circular(size * 0.3)),
      child: Icon(look.icon, size: size * 0.55, color: context.theme.scaffoldBackgroundColor),
    );
  }
}

/// Mark of a combined view, next to those of the workspaces.
class ViewMark extends StatelessWidget {
  const ViewMark({super.key, this.size = 34});
  final double size;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    decoration: BoxDecoration(color: context.colors.primary, borderRadius: BorderRadius.circular(size * 0.3)),
    child: Icon(Icons.layers_rounded, size: size * 0.55, color: context.colors.onPrimary),
  );
}

/// "Me" for the person the signed-in member is linked to, else the name.
String personLabel(AppLocalizations l, Workspace? ws, Person p) => p.id == ws?.personId ? l.personMe : p.name;

/// Person colours, in the order of the workspace's person list.
Color personColor(BuildContext context, int index) {
  final palette = [
    context.colors.primary,
    context.tokens.chartIncome,
    context.tokens.info,
    context.tokens.brassHighlight,
  ];
  return palette[index.abs() % palette.length];
}

/// Round initial of a person; [ring] marks the selected one.
class PersonAvatar extends StatelessWidget {
  const PersonAvatar({super.key, required this.name, required this.color, this.size = 30, this.ring = false});
  final String name;
  final Color color;
  final double size;
  final bool ring;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: BoxDecoration(
      shape: BoxShape.circle,
      color: color.withValues(alpha: 0.2),
      border: Border.all(color: ring ? context.colors.primary : Colors.transparent, width: size > 40 ? 3 : 2),
    ),
    child: Text(
      InitialBadge.initialOf(name),
      style: TextStyle(color: color, fontWeight: FontWeight.w800, fontSize: size * 0.42),
    ),
  );
}

/// Round group icon for "all persons".
class AllPersonsAvatar extends StatelessWidget {
  const AllPersonsAvatar({super.key, this.size = 30, this.ring = false});
  final double size;
  final bool ring;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    decoration: BoxDecoration(
      shape: BoxShape.circle,
      color: context.tokens.raised,
      border: Border.all(color: ring ? context.colors.primary : Colors.transparent, width: size > 40 ? 3 : 2),
    ),
    child: Icon(Icons.groups_rounded, size: size * 0.5, color: context.colors.onSurfaceVariant),
  );
}

/// Cash balance and number of accounts of one workspace, for the switcher.
final workspaceSummaryProvider = FutureProvider.autoDispose.family<({int cash, int accounts}), Workspace>((
  ref,
  ws,
) async {
  final api = ref.watch(apiProvider);
  if (api == null) return (cash: 0, accounts: 0);
  final accounts = (await api.listAccounts(ws.id)).accounts;
  final visible = accounts.where((a) => a.hidden != true && a.currencyParentId == null).length;
  final nw = await api.getNetWorth(ws.id, targetCurrency: ws.defaultCurrency);
  final cash =
      nw.consolidated?.cashBalanceMinor ??
      nw.netWorth.where((n) => n.currency == ws.defaultCurrency).firstOrNull?.cashBalanceMinor ??
      totalBalance(accounts, ws.defaultCurrency);
  return (cash: cash, accounts: visible);
});

/// Header button: the workspace's kind mark, its name only where the kind alone is ambiguous,
/// and the person filter; opens one sheet for both choices.
class WorkspaceButton extends ConsumerWidget {
  const WorkspaceButton({super.key, this.compact = false});

  /// Only the workspace mark, with the person's initial while one is selected.
  final bool compact;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final ws = ref.watch(activeWorkspaceProvider);
    final person = ref.watch(activePersonProvider);
    final persons = ref.watch(personsProvider).value ?? const <Person>[];
    final own = ref.watch(workspacesProvider).value ?? const <Workspace>[];
    final isShare = ref.watch(accessProvider).isShare;
    final all = [...own, ...ref.watch(sharedWorkspacesProvider)];
    // Shared accounts always say whose they are.
    final sameKind = isShare || own.where((w) => w.kind == ws?.kind).length > 1;
    final l = context.l10n;
    final view = ref.watch(activeViewProvider);
    if (view != null) {
      final name = viewName(l, view);
      return Semantics(
        button: true,
        label: l.workspaceSwitch(name),
        excludeSemantics: true,
        child: InkWell(
          borderRadius: BorderRadius.circular(12),
          onTap: () => showWorkspaceSwitcher(context, ref),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 44),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                ViewMark(size: compact ? 30 : 34),
                if (!compact) ...[
                  const SizedBox(width: 10),
                  Flexible(
                    child: Text(name, style: context.text.titleMedium, maxLines: 1, overflow: TextOverflow.ellipsis),
                  ),
                  const Icon(Icons.keyboard_arrow_down_rounded, size: 18),
                ],
              ],
            ),
          ),
        ),
      );
    }
    // Alone (one workspace, no persons) there is nothing to switch: the app's own mark,
    // and a tap offers to add a workspace or a person.
    final solo =
        ref.watch(workspacesProvider).hasValue &&
        ref.watch(personsProvider).hasValue &&
        all.length <= 1 &&
        persons.isEmpty;
    if (solo) {
      return Semantics(
        button: true,
        label: '${l.workspaceNew}, ${l.personNew}',
        excludeSemantics: true,
        child: InkWell(
          borderRadius: BorderRadius.circular(12),
          onTap: () => showSoloSheet(context, ref),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 44),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                BrandMark(size: compact ? 28 : 32),
                if (!compact) ...[
                  const SizedBox(width: 10),
                  Text('Omerta', style: context.text.titleLarge?.copyWith(fontWeight: FontWeight.w800)),
                ],
              ],
            ),
          ),
        ),
      );
    }
    final color = personColor(context, persons.indexWhere((p) => p.id == person?.id));
    final muted = context.text.titleMedium?.copyWith(
      color: context.colors.onSurfaceVariant,
      fontWeight: FontWeight.w500,
    );
    return Semantics(
      button: true,
      label: l.workspaceSwitch('${ws?.name ?? ''} · ${person == null ? l.personAll : personLabel(l, ws, person)}'),
      excludeSemantics: true,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => showWorkspaceSwitcher(context, ref),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 44),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Badge(
                isLabelVisible: compact && person != null,
                label: Text(InitialBadge.initialOf(person?.name)),
                backgroundColor: color,
                textColor: context.theme.scaffoldBackgroundColor,
                offset: const Offset(4, -4),
                child: WorkspaceMark(kind: isShare ? 'share' : ws?.kind, size: compact ? 30 : 34),
              ),
              if (!compact) ...[
                const SizedBox(width: 10),
                if (sameKind) ...[
                  Flexible(
                    child: Text(
                      ws?.name ?? '…',
                      style: context.text.titleMedium,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
                  if (persons.isNotEmpty) Text(' · ', style: muted),
                ],
                if (person != null) ...[
                  PersonAvatar(name: person.name, color: color, size: 24),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      personLabel(l, ws, person),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: context.text.titleMedium?.copyWith(
                        color: context.colors.primary,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ] else if (persons.isNotEmpty) ...[
                  // "All" only means something while there are persons to choose from.
                  const AllPersonsAvatar(size: 24),
                  const SizedBox(width: 6),
                  Text(l.personAll, style: muted),
                ],
                // Without persons there is no second choice to hint at: the mark alone.
                if (persons.isNotEmpty) const Icon(Icons.keyboard_arrow_down_rounded, size: 18),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// Sheet for someone with one workspace and no persons: add either.
Future<void> showSoloSheet(BuildContext context, WidgetRef ref) {
  Haptics.light();
  const settings = WorkspacesScreen();
  return showModalBottomSheet<void>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (ctx) {
      final l = ctx.l10n;
      void then(Future<void> Function() action) {
        Navigator.pop(ctx);
        action();
      }

      return SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              ListTile(
                shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                leading: const WorkspaceMark(kind: 'business', size: 36),
                title: Text(l.workspaceNew),
                subtitle: Text(l.workspaceNewHint),
                onTap: () => then(() => settings.editWorkspace(context, ref)),
              ),
              ListTile(
                shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                leading: Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(shape: BoxShape.circle, color: ctx.colors.primary.withValues(alpha: 0.2)),
                  child: Icon(Icons.person_add_alt_1_rounded, size: 20, color: ctx.colors.primary),
                ),
                title: Text(l.personNew),
                subtitle: Text(l.personNewHint),
                onTap: () => then(() => settings.editPerson(context, ref)),
              ),
            ],
          ),
        ),
      );
    },
  );
}

Future<void> showWorkspaceSwitcher(BuildContext context, WidgetRef ref) {
  Haptics.light();
  return showModalBottomSheet<void>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (ctx) => Consumer(
      builder: (ctx, ref, _) {
        final l = ctx.l10n;
        final shares = {for (final s in ref.watch(sharedEntriesProvider)) s.id: s};
        final list = [
          ...ref.watch(workspacesProvider).value ?? const <Workspace>[],
          ...ref.watch(sharedWorkspacesProvider),
        ];
        final views = ref.watch(viewsProvider).value;
        final view = ref.watch(activeViewProvider);
        final active = view == null ? ref.watch(activeWorkspaceProvider) : null;
        final persons = view == null ? ref.watch(personsProvider).value ?? const <Person>[] : const <Person>[];
        final person = ref.watch(personFilterProvider);
        void pick(String? id) {
          Haptics.selection();
          ref.read(personFilterProvider.notifier).set(id);
          Navigator.pop(ctx);
        }

        Widget card(Workspace w) {
          final selected = w.id == active?.id;
          final summary = ref.watch(workspaceSummaryProvider(w)).value;
          final share = shares[w.id];
          final kind = share != null ? l.shareAccess(share.access) : l.workspaceKind(w.kind);
          final row = Row(
            children: [
              WorkspaceMark(kind: share != null ? 'share' : w.kind, size: 42),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      w.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: ctx.text.bodyLarge?.copyWith(fontWeight: FontWeight.w700),
                    ),
                    Text(
                      summary == null ? kind : '$kind · ${l.workspaceAccounts(summary.accounts)}',
                      style: ctx.text.bodySmall,
                    ),
                  ],
                ),
              ),
              if (summary != null) AmountText(summary.cash, w.defaultCurrency, size: 15),
            ],
          );
          // Switching keeps the sheet open while the new workspace has persons to choose from.
          Future<void> open() async {
            Haptics.selection();
            selectWorkspace(ref, w.id);
            final next = await ref.read(personsProvider.future).catchError((_) => const <Person>[]);
            if (next.isEmpty && ctx.mounted) Navigator.pop(ctx);
          }

          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Semantics(
              button: true,
              selected: selected,
              label: '${w.name}, $kind',
              child: selected
                  ? FeaturedCard(padding: const EdgeInsets.all(14), child: row)
                  : GlassCard(padding: const EdgeInsets.all(14), onTap: open, child: row),
            ),
          );
        }

        Widget viewCard(CombinedView v) {
          final selected = v.id == view?.id;
          final row = Row(
            children: [
              const ViewMark(size: 42),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      viewName(l, v),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: ctx.text.bodyLarge?.copyWith(fontWeight: FontWeight.w700),
                    ),
                    Text(l.viewSourceCount(v.sources.length), style: ctx.text.bodySmall),
                  ],
                ),
              ),
            ],
          );
          void open() {
            Haptics.selection();
            ref.read(chosenViewProvider.notifier).set(v.id);
            Navigator.pop(ctx);
          }

          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Semantics(
              button: true,
              selected: selected,
              child: selected
                  ? FeaturedCard(padding: const EdgeInsets.all(14), child: row)
                  : GlassCard(padding: const EdgeInsets.all(14), onTap: open, child: row),
            ),
          );
        }

        Widget avatar({Person? p, required int index}) {
          final selected = p?.id == person;
          return Semantics(
            button: true,
            selected: selected,
            child: InkWell(
              borderRadius: BorderRadius.circular(16),
              onTap: () => pick(p?.id),
              child: Padding(
                padding: const EdgeInsets.all(6),
                child: SizedBox(
                  width: 76,
                  child: Column(
                    children: [
                      if (p == null)
                        AllPersonsAvatar(size: 56, ring: selected)
                      else
                        PersonAvatar(name: p.name, color: personColor(ctx, index), size: 56, ring: selected),
                      const SizedBox(height: 6),
                      Text(
                        p == null ? l.personAll : personLabel(l, active, p),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: ctx.text.labelLarge?.copyWith(
                          fontWeight: FontWeight.w700,
                          color: selected ? ctx.colors.primary : null,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          );
        }

        return SafeArea(
          child: ListView(
            shrinkWrap: true,
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(4, 0, 4, 12),
                child: Text(l.workspaceChoose, style: ctx.text.titleMedium),
              ),
              for (final w in list) card(w),
              // Null while loading or on a server without combined views.
              if (views != null && (list.length > 1 || views.isNotEmpty)) ...[
                Padding(
                  padding: const EdgeInsets.fromLTRB(4, 4, 4, 8),
                  child: Text(l.viewTogether, style: ctx.text.titleMedium),
                ),
                for (final v in views) viewCard(v),
                ListTile(
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                  leading: views.isEmpty ? const ViewMark(size: 36) : const Icon(Icons.add_rounded),
                  title: Text(views.isEmpty ? l.viewTotal : l.viewAdd),
                  subtitle: views.isEmpty ? Text(l.viewOffer) : null,
                  onTap: () {
                    Navigator.pop(ctx);
                    showViewEditor(context);
                  },
                ),
              ],
              if (persons.isNotEmpty) ...[
                Padding(
                  padding: const EdgeInsets.fromLTRB(4, 12, 4, 8),
                  child: Text(l.personChoose, style: ctx.text.titleMedium),
                ),
                Wrap(
                  alignment: WrapAlignment.spaceEvenly,
                  children: [
                    avatar(index: -1),
                    for (var i = 0; i < persons.length; i++) avatar(p: persons[i], index: i),
                  ],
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
    final name = personLabel(context.l10n, ref.watch(activeWorkspaceProvider), person);
    final ink = context.colors.primary;
    return Semantics(
      label: context.l10n.personActive(name),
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
                name,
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

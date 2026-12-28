import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/ai.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';
import 'tx_common.dart';

/// Server-side AI suggestion for one transaction (PII-redacted by the server). Read it only
/// after the person asked for it: reading sends the booking to the AI provider.
final txSuggestionProvider = FutureProvider.autoDispose.family<CategorySuggestion?, String>((ref, txId) async {
  final ws = ref.watch(activeWorkspaceProvider);
  final api = ref.watch(apiProvider);
  if (ws == null || api == null || !ref.watch(accessProvider).edit) return null;
  try {
    return await api.suggestCategory(ws.id, txId);
  } catch (_) {
    return null;
  }
});

/// Category chips, on request with an AI suggestion first; returns the chosen category id.
class CategoryPicker extends ConsumerStatefulWidget {
  const CategoryPicker({
    super.key,
    required this.transaction,
    required this.selectedId,
    required this.onSelect,
    this.limit = 6,
  });
  final Transaction transaction;
  final String? selectedId;
  final ValueChanged<String> onSelect;
  final int limit;

  @override
  ConsumerState<CategoryPicker> createState() => _CategoryPickerState();
}

class _CategoryPickerState extends ConsumerState<CategoryPicker> {
  bool _asked = false;

  @override
  void didUpdateWidget(CategoryPicker old) {
    super.didUpdateWidget(old);
    if (old.transaction.id != widget.transaction.id) _asked = false;
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final CategoryPicker(:transaction, :selectedId, :onSelect, :limit) = widget;
    final cats = ref.watch(categoriesProvider).value ?? const [];
    final answer = _asked ? ref.watch(txSuggestionProvider(transaction.id)) : null;
    final suggestion = answer?.value;
    final suggested = suggestion == null
        ? null
        : cats.where((c) => c.name.toLowerCase() == suggestion.categoryName.toLowerCase()).firstOrNull;
    final spending = ref.watch(spendingProvider).value;
    final popular = <String>[
      for (final s in spending ?? const <SpendingSummary>[])
        for (final c in s.byCategory) ?c.categoryId,
    ];
    final ordered = [
      ?suggested,
      ...cats.where((c) => c.id != suggested?.id && popular.contains(c.id)),
      ...cats.where((c) => c.id != suggested?.id && !popular.contains(c.id)),
    ];
    final shown = ordered.take(limit).toList();
    if (selectedId != null && !shown.any((c) => c.id == selectedId)) {
      final sel = cats.where((c) => c.id == selectedId).firstOrNull;
      if (sel != null) shown.insert(0, sel);
    }
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final c in shown)
          ChoiceChip(
            selected: c.id == selectedId,
            showCheckmark: false,
            avatar: c.id == suggested?.id
                ? Icon(
                    Icons.auto_awesome_rounded,
                    size: 16,
                    color: c.id == selectedId ? context.colors.onPrimary : context.colors.primary,
                  )
                : null,
            label: Text(
              c.id == suggested?.id
                  ? l.txAiSuggestion(categoryLabel(context, c), suggestion!.confidence)
                  : categoryLabel(context, c),
            ),
            onSelected: (_) {
              Haptics.selection();
              onSelect(c.id);
            },
          ),
        if (suggested == null && ref.watch(aiCategoriesProvider))
          ActionChip(
            avatar: Icon(Icons.auto_awesome_rounded, size: 16, color: context.colors.primary),
            label: Text(
              answer == null
                  ? l.txAskAi
                  : answer.isLoading
                  ? l.txAskAiBusy
                  : l.txAskAiNone,
            ),
            onPressed: answer == null ? () => setState(() => _asked = true) : null,
          ),
        ActionChip(
          label: Text(l.txAllCategories),
          onPressed: () async {
            final id = await showCategoryList(context, selectedId: selectedId);
            if (id != null) onSelect(id);
          },
        ),
      ],
    );
  }
}

/// Full searchable category list (with "new category").
Future<String?> showCategoryList(BuildContext context, {String? selectedId}) {
  return showOmertaSheet<String>(
    context,
    initial: 0.75,
    detents: const [0.75, 0.94],
    builder: (ctx, scroll) => _CategoryList(scroll: scroll, selectedId: selectedId),
  );
}

class _CategoryList extends ConsumerStatefulWidget {
  const _CategoryList({required this.scroll, this.selectedId});
  final ScrollController scroll;
  final String? selectedId;
  @override
  ConsumerState<_CategoryList> createState() => _CategoryListState();
}

class _CategoryListState extends ConsumerState<_CategoryList> {
  String _q = '';

  Future<void> _create() async {
    final l = context.l10n;
    final name = await promptText(context, title: l.txNewCategory, label: l.name, confirmLabel: l.create);
    if (name == null || name.isEmpty || !mounted) return;
    final ws = ref.read(activeWorkspaceProvider);
    try {
      final c = await ref.read(apiProvider)!.createCategory(ws!.id, body: CategoryCreateRequest(name: name));
      ref.invalidate(categoriesProvider);
      if (mounted) Navigator.pop(context, c.id);
    } catch (e) {
      if (mounted) toast(context, describeError(context, e));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final cats =
        (ref.watch(categoriesProvider).value ?? const <Category>[])
            .where((c) => _q.isEmpty || categoryLabel(context, c).toLowerCase().contains(_q.toLowerCase()))
            .toList()
          ..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
      children: [
        Text(l.txChooseCategory, style: context.text.titleMedium),
        const SizedBox(height: 12),
        TextField(
          decoration: InputDecoration(prefixIcon: const Icon(Icons.search_rounded), hintText: l.search),
          onChanged: (v) => setState(() => _q = v),
        ),
        const SizedBox(height: 8),
        for (final c in cats)
          ListTile(
            contentPadding: const EdgeInsets.symmetric(horizontal: 4),
            leading: InitialBadge(InitialBadge.initialOf(categoryLabel(context, c)), size: 32, tone: Tone.brass),
            title: Text(categoryLabel(context, c)),
            trailing: c.id == widget.selectedId ? Icon(Icons.check_rounded, color: context.colors.primary) : null,
            onTap: () => Navigator.pop(context, c.id),
          ),
        if (ref.watch(accessProvider).edit)
          ListTile(
            contentPadding: const EdgeInsets.symmetric(horizontal: 4),
            leading: const Icon(Icons.add_rounded),
            title: Text(l.txNewCategory),
            onTap: _create,
          ),
      ],
    );
  }
}

/// Quick categorize sheet used by swipe and context menu on phones.
Future<void> showCategorizeSheet(BuildContext context, WidgetRef ref, Transaction t) {
  return showOmertaSheet<void>(
    context,
    initial: 0.55,
    detents: const [0.55, 0.9],
    builder: (ctx, scroll) => Consumer(
      builder: (ctx, ref, _) {
        final l = ctx.l10n;
        return ListView(
          controller: scroll,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
          children: [
            Text(txTitle(ctx, t), style: ctx.text.titleMedium, maxLines: 1, overflow: TextOverflow.ellipsis),
            const SizedBox(height: 4),
            AmountText(t.amountMinor, t.currency, size: 20, colorize: true),
            const SizedBox(height: 16),
            Overline(l.txChooseCategory),
            const SizedBox(height: 10),
            CategoryPicker(
              transaction: t,
              selectedId: t.categoryId,
              limit: 10,
              onSelect: (id) async {
                final r = await patchTransaction(ctx, ref, t, TransactionUpdateRequest(categoryId: id));
                if (r != null && ctx.mounted) {
                  Haptics.success();
                  Navigator.pop(ctx);
                }
              },
            ),
            const SizedBox(height: 16),
            OutlinedButton.icon(
              onPressed: () async {
                final r = await patchTransaction(
                  ctx,
                  ref,
                  t,
                  TransactionUpdateRequest(isInternalTransfer: !t.isInternalTransfer),
                );
                if (r != null && ctx.mounted) Navigator.pop(ctx);
              },
              icon: const Icon(Icons.compare_arrows_rounded),
              label: Text(t.isInternalTransfer ? l.txUnmarkTransfer : l.txMarkTransfer),
            ),
          ],
        );
      },
    ),
  );
}

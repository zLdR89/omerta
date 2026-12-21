import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';

/// Budget editor (scope write:budgets; no admin elevation needed).
Future<void> showBudgetEditor(BuildContext context) => showOmertaSheet<void>(
  context,
  initial: 0.8,
  detents: const [0.8, 0.94],
  builder: (ctx, scroll) => _BudgetEditor(scroll: scroll),
);

class _BudgetEditor extends ConsumerWidget {
  const _BudgetEditor({required this.scroll});
  final ScrollController scroll;

  Future<void> _edit(BuildContext context, WidgetRef ref, {Budget? existing}) async {
    final r = await showDialog<_BudgetInput>(
      context: context,
      builder: (_) => _BudgetDialog(existing: existing),
    );
    if (r == null || !context.mounted) return;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    try {
      if (existing == null) {
        await api.createBudget(
          ws.id,
          body: BudgetCreateRequest(
            categoryId: r.categoryId,
            limitMinor: r.limitMinor,
            period: r.period,
            currency: ws.defaultCurrency,
            alertThresholdPct: r.threshold,
          ),
        );
      } else {
        await api.updateBudget(
          ws.id,
          existing.id,
          body: BudgetUpdateRequest(
            categoryId: r.categoryId,
            limitMinor: r.limitMinor,
            period: r.period,
            alertThresholdPct: r.threshold,
          ),
        );
      }
      Haptics.success();
      ref.invalidate(budgetsProvider);
      ref.invalidate(budgetStatusProvider);
    } catch (e) {
      if (context.mounted) toast(context, describeError(context, e));
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final budgets = ref.watch(budgetsProvider);
    final cats = ref.watch(categoryNamesProvider);
    return ListView(
      controller: scroll,
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
      children: [
        Row(
          children: [
            Expanded(child: Text(l.budgetsTitle, style: context.text.titleLarge)),
            IconButton(tooltip: l.budgetAdd, onPressed: () => _edit(context, ref), icon: const Icon(Icons.add_rounded)),
          ],
        ),
        const SizedBox(height: 8),
        AsyncBody<List<Budget>>(
          value: budgets,
          onRetry: () => ref.invalidate(budgetsProvider),
          builder: (list) => list.isEmpty
              ? EmptyState(
                  icon: Icons.savings_outlined,
                  title: l.budgetNone,
                  action: FilledButton(onPressed: () => _edit(context, ref), child: Text(l.budgetAdd)),
                )
              : Column(
                  children: [
                    for (final b in list)
                      ListTile(
                        contentPadding: const EdgeInsets.symmetric(horizontal: 4),
                        title: Text(cats[b.categoryId] ?? '—'),
                        subtitle: Text('${l.budgetPeriod(b.period)} · ${l.budgetAlertAt(b.alertThresholdPct)}'),
                        trailing: Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(Money.format(b.limitMinor, b.currency, context.localeTag), style: dataStyle(context)),
                            IconButton(
                              tooltip: l.delete,
                              icon: Icon(Icons.delete_outline_rounded, color: context.tokens.critical),
                              onPressed: () async {
                                final ok = await confirmAction(
                                  context,
                                  title: l.budgetDeleteTitle(cats[b.categoryId] ?? ''),
                                  confirmLabel: l.delete,
                                  destructive: true,
                                );
                                if (!ok) return;
                                try {
                                  await ref
                                      .read(apiProvider)!
                                      .deleteBudget(ref.read(activeWorkspaceProvider)!.id, b.id);
                                  ref.invalidate(budgetsProvider);
                                  ref.invalidate(budgetStatusProvider);
                                } catch (e) {
                                  if (context.mounted) toast(context, describeError(context, e));
                                }
                              },
                            ),
                          ],
                        ),
                        onTap: () => _edit(context, ref, existing: b),
                      ),
                  ],
                ),
        ),
      ],
    );
  }
}

class _BudgetInput {
  _BudgetInput(this.categoryId, this.limitMinor, this.period, this.threshold);
  final String categoryId;
  final int limitMinor;
  final String period;
  final int threshold;
}

class _BudgetDialog extends ConsumerStatefulWidget {
  const _BudgetDialog({this.existing});
  final Budget? existing;
  @override
  ConsumerState<_BudgetDialog> createState() => _BudgetDialogState();
}

class _BudgetDialogState extends ConsumerState<_BudgetDialog> {
  late String? _cat = widget.existing?.categoryId;
  late final _limit = TextEditingController(
    text: widget.existing == null ? '' : Money.toInput(widget.existing!.limitMinor),
  );
  late String _period = widget.existing?.period ?? 'monthly';
  late double _threshold = (widget.existing?.alertThresholdPct ?? 80).toDouble();

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final cats = ref.watch(categoriesProvider).value ?? const <Category>[];
    final limit = Money.parse(_limit.text);
    return AlertDialog(
      title: Text(widget.existing == null ? l.budgetAdd : l.budgetEdit),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            DropdownButtonFormField<String>(
              initialValue: _cat,
              decoration: InputDecoration(labelText: l.category),
              items: [for (final c in cats) DropdownMenuItem(value: c.id, child: Text(categoryLabel(context, c)))],
              onChanged: (v) => setState(() => _cat = v),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _limit,
              keyboardType: const TextInputType.numberWithOptions(decimal: true),
              inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))],
              style: dataStyle(context, size: 16),
              decoration: InputDecoration(labelText: l.budgetLimit),
              onChanged: (_) => setState(() {}),
            ),
            const SizedBox(height: 12),
            SegmentedButton<String>(
              showSelectedIcon: false,
              segments: [
                ButtonSegment(value: 'monthly', label: Text(l.budgetPeriod('monthly'))),
                ButtonSegment(value: 'yearly', label: Text(l.budgetPeriod('yearly'))),
              ],
              selected: {_period},
              onSelectionChanged: (s) => setState(() => _period = s.first),
            ),
            const SizedBox(height: 12),
            Text(l.budgetAlertAt(_threshold.round()), style: context.text.bodySmall),
            Slider.adaptive(
              value: _threshold,
              min: 50,
              max: 100,
              divisions: 10,
              label: '${_threshold.round()}',
              onChanged: (v) => setState(() => _threshold = v),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: Text(l.cancel)),
        FilledButton(
          onPressed: _cat == null || limit == null || limit <= 0
              ? null
              : () => Navigator.pop(context, _BudgetInput(_cat!, limit, _period, _threshold.round())),
          child: Text(l.save),
        ),
      ],
    );
  }
}

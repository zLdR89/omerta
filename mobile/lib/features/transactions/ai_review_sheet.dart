import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../core/format.dart';
import '../../ui/sheets.dart';

/// Batch AI categorization review: the server redacts PII before any model call
/// (ADR-0005); nothing is applied without the user accepting it.
Future<void> showAiReviewSheet(BuildContext context) => showOmertaSheet<void>(
  context,
  initial: 0.8,
  detents: const [0.8, 0.94],
  builder: (ctx, scroll) => _AiReview(scroll: scroll),
);

final _batchProvider = FutureProvider.autoDispose<List<BatchCategorySuggestion>>((ref) async {
  final ws = ref.watch(activeWorkspaceProvider);
  final api = ref.watch(apiProvider);
  if (ws == null || api == null) return const [];
  return (await api.suggestCategoriesBatch(ws.id, body: const SuggestCategoriesBatchRequest(limit: 25))).suggestions;
});

class _AiReview extends ConsumerStatefulWidget {
  const _AiReview({required this.scroll});
  final ScrollController scroll;
  @override
  ConsumerState<_AiReview> createState() => _AiReviewState();
}

class _AiReviewState extends ConsumerState<_AiReview> {
  final _done = <String>{};
  bool _busy = false;

  String? _categoryId(BatchCategorySuggestion s, List<Category> cats) =>
      s.categoryId ?? cats.where((c) => c.name.toLowerCase() == s.categoryName.toLowerCase()).firstOrNull?.id;

  Future<void> _accept(List<BatchCategorySuggestion> items) async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    final cats = ref.read(categoriesProvider).value ?? const [];
    if (ws == null || api == null) return;
    setState(() => _busy = true);
    var applied = 0;
    for (final s in items) {
      final id = _categoryId(s, cats);
      if (id == null || _done.contains(s.transactionId)) continue;
      try {
        await api.updateTransaction(ws.id, s.transactionId, body: TransactionUpdateRequest(categoryId: id));
        _done.add(s.transactionId);
        applied++;
      } catch (_) {}
    }
    ref.invalidate(transactionsProvider);
    ref.invalidate(uncategorizedProvider);
    ref.invalidate(spendingProvider);
    if (!mounted) return;
    setState(() => _busy = false);
    Haptics.success();
    toast(context, context.l10n.aiApplied(applied));
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final batch = ref.watch(_batchProvider);
    final cats = ref.watch(categoriesProvider).value ?? const <Category>[];
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
      children: [
        Row(
          children: [
            Icon(Icons.auto_awesome_rounded, color: context.colors.primary),
            const SizedBox(width: 8),
            Expanded(child: Text(l.aiReviewTitle, style: context.text.titleMedium)),
          ],
        ),
        const SizedBox(height: 6),
        Text(l.aiReviewIntro, style: context.text.bodySmall),
        const SizedBox(height: 12),
        AsyncBody<List<BatchCategorySuggestion>>(
          value: batch,
          onRetry: () => ref.invalidate(_batchProvider),
          builder: (items) {
            final open = items.where((s) => !_done.contains(s.transactionId) && _categoryId(s, cats) != null).toList();
            if (items.isEmpty) return EmptyState(icon: Icons.task_alt_rounded, title: l.aiNothing);
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                FilledButton.icon(
                  onPressed: _busy || open.isEmpty ? null : () => _accept(open),
                  icon: const Icon(Icons.done_all_rounded),
                  label: Text(l.aiAcceptAll(open.length)),
                ),
                const SizedBox(height: 8),
                for (final s in items)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 6),
                    child: Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                s.counterpartyName.isEmpty ? l.txUnknownCounterparty : s.counterpartyName,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                              ),
                              const SizedBox(height: 4),
                              Row(
                                children: [
                                  StatusPill(
                                    categoryText(context, s.categoryName),
                                    tone: Tone.brass,
                                    icon: Icons.auto_awesome_rounded,
                                  ),
                                  const SizedBox(width: 6),
                                  Text(
                                    Money.percent(s.confidence, context.localeTag),
                                    style: dataStyle(context, size: 12, color: context.colors.onSurfaceVariant),
                                  ),
                                ],
                              ),
                            ],
                          ),
                        ),
                        AmountText(s.amountMinor, s.currency, signed: s.amountMinor > 0, colorize: true),
                        const SizedBox(width: 4),
                        _done.contains(s.transactionId)
                            ? Padding(
                                padding: const EdgeInsets.all(12),
                                child: Icon(Icons.check_circle_rounded, color: context.tokens.positive),
                              )
                            : IconButton(
                                tooltip: l.aiAccept,
                                onPressed: _busy || _categoryId(s, cats) == null ? null : () => _accept([s]),
                                icon: const Icon(Icons.check_rounded),
                              ),
                      ],
                    ),
                  ),
              ],
            );
          },
        ),
      ],
    );
  }
}

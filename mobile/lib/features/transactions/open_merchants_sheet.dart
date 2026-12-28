import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/ai.dart';
import '../../data/category_names.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';
import 'categorize_sheet.dart';

/// Merchants without a category, most bookings first. One choice covers all their bookings.
Future<void> showOpenMerchantsSheet(BuildContext context) => showOmertaSheet<void>(
  context,
  initial: 0.8,
  detents: const [0.8, 0.94],
  builder: (ctx, scroll) => OpenMerchantsSheet(scroll: scroll),
);

const _page = 20;
const _chunk = 5; // small requests, so suggestions of a slow local model appear one after another

class OpenMerchantsSheet extends ConsumerStatefulWidget {
  const OpenMerchantsSheet({super.key, required this.scroll});
  final ScrollController scroll;
  @override
  ConsumerState<OpenMerchantsSheet> createState() => _OpenMerchantsSheetState();
}

class _OpenMerchantsSheetState extends ConsumerState<OpenMerchantsSheet> {
  List<OpenMerchant>? _merchants;
  Object? _loadError;
  int _unnamed = 0;
  int _shown = _page;
  final _choice = <String, String>{};
  final _suggested = <String>{};
  bool _asking = false;
  String? _saving;
  String _message = '';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null) return;
    try {
      final r = await api.listOpenMerchants(ws.id);
      if (!mounted) return;
      setState(() {
        _loadError = null;
        _merchants = r.merchants;
        _unnamed = r.unnamedBookings;
        // Suggestions of automatic runs are filled in, but saved only by the person.
        for (final m in r.merchants) {
          if (m.suggestedCategoryId != null) {
            _choice[m.key] = m.suggestedCategoryId!;
            _suggested.add(m.key);
          }
        }
      });
    } catch (e) {
      if (mounted) setState(() => _loadError = e);
    }
  }

  Future<void> _askAi(List<OpenMerchant> open) async {
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    setState(() {
      _asking = true;
      _message = '';
    });
    var found = 0;
    try {
      for (var i = 0; i < open.length; i += _chunk) {
        final keys = open.skip(i).take(_chunk).map((m) => m.key).toList();
        final r = await api.suggestMerchantCategories(ws.id, body: SuggestMerchantCategoriesRequest(keys: keys));
        if (!mounted) return; // closed: ask for nothing more
        found += r.suggestions.length;
        setState(() {
          for (final s in r.suggestions) {
            // A choice made in the meantime wins over the suggestion.
            if (_choice.containsKey(s.key)) continue;
            _choice[s.key] = s.categoryId;
            _suggested.add(s.key);
          }
        });
      }
      if (mounted) setState(() => _message = context.l10n.merchantsAiDone(found, open.length));
    } catch (e) {
      if (mounted) setState(() => _message = aiError(context, e));
    } finally {
      if (mounted) setState(() => _asking = false);
    }
  }

  Future<void> _save(OpenMerchant m) async {
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    setState(() {
      _saving = m.key;
      _message = '';
    });
    try {
      // The merchant memory on the server passes the category on to the other bookings.
      await api.updateTransaction(ws.id, m.transactionId, body: TransactionUpdateRequest(categoryId: _choice[m.key]));
      if (!mounted) return;
      Haptics.success();
      setState(() => _merchants = _merchants!.where((x) => x.key != m.key).toList());
      ref.invalidate(transactionsProvider);
      ref.invalidate(uncategorizedProvider);
      ref.invalidate(spendingProvider);
      ref.invalidate(budgetStatusProvider);
    } catch (e) {
      if (mounted) setState(() => _message = describeError(context, e));
    } finally {
      if (mounted) setState(() => _saving = null);
    }
  }

  Future<void> _choose(OpenMerchant m) async {
    final id = await showCategoryList(context, selectedId: _choice[m.key]);
    if (id == null || !mounted) return;
    setState(() {
      _choice[m.key] = id;
      _suggested.remove(m.key);
    });
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final merchants = _merchants;
    final names = {for (final c in ref.watch(categoriesProvider).value ?? const <Category>[]) c.id: c};
    final visible = (merchants ?? const <OpenMerchant>[]).take(_shown).toList();
    final askable = visible.where((m) => !m.aiWithheld && !_choice.containsKey(m.key)).toList();
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
      children: [
        Text(l.merchantsTitle, style: context.text.titleMedium),
        const SizedBox(height: 6),
        if (_loadError != null)
          ErrorPanel(error: _loadError!, onRetry: _load)
        else if (merchants == null)
          const SkeletonList()
        else ...[
          if (merchants.isEmpty)
            EmptyState(icon: Icons.task_alt_rounded, title: l.merchantsEmpty)
          else
            Text(l.merchantsIntro, style: context.text.bodySmall),
          if (ref.watch(aiCategoriesProvider) && askable.isNotEmpty) ...[
            const SizedBox(height: 12),
            OutlinedButton.icon(
              onPressed: _asking ? null : () => _askAi(askable),
              icon: const Icon(Icons.auto_awesome_rounded, size: 18),
              label: Text(_asking ? l.merchantsAiBusy : l.merchantsAiAsk(askable.length)),
            ),
            const SizedBox(height: 6),
            Text(l.merchantsAiNote, style: context.text.bodySmall),
          ],
          if (_message.isNotEmpty) ...[
            const SizedBox(height: 10),
            Semantics(liveRegion: true, child: Text(_message, style: context.text.bodyMedium)),
          ],
          const SizedBox(height: 8),
          for (final m in visible)
            _MerchantRow(
              merchant: m,
              category: names[_choice[m.key]],
              suggested: _suggested.contains(m.key),
              busy: _saving != null,
              onChoose: () => _choose(m),
              onSave: () => _save(m),
            ),
          if (merchants.length > _shown)
            TextButton(
              onPressed: () => setState(() => _shown += _page),
              child: Text(l.merchantsMore(merchants.length - _shown)),
            ),
          if (_unnamed > 0) ...[
            const SizedBox(height: 10),
            Text(l.merchantsUnnamed(_unnamed), style: context.text.bodySmall),
          ],
        ],
      ],
    );
  }
}

class _MerchantRow extends StatelessWidget {
  const _MerchantRow({
    required this.merchant,
    required this.category,
    required this.suggested,
    required this.busy,
    required this.onChoose,
    required this.onSave,
  });
  final OpenMerchant merchant;
  final Category? category;
  final bool suggested;
  final bool busy;
  final VoidCallback onChoose;
  final VoidCallback onSave;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final m = merchant;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  m.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
                Text(
                  [
                    m.moneyIn ? l.merchantsMoneyIn : l.merchantsMoneyOut,
                    '${m.bookings}×',
                    if (suggested) l.merchantsAiSuggested,
                    if (m.aiWithheld) l.merchantsAiWithheld,
                  ].join(' · '),
                  style: context.text.bodySmall,
                ),
                const SizedBox(height: 6),
                ActionChip(
                  avatar: suggested
                      ? Icon(Icons.auto_awesome_rounded, size: 16, color: context.colors.primary)
                      : const Icon(Icons.expand_more_rounded, size: 18),
                  label: Text(category == null ? l.txChooseCategory : categoryLabel(context, category!)),
                  onPressed: onChoose,
                ),
              ],
            ),
          ),
          IconButton.filledTonal(
            tooltip: '${l.merchantsSave}: ${m.name}',
            onPressed: category == null || busy ? null : onSave,
            icon: const Icon(Icons.check_rounded),
          ),
        ],
      ),
    );
  }
}

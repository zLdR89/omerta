import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/account_view.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import 'categorize_sheet.dart';
import 'contract_from_tx_sheet.dart';
import 'tx_common.dart';

/// Phone route: full page around [TransactionDetailPane].
class TransactionDetailPage extends ConsumerWidget {
  const TransactionDetailPage({super.key, required this.id, this.initial});
  final String id;
  final Transaction? initial;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final list = ref.watch(transactionsProvider).value ?? const <Transaction>[];
    final tx = list.where((t) => t.id == id).firstOrNull ?? initial;
    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.txDetailTitle)),
      body: tx == null
          ? EmptyState(icon: Icons.search_off_rounded, title: context.l10n.txNotFound)
          : SingleChildScrollView(
              padding: EdgeInsets.fromLTRB(16, 8, 16, MediaQuery.paddingOf(context).bottom + 24),
              child: TransactionDetailPane(transaction: tx, onDone: () => Navigator.of(context).maybePop()),
            ),
    );
  }
}

/// Detail editor (tablet split pane / phone page): category with AI suggestion,
/// rule creation, person assignment, recurring → contract, transfer flag.
class TransactionDetailPane extends ConsumerStatefulWidget {
  const TransactionDetailPane({super.key, required this.transaction, this.onDone, this.onNext});
  final Transaction transaction;
  final VoidCallback? onDone;
  final VoidCallback? onNext;

  @override
  ConsumerState<TransactionDetailPane> createState() => _TransactionDetailPaneState();
}

class _TransactionDetailPaneState extends ConsumerState<TransactionDetailPane> {
  late String? _categoryId = widget.transaction.categoryId;
  late String? _personId = widget.transaction.personId;
  late final _note = TextEditingController(text: widget.transaction.note ?? '');
  bool _rule = false;
  bool _busy = false;

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(TransactionDetailPane old) {
    super.didUpdateWidget(old);
    if (old.transaction.id != widget.transaction.id) {
      _categoryId = widget.transaction.categoryId;
      _personId = widget.transaction.personId;
      _note.text = widget.transaction.note ?? '';
      _rule = false;
    }
  }

  Transaction get t => widget.transaction;

  bool get _noteChanged => _note.text.trim() != (t.note ?? '');

  bool get _dirty => _categoryId != t.categoryId || _personId != t.personId || _noteChanged || _rule;

  Future<void> _save({bool next = false}) async {
    final l = context.l10n;
    setState(() => _busy = true);
    final updated = await patchTransaction(
      context,
      ref,
      t,
      TransactionUpdateRequest(
        categoryId: _categoryId != t.categoryId ? (_categoryId ?? '') : null,
        personId: _personId != t.personId ? (_personId ?? '') : null,
        note: _noteChanged ? _note.text.trim() : null,
      ),
    );
    if (updated != null && _rule && _categoryId != null && (t.counterpartyName ?? '').isNotEmpty) {
      try {
        final ws = ref.read(activeWorkspaceProvider)!;
        await ref
            .read(apiProvider)!
            .createRule(
              ws.id,
              body: RuleRequest(
                name: l.txRuleName(t.counterpartyName!),
                priority: 100,
                enabled: true,
                matchConditions: RuleConditions(counterpartyContains: t.counterpartyName),
                actions: RuleActions(assignCategoryId: _categoryId),
              ),
            );
        ref.invalidate(rulesProvider);
      } catch (e) {
        if (mounted) toast(context, describeError(context, e));
      }
    }
    if (!mounted) return;
    setState(() => _busy = false);
    if (updated != null) {
      Haptics.success();
      toast(context, l.saved);
      next && widget.onNext != null ? widget.onNext!() : widget.onDone?.call();
    }
  }

  Future<void> _toContract() async {
    final created = await showContractFromTxSheet(context, t);
    if (created && mounted) toast(context, context.l10n.txContractCreated);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final access = ref.watch(accessProvider);
    final editBooking = access.editBooking(t.accountId);
    final accounts = ref.watch(accountsByIdProvider);
    final persons = ref.watch(personsProvider).value ?? const <Person>[];
    final account = accounts[t.accountId];
    final kind = t.amountMinor < 0 ? l.txDebit : l.txCredit;
    final recurring = (ref.watch(transactionsProvider).value ?? const <Transaction>[])
        .where((o) => o.id != t.id && o.counterpartyName == t.counterpartyName && o.amountMinor == t.amountMinor)
        .length;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Overline([kind, if (account != null) accountTitle(account, l.accountType)].join(' · ')),
        const SizedBox(height: 8),
        Semantics(header: true, child: Text(txTitle(context, t), style: context.text.headlineSmall)),
        const SizedBox(height: 6),
        Text(
          [
            Dates.weekdayLong(t.bookingDate, context.localeTag),
            if (t.merchantName != null) t.counterpartyName!, // the bank's own text
            if ((t.remittanceInfo ?? '').isNotEmpty) t.remittanceInfo!,
            if ((t.counterpartyIbanMasked ?? '').isNotEmpty) t.counterpartyIbanMasked!,
          ].join(' · '),
          style: context.text.bodySmall,
        ),
        const SizedBox(height: 14),
        AmountText(t.amountMinor, t.currency, size: 34, signed: true, colorize: true),
        if (t.status == 'pending') ...[
          const SizedBox(height: 8),
          Align(
            alignment: Alignment.centerLeft,
            child: StatusPill(l.txPending, tone: Tone.info),
          ),
        ],
        if (access.edit && (t.duplicateState == 'suspect' || t.duplicateOf != null)) ...[
          const SizedBox(height: 14),
          _DuplicateCard(transaction: t, onDone: widget.onDone),
        ],
        const SizedBox(height: 22),
        if (!editBooking) ...[
          Overline(l.category),
          const SizedBox(height: 6),
          Text(ref.watch(categoryNamesProvider)[t.categoryId] ?? l.none, style: context.text.bodyMedium),
          if ((t.note ?? '').isNotEmpty) ...[
            const SizedBox(height: 18),
            Overline(l.note),
            const SizedBox(height: 6),
            Text(t.note!, style: context.text.bodyMedium),
          ],
        ] else ...[
          Overline(l.txChooseCategory),
          const SizedBox(height: 10),
          CategoryPicker(transaction: t, selectedId: _categoryId, onSelect: (id) => setState(() => _categoryId = id)),
          const SizedBox(height: 18),
          TextField(
            controller: _note,
            maxLength: 500,
            minLines: 1,
            maxLines: 4,
            onChanged: (_) => setState(() {}),
            decoration: InputDecoration(labelText: l.note, hintText: l.noteHint, counterText: ''),
          ),
        ],
        if (access.edit) ...[
          const SizedBox(height: 14),
          GlassCard(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
            child: CheckboxListTile.adaptive(
              value: _rule,
              onChanged: (t.counterpartyName ?? '').isEmpty ? null : (v) => setState(() => _rule = v ?? false),
              title: Text(l.txCreateRule, style: context.text.bodyMedium),
              controlAffinity: ListTileControlAffinity.leading,
            ),
          ),
        ],
        if (access.edit && persons.isNotEmpty) ...[
          const SizedBox(height: 18),
          Overline(l.person),
          const SizedBox(height: 4),
          Text(l.txPersonHint, style: context.text.bodySmall),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              ChoiceChip(
                label: Text(l.none),
                selected: _personId == null,
                showCheckmark: false,
                onSelected: (_) => setState(() => _personId = null),
              ),
              for (final p in persons)
                ChoiceChip(
                  label: Text(p.name),
                  selected: _personId == p.id,
                  showCheckmark: false,
                  onSelected: (_) => setState(() => _personId = p.id),
                ),
            ],
          ),
        ],
        if (access.edit && t.contractId == null && t.amountMinor < 0) ...[
          const SizedBox(height: 18),
          GlassCard(
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(l.txRecurring, style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w700)),
                      const SizedBox(height: 2),
                      Text(
                        recurring > 0 ? l.txRecurringSeen(recurring + 1) : l.txRecurringHint,
                        style: context.text.bodySmall,
                      ),
                    ],
                  ),
                ),
                TextButton(onPressed: _toContract, child: Text(l.txToContract)),
              ],
            ),
          ),
        ],
        if (editBooking) ...[
          const SizedBox(height: 12),
          OutlinedButton.icon(
            onPressed: () async {
              await patchTransaction(
                context,
                ref,
                t,
                TransactionUpdateRequest(isInternalTransfer: !t.isInternalTransfer),
              );
            },
            icon: const Icon(Icons.compare_arrows_rounded),
            label: Text(t.isInternalTransfer ? l.txUnmarkTransfer : l.txMarkTransfer),
          ),
          const SizedBox(height: 18),
          FilledButton(
            onPressed: _busy || !_dirty ? null : () => _save(next: widget.onNext != null),
            child: Text(widget.onNext != null ? l.txSaveNext : l.save),
          ),
        ],
      ],
    );
  }
}

/// A possible duplicate: confirm or keep it; a hidden copy can be restored.
class _DuplicateCard extends ConsumerWidget {
  const _DuplicateCard({required this.transaction, this.onDone});
  final Transaction transaction;
  final VoidCallback? onDone;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final t = transaction;
    final suspect = t.duplicateState == 'suspect';
    Future<void> decide(String action) async {
      final updated = await decideDuplicate(context, ref, t, action);
      if (updated != null && context.mounted) {
        Haptics.success();
        toast(context, l.saved);
        onDone?.call();
      }
    }

    return GlassCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          StatusPill(suspect ? l.txSuspect : l.txHiddenDuplicate, tone: suspect ? Tone.warning : Tone.neutral),
          const SizedBox(height: 8),
          Text(suspect ? l.txSuspectHint : l.txDuplicatesHint, style: context.text.bodySmall),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              if (suspect) FilledButton.tonal(onPressed: () => decide('confirm'), child: Text(l.txConfirmDuplicate)),
              OutlinedButton(
                onPressed: () => decide('keep'),
                child: Text(suspect ? l.txKeepBooking : l.txRestoreBooking),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

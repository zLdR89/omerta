import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';
import 'tx_common.dart';

/// Bookings that look like the same payment: same counterparty, direction and currency.
List<Transaction> similarBookings(Transaction base, List<Transaction> all) {
  String key(String? s) => (s ?? '').toLowerCase().replaceAll(RegExp(r'[^a-zäöüß]+'), ' ').trim();
  final k = key(base.counterpartyName);
  if (k.isEmpty) return const [];
  return all
      .where(
        (t) =>
            t.id != base.id &&
            !t.isInternalTransfer &&
            t.amountMinor != 0 &&
            t.amountMinor.sign == base.amountMinor.sign &&
            t.currency == base.currency &&
            key(t.counterpartyName) == k,
      )
      .toList();
}

/// Creates a contract from [base] and the similar bookings the user keeps ticked;
/// the server derives the interval from their spacing. Returns true when created.
Future<bool> showContractFromTxSheet(BuildContext context, Transaction base) async =>
    await showOmertaSheet<bool>(
      context,
      initial: 0.8,
      detents: const [0.8, 0.94],
      builder: (ctx, scroll) => _Sheet(base: base, scroll: scroll),
    ) ??
    false;

class _Sheet extends ConsumerStatefulWidget {
  const _Sheet({required this.base, required this.scroll});
  final Transaction base;
  final ScrollController scroll;
  @override
  ConsumerState<_Sheet> createState() => _SheetState();
}

class _SheetState extends ConsumerState<_Sheet> {
  late final _name = TextEditingController(text: txTitle(context, widget.base));
  late final List<Transaction> _rows;
  late final Set<String> _picked;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    final all = ref.read(transactionsProvider).value ?? const <Transaction>[];
    _rows = [widget.base, ...similarBookings(widget.base, all)]..sort((a, b) => b.bookingDate.compareTo(a.bookingDate));
    _picked = {for (final r in _rows) r.id};
  }

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final l = context.l10n;
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || _picked.isEmpty) return;
    setState(() => _busy = true);
    final r = await runAdmin(
      context,
      ref,
      title: l.txToContract,
      subject: _name.text.trim(),
      action: () => api.createContractFromTransactions(
        ws.id,
        body: ContractFromTransactionsRequest(
          transactionIds: _picked.toList(),
          name: _name.text.trim().isEmpty ? null : _name.text.trim(),
        ),
      ),
    );
    if (!mounted) return;
    setState(() => _busy = false);
    if (r == null) return;
    ref.invalidate(contractsProvider);
    ref.invalidate(transactionsProvider);
    ref.invalidate(forecastProvider);
    Navigator.pop(context, true);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final loc = context.localeTag;
    return Column(
      children: [
        Expanded(
          child: ListView(
            controller: widget.scroll,
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
            children: [
              Text(l.txToContract, style: context.text.titleLarge),
              const SizedBox(height: 14),
              TextField(
                controller: _name,
                maxLength: 80,
                decoration: InputDecoration(labelText: l.name),
              ),
              Text(l.txToContractHint, style: context.text.bodySmall),
              const SizedBox(height: 10),
              for (final r in _rows)
                CheckboxListTile.adaptive(
                  key: ValueKey('pick:${r.id}'),
                  contentPadding: EdgeInsets.zero,
                  controlAffinity: ListTileControlAffinity.leading,
                  value: _picked.contains(r.id),
                  onChanged: (v) => setState(() => v == true ? _picked.add(r.id) : _picked.remove(r.id)),
                  title: Text(Dates.short(r.bookingDate, loc), style: dataStyle(context, size: 13)),
                  subtitle: Text(
                    (r.remittanceInfo ?? '').isEmpty ? txTitle(context, r) : r.remittanceInfo!,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  secondary: AmountText(r.amountMinor, r.currency, signed: true, colorize: true),
                ),
            ],
          ),
        ),
        SafeArea(
          top: false,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(20, 4, 20, 12),
            child: FilledButton(
              onPressed: _busy || _picked.isEmpty ? null : _submit,
              child: Text(l.txToContractCount(_picked.length)),
            ),
          ),
        ),
      ],
    );
  }
}

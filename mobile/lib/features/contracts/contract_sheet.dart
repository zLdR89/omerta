import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../data/category_names.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';
import 'contract_math.dart';

/// Contract details with admin actions (edit, pause/resume, delete).
Future<void> showContractSheet(BuildContext context, Contract c) => showOmertaSheet<void>(
  context,
  initial: 0.62,
  detents: const [0.62, 0.94],
  builder: (ctx, scroll) => _ContractDetail(contract: c, scroll: scroll),
);

class _ContractDetail extends ConsumerWidget {
  const _ContractDetail({required this.contract, required this.scroll});
  final Contract contract;
  final ScrollController scroll;

  Future<void> _save(BuildContext context, WidgetRef ref, ContractRequest body, String title) async {
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final r = await runAdmin(
      context,
      ref,
      title: title,
      subject: contract.name,
      action: () => api.updateContract(ws.id, contract.id, body: body),
    );
    if (r != null) {
      ref.invalidate(contractsProvider);
      ref.invalidate(forecastProvider);
      if (context.mounted) Navigator.pop(context);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final c = contract;
    final cats = ref.watch(categoryNamesProvider);
    final deadline = cancellationDeadline(c);
    Widget row(String k, String v, {bool mono = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 10),
      child: Row(
        children: [
          Expanded(child: Text(k, style: context.text.bodySmall)),
          Text(v, style: mono ? dataStyle(context) : context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600)),
        ],
      ),
    );
    return ListView(
      controller: scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Row(
          children: [
            Expanded(child: Text(c.name, style: context.text.titleLarge)),
            StatusPill(
              l.contractStatus(c.status),
              tone: c.status == 'active' ? Tone.positive : (c.status == 'paused' ? Tone.warning : Tone.neutral),
            ),
          ],
        ),
        if (c.providerName != c.name) Text(c.providerName, style: context.text.bodySmall),
        const SizedBox(height: 14),
        AmountText(c.amountMinor, c.currency, size: 30),
        Text(l.contractInterval(c.interval), style: context.text.bodySmall),
        const SizedBox(height: 12),
        row(l.contractMonthly, Money.format(monthlyMinor(c), c.currency, context.localeTag), mono: true),
        Divider(color: context.tokens.hairline),
        if (c.categoryId != null) ...[
          row(l.category, cats[c.categoryId] ?? '—'),
          Divider(color: context.tokens.hairline),
        ],
        if (c.nextDueDate != null) ...[
          row(l.contractNextDue, Dates.short(c.nextDueDate!, context.localeTag), mono: true),
          Divider(color: context.tokens.hairline),
        ],
        row(l.contractNotice, l.daysCount(c.cancellationNoticeDays), mono: true),
        if (deadline != null) ...[
          Divider(color: context.tokens.hairline),
          row(l.contractCancelBy, Dates.short(deadline, context.localeTag), mono: true),
        ],
        if (c.previousAmountMinor != null && c.previousAmountMinor! > 0 && c.previousAmountMinor != c.amountMinor) ...[
          Divider(color: context.tokens.hairline),
          row(l.contractPrevious, Money.format(c.previousAmountMinor!, c.currency, context.localeTag), mono: true),
        ],
        Divider(color: context.tokens.hairline),
        row(
          l.contractSource,
          '${l.contractSourceName(c.detectionSource)} · ${Money.percent(c.confidenceScore, context.localeTag)}',
        ),
        const SizedBox(height: 18),
        if (ref.watch(accessProvider).edit) ...[
          if (isSuggestion(c))
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: FilledButton.icon(
                icon: const Icon(Icons.check_rounded),
                label: Text(l.contractConfirm),
                onPressed: () =>
                    _save(context, ref, requestFrom(c, detectionSource: 'manual', confidence: 100), l.contractConfirm),
              ),
            ),
          OutlinedButton.icon(
            icon: const Icon(Icons.edit_outlined),
            label: Text(l.edit),
            onPressed: () async {
              final body = await showContractForm(context, existing: c);
              if (body != null && context.mounted) await _save(context, ref, body, l.contractEdit);
            },
          ),
          const SizedBox(height: 8),
          if (c.status != 'cancelled')
            OutlinedButton.icon(
              icon: Icon(c.status == 'active' ? Icons.pause_rounded : Icons.play_arrow_rounded),
              label: Text(c.status == 'active' ? l.contractPause : l.contractResume),
              onPressed: () => _save(
                context,
                ref,
                requestFrom(c, status: c.status == 'active' ? 'paused' : 'active'),
                c.status == 'active' ? l.contractPause : l.contractResume,
              ),
            ),
          const SizedBox(height: 8),
          TextButton.icon(
            style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
            icon: const Icon(Icons.delete_outline_rounded),
            label: Text(l.delete),
            onPressed: () async {
              final ok = await confirmAction(
                context,
                title: l.contractDeleteTitle(c.name),
                confirmLabel: l.delete,
                destructive: true,
              );
              if (!ok || !context.mounted) return;
              final ws = ref.read(activeWorkspaceProvider)!;
              final api = ref.read(apiProvider)!;
              final r = await runAdmin(
                context,
                ref,
                title: l.contractDelete,
                subject: c.name,
                action: () async {
                  await api.deleteContract(ws.id, c.id);
                  return true;
                },
              );
              if (r == true) {
                ref.invalidate(contractsProvider);
                if (context.mounted) Navigator.pop(context);
              }
            },
          ),
        ],
      ],
    );
  }
}

ContractRequest requestFrom(Contract c, {String? status, String? detectionSource, int? confidence}) => ContractRequest(
  name: c.name,
  providerName: c.providerName,
  categoryId: c.categoryId,
  personId: c.personId,
  amountMinor: c.amountMinor,
  previousAmountMinor: c.previousAmountMinor,
  currency: c.currency,
  interval: c.interval,
  intervalDays: c.intervalDays,
  nextDueDate: c.nextDueDate,
  cancellationNoticeDays: c.cancellationNoticeDays,
  renewalDate: c.renewalDate,
  status: status ?? c.status,
  detectionSource: detectionSource ?? c.detectionSource,
  confidenceScore: confidence ?? c.confidenceScore,
  kind: c.kind,
);

/// Create/edit form; returns the request body or null when cancelled.
Future<ContractRequest?> showContractForm(BuildContext context, {Contract? existing}) =>
    showOmertaSheet<ContractRequest>(
      context,
      initial: 0.9,
      detents: const [0.9, 0.94],
      builder: (ctx, scroll) => _ContractForm(existing: existing, scroll: scroll),
    );

class _ContractForm extends ConsumerStatefulWidget {
  const _ContractForm({this.existing, required this.scroll});
  final Contract? existing;
  final ScrollController scroll;
  @override
  ConsumerState<_ContractForm> createState() => _ContractFormState();
}

class _ContractFormState extends ConsumerState<_ContractForm> {
  late final _name = TextEditingController(text: widget.existing?.name);
  late final _provider = TextEditingController(text: widget.existing?.providerName);
  late final _amount = TextEditingController(
    text: widget.existing == null ? '' : Money.toInput(widget.existing!.amountMinor),
  );
  late final _notice = TextEditingController(text: '${widget.existing?.cancellationNoticeDays ?? 30}');
  late String _interval = widget.existing?.interval ?? 'monthly';
  late String _kind = widget.existing?.kind == 'income' ? 'income' : 'expense';
  late String? _categoryId = widget.existing?.categoryId;
  late DateTime? _nextDue = widget.existing?.nextDueDate;
  String? _error;

  void _submit() {
    final l = context.l10n;
    final amount = Money.parse(_amount.text);
    final notice = int.tryParse(_notice.text.trim()) ?? 0;
    if (_name.text.trim().isEmpty || amount == null) {
      setState(() => _error = l.contractFormInvalid);
      return;
    }
    final e = widget.existing;
    final ws = ref.read(activeWorkspaceProvider);
    Navigator.pop(
      context,
      ContractRequest(
        name: _name.text.trim(),
        providerName: _provider.text.trim().isEmpty ? _name.text.trim() : _provider.text.trim(),
        amountMinor: amount,
        previousAmountMinor: e?.previousAmountMinor,
        currency: e?.currency ?? ws?.defaultCurrency ?? 'EUR',
        interval: _interval,
        intervalDays: switch (_interval) {
          'yearly' => 365,
          'quarterly' => 90,
          _ => e?.intervalDays ?? 30,
        },
        categoryId: _categoryId,
        personId: e?.personId,
        nextDueDate: _nextDue,
        cancellationNoticeDays: notice,
        renewalDate: e?.renewalDate,
        status: e?.status ?? 'active',
        detectionSource: e?.detectionSource ?? 'manual',
        confidenceScore: e?.confidenceScore ?? 100,
        kind: _kind,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final cats = ref.watch(categoriesProvider).value ?? const <Category>[];
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(widget.existing == null ? l.contractNew : l.contractEdit, style: context.text.titleLarge),
        const SizedBox(height: 16),
        TextField(
          controller: _name,
          decoration: InputDecoration(labelText: l.name),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _provider,
          decoration: InputDecoration(labelText: l.contractProvider),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _amount,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))],
          style: dataStyle(context, size: 16),
          decoration: InputDecoration(labelText: l.amount),
        ),
        const SizedBox(height: 12),
        SegmentedButton<String>(
          segments: [
            ButtonSegment(value: 'expense', label: Text(l.contractKind('expense'))),
            ButtonSegment(value: 'income', label: Text(l.contractKind('income'))),
          ],
          selected: {_kind},
          onSelectionChanged: (s) => setState(() => _kind = s.first),
          showSelectedIcon: false,
        ),
        const SizedBox(height: 12),
        SegmentedButton<String>(
          segments: [
            for (final i in const ['monthly', 'quarterly', 'yearly'])
              ButtonSegment(value: i, label: Text(l.contractInterval(i))),
          ],
          selected: {_interval == 'custom' ? 'monthly' : _interval},
          onSelectionChanged: (s) => setState(() => _interval = s.first),
          showSelectedIcon: false,
        ),
        const SizedBox(height: 12),
        DropdownButtonFormField<String?>(
          initialValue: _categoryId,
          decoration: InputDecoration(labelText: l.category),
          items: [
            DropdownMenuItem(value: null, child: Text(l.none)),
            for (final c in cats) DropdownMenuItem(value: c.id, child: Text(categoryLabel(context, c))),
          ],
          onChanged: (v) => setState(() => _categoryId = v),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _notice,
          keyboardType: TextInputType.number,
          inputFormatters: [FilteringTextInputFormatter.digitsOnly],
          decoration: InputDecoration(labelText: l.contractNoticeDays),
        ),
        const SizedBox(height: 12),
        ListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(l.contractNextDue),
          subtitle: Text(_nextDue == null ? '—' : Dates.short(_nextDue!, context.localeTag)),
          trailing: const Icon(Icons.event_outlined),
          onTap: () async {
            final now = DateTime.now();
            final d = await showDatePicker(
              context: context,
              initialDate: _nextDue ?? now,
              firstDate: DateTime(now.year - 1),
              lastDate: DateTime(now.year + 5),
            );
            if (d != null) setState(() => _nextDue = DateTime.utc(d.year, d.month, d.day));
          },
        ),
        if (_error != null)
          Text(
            _error!,
            style: TextStyle(color: context.tokens.critical, fontWeight: FontWeight.w600),
          ),
        const SizedBox(height: 16),
        FilledButton(onPressed: _submit, child: Text(l.save)),
      ],
    );
  }
}

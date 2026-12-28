import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/client.dart';
import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../data/views.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';
import '../dashboard/workspace_switcher.dart';

const _commonCurrencies = ['EUR', 'CHF', 'USD', 'GBP'];

/// Creates or changes a combined view: its name, its sources and its currency.
Future<void> showViewEditor(BuildContext context, {CombinedView? view}) => showOmertaSheet<void>(
  context,
  initial: 0.94,
  detents: const [0.6, 0.94],
  builder: (context, scroll) => _ViewEditor(view: view, scroll: scroll),
);

class _ViewEditor extends ConsumerStatefulWidget {
  const _ViewEditor({required this.view, required this.scroll});
  final CombinedView? view;
  final ScrollController scroll;

  @override
  ConsumerState<_ViewEditor> createState() => _ViewEditorState();
}

class _ViewEditorState extends ConsumerState<_ViewEditor> {
  late final _name = TextEditingController(text: widget.view?.name);
  late final List<Workspace> _all = [
    ...ref.read(workspacesProvider).value ?? const <Workspace>[],
    ...ref.read(sharedWorkspacesProvider),
  ];
  late final Set<String> _picked = widget.view == null
      ? {for (final w in _all) w.id}
      : {for (final s in widget.view!.sources) s.id};
  late String _currency = widget.view?.targetCurrency ?? _all.firstOrNull?.defaultCurrency ?? 'EUR';
  late bool _start = widget.view?.start ?? false;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _run(Future<void> Function(OmertaApi api) work) async {
    final api = ref.read(apiProvider);
    if (api == null) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await work(api);
      if (mounted) Navigator.pop(context);
    } catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = describeError(context, e);
        });
      }
    }
  }

  Future<void> _save() => _run((api) async {
    final body = CombinedViewRequest(
      name: _name.text.trim(),
      targetCurrency: _currency,
      start: _start,
      sourceIds: [
        for (final w in _all)
          if (_picked.contains(w.id)) w.id,
      ],
    );
    final old = widget.view;
    final saved = old == null ? await api.createView(body: body) : await api.updateView(old.id, body: body);
    refreshViews(ref);
    await ref.read(viewsProvider.future);
    ref.read(chosenViewProvider.notifier).set(saved.id);
  });

  Future<void> _delete() => _run((api) async {
    await api.deleteView(widget.view!.id);
    ref.read(chosenViewProvider.notifier).set('');
    refreshViews(ref);
  });

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final shares = {for (final s in ref.watch(sharedEntriesProvider)) s.id};
    final currencies = {_currency, for (final w in _all) w.defaultCurrency, ..._commonCurrencies}.toList();
    return ListView(
      controller: widget.scroll,
      padding: EdgeInsets.fromLTRB(20, 0, 20, 20 + MediaQuery.viewInsetsOf(context).bottom),
      children: [
        Text(l.viewEditorTitle, style: context.text.titleLarge),
        const SizedBox(height: 6),
        Text(l.viewEditorHint, style: context.text.bodySmall),
        const SizedBox(height: 16),
        TextField(
          controller: _name,
          maxLength: 60,
          decoration: InputDecoration(labelText: l.viewNameLabel, hintText: l.viewTotal, counterText: ''),
        ),
        GroupHeader(l.viewSources),
        for (final w in _all)
          CheckboxListTile(
            value: _picked.contains(w.id),
            onChanged: (on) => setState(() => on! ? _picked.add(w.id) : _picked.remove(w.id)),
            secondary: WorkspaceMark(kind: shares.contains(w.id) ? 'share' : w.kind),
            title: Text(w.name, maxLines: 1, overflow: TextOverflow.ellipsis),
            contentPadding: const EdgeInsets.symmetric(horizontal: 4),
          ),
        GroupHeader(l.viewCurrency),
        Wrap(
          spacing: 8,
          children: [
            for (final c in currencies)
              ChoiceChip(label: Text(c), selected: c == _currency, onSelected: (_) => setState(() => _currency = c)),
          ],
        ),
        SwitchListTile.adaptive(
          value: _start,
          onChanged: (v) => setState(() => _start = v),
          title: Text(l.viewStart),
          contentPadding: const EdgeInsets.symmetric(horizontal: 4),
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: Text(_error!, style: TextStyle(color: context.tokens.critical)),
          ),
        const SizedBox(height: 8),
        FilledButton(onPressed: _busy || _picked.isEmpty ? null : _save, child: Text(l.save)),
        if (widget.view != null)
          TextButton(
            onPressed: _busy ? null : _delete,
            child: Text(l.viewDelete, style: TextStyle(color: context.tokens.critical)),
          ),
      ],
    );
  }
}

/// Review of the transfers between the sources: confirm, reject, undo.
Future<void> showViewTransfers(BuildContext context) =>
    showOmertaSheet<void>(context, initial: 0.94, builder: (context, scroll) => _ViewTransfers(scroll: scroll));

class _ViewTransfers extends ConsumerStatefulWidget {
  const _ViewTransfers({required this.scroll});
  final ScrollController scroll;

  @override
  ConsumerState<_ViewTransfers> createState() => _ViewTransfersState();
}

class _ViewTransfersState extends ConsumerState<_ViewTransfers> {
  bool _busy = false;

  Future<void> _decide(ViewTransfer p, String decision) async {
    final api = ref.read(apiProvider);
    final view = ref.read(activeViewProvider);
    if (api == null || view == null) return;
    setState(() => _busy = true);
    try {
      await api.decideViewTransfer(
        view.id,
        body: ViewTransferDecisionRequest(fromId: p.from.transaction.id, toId: p.to.transaction.id, decision: decision),
      );
      Haptics.selection();
      refreshViews(ref);
    } catch (e) {
      if (mounted) toast(context, describeError(context, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final loc = context.localeTag;
    final sources = {for (final s in ref.watch(activeViewProvider)?.sources ?? const <ViewSource>[]) s.id: s};

    Widget side(ViewTransaction t) => Expanded(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SourceLabel(sources[t.sourceId]),
          Text(
            _who(context, t.transaction),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: context.text.titleSmall,
          ),
          Text(Dates.short(t.transaction.bookingDate, loc), style: context.text.bodySmall),
        ],
      ),
    );

    List<Widget> section(String title, List<ViewTransfer> pairs, List<(String, String)> actions) => [
      if (pairs.isNotEmpty) GroupHeader(title),
      for (final p in pairs)
        Padding(
          padding: const EdgeInsets.only(bottom: 14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  side(p.from),
                  const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 8),
                    child: Icon(Icons.arrow_forward_rounded, size: 18),
                  ),
                  side(p.to),
                ],
              ),
              const SizedBox(height: 4),
              Wrap(
                spacing: 8,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  AmountText(p.to.transaction.amountMinor, p.to.transaction.currency),
                  if (p.reason != null) Text(l.viewReason(p.reason!), style: context.text.bodySmall),
                  for (final (label, decision) in actions)
                    decision == 'confirmed'
                        ? FilledButton(onPressed: _busy ? null : () => _decide(p, decision), child: Text(label))
                        : OutlinedButton(onPressed: _busy ? null : () => _decide(p, decision), child: Text(label)),
                ],
              ),
            ],
          ),
        ),
    ];

    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 28),
      children: [
        Text(l.viewTransfers, style: context.text.titleLarge),
        const SizedBox(height: 6),
        Text(l.viewTransfersHint, style: context.text.bodySmall),
        AsyncBody(
          value: ref.watch(viewTransfersProvider),
          onRetry: () => ref.invalidate(viewTransfersProvider),
          builder: (t) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (t.matched.isEmpty && t.suggestions.isEmpty && t.rejected.isEmpty)
                EmptyState(icon: Icons.swap_horiz_rounded, title: l.viewNoTransfers),
              ...section(l.viewSuggestions, t.suggestions, [(l.viewYes, 'confirmed'), (l.viewNo, 'rejected')]),
              ...section(l.viewMatched, t.matched, [(l.viewNo, 'rejected')]),
              ...section(l.viewNo, t.rejected, [(l.viewUndo, 'auto')]),
            ],
          ),
        ),
      ],
    );
  }
}

String _who(BuildContext context, Transaction t) {
  final n = (t.merchantName ?? t.counterpartyName ?? '').trim();
  return n.isNotEmpty ? n : (t.remittanceInfo ?? context.l10n.txUnknownCounterparty);
}

/// A booking of a view: read only, with the way to its own workspace.
Future<void> showViewBooking(BuildContext context, WidgetRef ref, ViewTransaction x, Map<String, ViewSource> sources) {
  Haptics.light();
  final t = x.transaction;
  final source = sources[x.sourceId];
  return showModalBottomSheet<void>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (ctx) {
      final l = ctx.l10n;
      return SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(_who(ctx, t), style: ctx.text.titleLarge),
              const SizedBox(height: 4),
              AmountText(t.amountMinor, t.currency, size: 24, signed: true, colorize: !x.transfer),
              const SizedBox(height: 10),
              SourceLabel(source),
              Text(Dates.short(t.bookingDate, ctx.localeTag), style: ctx.text.bodySmall),
              if ((t.remittanceInfo ?? '').isNotEmpty) ...[const SizedBox(height: 10), Text(t.remittanceInfo!)],
              if (x.partner != null) ...[
                const SizedBox(height: 10),
                Text(
                  '${l.viewTransfer}: ${sourceName(l, sources[x.partner!.sourceId])} (${l.viewReason(x.partner!.reason)})',
                  style: ctx.text.bodySmall,
                ),
              ],
              const SizedBox(height: 16),
              if (source != null)
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton.icon(
                    icon: const Icon(Icons.open_in_new_rounded, size: 18),
                    label: Text(l.viewOpenIn(sourceName(l, source))),
                    onPressed: () {
                      final router = GoRouter.of(context);
                      Navigator.pop(ctx);
                      selectWorkspace(ref, x.sourceId);
                      router.push('/transactions/${t.id}', extra: t);
                    },
                  ),
                ),
            ],
          ),
        ),
      );
    },
  );
}

/// Which source something comes from: a small mark and its name.
class SourceLabel extends StatelessWidget {
  const SourceLabel(this.source, {super.key, this.suffix = ''});
  final ViewSource? source;

  /// More about the row, after the name.
  final String suffix;

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      WorkspaceMark(kind: sourceKind(source), size: 16),
      const SizedBox(width: 6),
      Flexible(
        child: Text(
          [sourceName(context.l10n, source), if (suffix.isNotEmpty) suffix].join(' · '),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: context.text.bodySmall,
        ),
      ),
    ],
  );
}

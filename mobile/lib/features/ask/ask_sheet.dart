import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../core/preferences.dart';
import '../../data/ai.dart';
import '../../data/category_names.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/sheets.dart';

/// A question about the bookings. The AI only translates it, the server computes the answer.
Future<void> showAskSheet(BuildContext context) => showOmertaSheet<void>(
  context,
  initial: 0.8,
  detents: const [0.8, 0.94],
  builder: (ctx, scroll) => AskSheet(scroll: scroll),
);

const _showSentKey = 'ask_show_sent';

class AskSheet extends ConsumerStatefulWidget {
  const AskSheet({super.key, required this.scroll});
  final ScrollController scroll;
  @override
  ConsumerState<AskSheet> createState() => _AskSheetState();
}

class _AskSheetState extends ConsumerState<AskSheet> {
  final _question = TextEditingController();
  late bool _showSent = ref.read(sharedPreferencesProvider).getBool(_showSentKey) ?? true;
  AskSent? _sent;
  AskResponse? _result;
  String _error = '';
  bool _busy = false;

  @override
  void dispose() {
    _question.dispose();
    super.dispose();
  }

  /// A preview and an answer belong to exactly one question.
  void _changed() => setState(() {
    _sent = null;
    _result = null;
    _error = '';
  });

  Future<void> _ask({required bool preview}) async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    final question = _question.text.trim();
    if (ws == null || api == null || question.isEmpty || _busy) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = '';
      _result = null;
    });
    try {
      final r = await api.askOmerta(
        ws.id,
        body: AskRequest(question: question, preview: preview),
      );
      if (!mounted) return;
      setState(() {
        _sent = preview ? r.sent : null;
        _result = preview ? null : r;
      });
    } catch (e) {
      if (mounted) setState(() => _error = aiError(context, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final sent = _sent;
    final result = _result;
    return ListView(
      controller: widget.scroll,
      padding: EdgeInsets.fromLTRB(20, 0, 20, 24 + MediaQuery.viewInsetsOf(context).bottom),
      children: [
        Text(l.askTitle, style: context.text.titleLarge),
        const SizedBox(height: 6),
        Text(l.askIntro, style: context.text.bodySmall),
        const SizedBox(height: 14),
        TextField(
          controller: _question,
          enabled: !_busy,
          maxLength: 300,
          minLines: 1,
          maxLines: 3,
          textInputAction: TextInputAction.send,
          decoration: InputDecoration(labelText: l.askLabel, hintText: l.askExample2, counterText: ''),
          onChanged: (_) => _changed(),
          onSubmitted: (_) => _ask(preview: _showSent),
        ),
        CheckboxListTile.adaptive(
          contentPadding: EdgeInsets.zero,
          controlAffinity: ListTileControlAffinity.leading,
          title: Text(l.askShowSent, style: context.text.bodySmall),
          value: _showSent,
          onChanged: (v) {
            setState(() => _showSent = v ?? true);
            ref.read(sharedPreferencesProvider).setBool(_showSentKey, _showSent);
          },
        ),
        if (_question.text.isEmpty)
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final ex in [l.askExample1, l.askExample2, l.askExample3, l.askExample4])
                ActionChip(
                  label: Text(ex, softWrap: true, maxLines: 2),
                  onPressed: () {
                    _question.text = ex;
                    _changed();
                  },
                ),
            ],
          )
        else if (sent == null)
          FilledButton(
            onPressed: _busy || _question.text.trim().isEmpty ? null : () => _ask(preview: _showSent),
            child: Text(_busy ? l.askBusy : l.askSubmit),
          ),
        if (_error.isNotEmpty) ...[const SizedBox(height: 14), AiErrorText(_error)],
        if (sent != null) ...[
          const SizedBox(height: 4),
          _Preview(sent: sent, busy: _busy, onSend: () => _ask(preview: false)),
        ],
        if (result != null) ...[
          const SizedBox(height: 18),
          if (result.answer == null)
            Text(l.askNotUnderstood, style: context.text.bodyMedium)
          else
            _Answer(answer: result.answer!),
        ],
      ],
    );
  }
}

/// What the AI provider would get, word for word.
class _Preview extends StatelessWidget {
  const _Preview({required this.sent, required this.busy, required this.onSend});
  final AskSent sent;
  final bool busy;
  final VoidCallback onSend;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return GlassCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.shield_outlined, size: 20, color: context.tokens.positive),
              const SizedBox(width: 8),
              Expanded(child: Text(l.askSentTitle, style: context.text.titleSmall)),
            ],
          ),
          const SizedBox(height: 10),
          Text(sent.question, style: dataStyle(context, size: 13)),
          const SizedBox(height: 8),
          Text(
            sent.question.contains('PERSON_') ? '${l.askSentNote} ${l.askSentNames}' : l.askSentNote,
            style: context.text.bodySmall,
          ),
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            shape: const Border(),
            title: Text(l.askSentFull, style: context.text.bodySmall?.copyWith(color: context.colors.primary)),
            children: [
              SelectableText(
                '${sent.system}\n\n${sent.message}',
                style: dataStyle(context, size: 11, weight: FontWeight.w500),
              ),
            ],
          ),
          const SizedBox(height: 8),
          FilledButton.icon(
            onPressed: busy ? null : onSend,
            icon: const Icon(Icons.send_rounded, size: 18),
            label: Text(busy ? l.askBusy : l.askSend),
          ),
        ],
      ),
    );
  }
}

class _Answer extends ConsumerWidget {
  const _Answer({required this.answer});
  final AskAnswer answer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final q = answer.query;
    final locale = context.localeTag;
    final isCount = q.kind == 'count';
    final understood = [
      l.askKind(q.kind),
      if (q.kind != 'balance' && q.kind != 'contracts') l.askPeriod(q.period),
      if (q.category.isNotEmpty) categoryText(context, q.category),
      if (q.merchant.isNotEmpty) q.merchant,
      if (q.groupBy.isNotEmpty) l.askGroup(q.groupBy),
    ].join(' · ');
    String value(AskLine a, [int? count]) {
      if (isCount) return l.askPayments(count ?? a.count);
      final amount = Money.format(a.amountMinor, a.currency, locale);
      return q.kind == 'contracts' ? '$amount ${l.askPerMonth}' : amount;
    }

    String label(AskLine a) {
      final name = a.label ?? '';
      if (name.isEmpty) return l.txUncategorized;
      return q.groupBy == 'category' || q.kind == 'budget' ? categoryText(context, name) : name;
    }

    final totals = isCount ? answer.totals.take(1) : answer.totals;
    final groups = answer.groups ?? const <AskLine>[];
    final bookings = answer.bookings ?? const <AskBooking>[];
    return Semantics(
      liveRegion: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text('${l.askUnderstood}: $understood', style: context.text.bodySmall),
          const SizedBox(height: 10),
          if (totals.isEmpty) Text(l.askNothing),
          for (final t in totals) ...[
            Text(value(t, answer.bookingCount), style: dataStyle(context, size: 26, weight: FontWeight.w700)),
            if ((t.label ?? '').isNotEmpty) Text(t.label!, style: context.text.bodySmall),
          ],
          if (groups.isNotEmpty) ...[
            const SizedBox(height: 10),
            SectionCard(
              children: [
                for (final g in groups)
                  _Line(
                    left: Text(label(g), overflow: TextOverflow.ellipsis),
                    right: value(g),
                  ),
              ],
            ),
          ],
          if (bookings.isNotEmpty)
            ExpansionTile(
              tilePadding: EdgeInsets.zero,
              shape: const Border(),
              title: Text(
                l.askBookings(answer.bookingCount),
                style: context.text.bodyMedium?.copyWith(color: context.colors.primary),
              ),
              children: [
                for (final b in bookings)
                  InkWell(
                    onTap: () {
                      ref.read(txFilterProvider.notifier).set(TxFilter(search: b.name));
                      final router = GoRouter.of(context);
                      Navigator.pop(context);
                      router.go('/transactions');
                    },
                    child: _Line(
                      left: Text('${Dates.short(b.date, locale)}  ${b.name}', overflow: TextOverflow.ellipsis),
                      right: Money.format(b.amountMinor, b.currency, locale),
                    ),
                  ),
                if (answer.bookingCount > bookings.length)
                  Text(l.askBookingsLimited(bookings.length, answer.bookingCount), style: context.text.bodySmall),
              ],
            ),
          const SizedBox(height: 10),
          Text(l.askCheck, style: context.text.bodySmall),
        ],
      ),
    );
  }
}

class _Line extends StatelessWidget {
  const _Line({required this.left, required this.right});
  final Widget left;
  final String right;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 10),
    child: Row(
      children: [
        Expanded(child: left),
        const SizedBox(width: 12),
        Text(right, style: dataStyle(context, size: 13)),
      ],
    ),
  );
}

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';

/// Rules (scope write:rules) and categories. Applying rules to history is an admin action.
class RulesScreen extends ConsumerWidget {
  const RulesScreen({super.key});

  Future<void> _edit(BuildContext context, WidgetRef ref, {Rule? rule}) async {
    final body = await showOmertaSheet<RuleRequest>(
      context,
      initial: 0.85,
      detents: const [0.85, 0.94],
      builder: (ctx, scroll) => _RuleForm(scroll: scroll, rule: rule),
    );
    if (body == null || !context.mounted) return;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    try {
      rule == null ? await api.createRule(ws.id, body: body) : await api.updateRule(ws.id, rule.id, body: body);
      Haptics.success();
      ref.invalidate(rulesProvider);
    } catch (e) {
      if (context.mounted) toast(context, describeError(context, e));
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final rules = ref.watch(rulesProvider);
    final cats = ref.watch(categoriesProvider);
    final names = ref.watch(categoryNamesProvider);
    final edit = ref.watch(accessProvider).edit;
    return OmertaPage(
      title: l.rulesTitle,
      onRefresh: () async {
        ref.invalidate(rulesProvider);
        ref.invalidate(categoriesProvider);
      },
      actions: [
        if (edit)
          IconButton(tooltip: l.ruleNew, onPressed: () => _edit(context, ref), icon: const Icon(Icons.add_rounded)),
      ],
      slivers: [
        if (edit)
          SliverBox(
            FilledButton.tonalIcon(
              icon: const Icon(Icons.playlist_add_check_rounded),
              label: Text(l.rulesApply),
              onPressed: () async {
                final ws = ref.read(activeWorkspaceProvider)!;
                final api = ref.read(apiProvider)!;
                final r = await runAdmin(context, ref, title: l.rulesApply, action: () => api.applyRules(ws.id));
                if (r == null) return;
                refreshWorkspaceData(ref);
                if (context.mounted) toast(context, l.rulesApplied(r.transactionsUpdated));
              },
            ),
          ),
        SliverBox(
          AsyncBody<List<Rule>>(
            value: rules,
            onRetry: () => ref.invalidate(rulesProvider),
            builder: (list) => list.isEmpty
                ? EmptyState(icon: Icons.rule_rounded, title: l.rulesNone, message: l.rulesNoneHint)
                : GlassCard(
                    padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                    child: Column(
                      children: [
                        for (final r in list)
                          ListTile(
                            title: Text(r.name),
                            subtitle: Text(_describe(context, r, names), maxLines: 2, overflow: TextOverflow.ellipsis),
                            leading: Switch.adaptive(
                              value: r.enabled,
                              onChanged: !edit
                                  ? null
                                  : (v) async {
                                      final ws = ref.read(activeWorkspaceProvider)!;
                                      try {
                                        await ref
                                            .read(apiProvider)!
                                            .updateRule(
                                              ws.id,
                                              r.id,
                                              body: RuleRequest(
                                                name: r.name,
                                                priority: r.priority,
                                                enabled: v,
                                                matchConditions: r.matchConditions,
                                                actions: r.actions,
                                              ),
                                            );
                                        ref.invalidate(rulesProvider);
                                      } catch (e) {
                                        if (context.mounted) toast(context, describeError(context, e));
                                      }
                                    },
                            ),
                            trailing: !edit
                                ? null
                                : IconButton(
                                    tooltip: l.delete,
                                    icon: Icon(Icons.delete_outline_rounded, color: context.tokens.critical),
                                    onPressed: () async {
                                      final ok = await confirmAction(
                                        context,
                                        title: l.ruleDeleteTitle(r.name),
                                        confirmLabel: l.delete,
                                        destructive: true,
                                      );
                                      if (!ok) return;
                                      try {
                                        await ref
                                            .read(apiProvider)!
                                            .deleteRule(ref.read(activeWorkspaceProvider)!.id, r.id);
                                        ref.invalidate(rulesProvider);
                                      } catch (e) {
                                        if (context.mounted) toast(context, describeError(context, e));
                                      }
                                    },
                                  ),
                            onTap: edit ? () => _edit(context, ref, rule: r) : null,
                          ),
                      ],
                    ),
                  ),
          ),
        ),
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(l.categoriesTitle),
              AsyncBody<List<Category>>(
                value: cats,
                onRetry: () => ref.invalidate(categoriesProvider),
                builder: (list) => GlassCard(
                  child: Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [for (final c in list) StatusPill(c.name, tone: c.isSystem ? Tone.neutral : Tone.brass)],
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  static String _describe(BuildContext context, Rule r, Map<String, String> names) {
    final l = context.l10n;
    final m = r.matchConditions;
    final a = r.actions;
    final when = [
      if (m.counterpartyContains != null) l.ruleWhenCounterparty(m.counterpartyContains!),
      if (m.remittanceContains != null) l.ruleWhenRemittance(m.remittanceContains!),
      if (m.direction != null) l.ruleWhenDirection(m.direction!),
    ].join(', ');
    final then = [
      if (a.assignCategoryId != null) '→ ${names[a.assignCategoryId] ?? '—'}',
      if (a.renameCounterparty != null) l.ruleRename(a.renameCounterparty!),
      if (a.markInternalTransfer == true) l.txTransfer,
    ].join(', ');
    return [if (when.isNotEmpty) when, if (then.isNotEmpty) then].join('  ');
  }
}

class _RuleForm extends ConsumerStatefulWidget {
  const _RuleForm({required this.scroll, this.rule});
  final ScrollController scroll;
  final Rule? rule;
  @override
  ConsumerState<_RuleForm> createState() => _RuleFormState();
}

class _RuleFormState extends ConsumerState<_RuleForm> {
  late final _name = TextEditingController(text: widget.rule?.name);
  late final _counterparty = TextEditingController(text: widget.rule?.matchConditions.counterpartyContains);
  late final _remittance = TextEditingController(text: widget.rule?.matchConditions.remittanceContains);
  late String? _direction = widget.rule?.matchConditions.direction;
  late String? _category = widget.rule?.actions.assignCategoryId;
  late bool _transfer = widget.rule?.actions.markInternalTransfer ?? false;

  String? _t(TextEditingController c) => c.text.trim().isEmpty ? null : c.text.trim();

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final cats = ref.watch(categoriesProvider).value ?? const <Category>[];
    final valid =
        _name.text.trim().isNotEmpty &&
        (_t(_counterparty) != null || _t(_remittance) != null) &&
        (_category != null || _transfer);
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(widget.rule == null ? l.ruleNew : l.ruleEdit, style: context.text.titleLarge),
        const SizedBox(height: 16),
        TextField(
          controller: _name,
          decoration: InputDecoration(labelText: l.name),
          onChanged: (_) => setState(() {}),
        ),
        GroupHeader(l.ruleWhen),
        TextField(
          controller: _counterparty,
          decoration: InputDecoration(labelText: l.ruleCounterpartyContains),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _remittance,
          decoration: InputDecoration(labelText: l.ruleRemittanceContains),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 12),
        SegmentedButton<String?>(
          showSelectedIcon: false,
          segments: [
            ButtonSegment(value: null, label: Text(l.all)),
            ButtonSegment(value: 'debit', label: Text(l.txExpenses)),
            ButtonSegment(value: 'credit', label: Text(l.txIncome)),
          ],
          selected: {_direction},
          onSelectionChanged: (s) => setState(() => _direction = s.first),
        ),
        GroupHeader(l.ruleThen),
        DropdownButtonFormField<String?>(
          initialValue: _category,
          decoration: InputDecoration(labelText: l.category),
          items: [
            DropdownMenuItem(value: null, child: Text(l.none)),
            for (final c in cats) DropdownMenuItem(value: c.id, child: Text(c.name)),
          ],
          onChanged: (v) => setState(() => _category = v),
        ),
        SwitchListTile.adaptive(
          contentPadding: EdgeInsets.zero,
          title: Text(l.txMarkTransfer),
          value: _transfer,
          onChanged: (v) => setState(() => _transfer = v),
        ),
        const SizedBox(height: 16),
        FilledButton(
          onPressed: !valid
              ? null
              : () => Navigator.pop(
                  context,
                  RuleRequest(
                    name: _name.text.trim(),
                    priority: widget.rule?.priority ?? 100,
                    enabled: widget.rule?.enabled ?? true,
                    matchConditions: RuleConditions(
                      counterpartyContains: _t(_counterparty),
                      remittanceContains: _t(_remittance),
                      direction: _direction,
                    ),
                    actions: RuleActions(assignCategoryId: _category, markInternalTransfer: _transfer ? true : null),
                  ),
                ),
          child: Text(l.save),
        ),
      ],
    );
  }
}

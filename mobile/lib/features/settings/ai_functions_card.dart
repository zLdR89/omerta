import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';

/// What the active workspace uses AI for, and whether it waits for a click.
class AiFunctionsCard extends ConsumerStatefulWidget {
  const AiFunctionsCard({super.key});
  @override
  ConsumerState<AiFunctionsCard> createState() => _AiFunctionsCardState();
}

class _AiFunctionsCardState extends ConsumerState<AiFunctionsCard> {
  bool _busy = false;

  Future<void> _save(WorkspaceUpdateRequest patch) async {
    final l = context.l10n;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    setState(() => _busy = true);
    final r = await runAdmin(
      context,
      ref,
      title: l.aiFunctionsTitle(ws.name),
      action: () => api.updateWorkspace(ws.id, body: patch),
    );
    ref.invalidate(workspaceListProvider);
    if (!mounted) return;
    setState(() => _busy = false);
    if (r != null) toast(context, l.saved);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final ws = ref.watch(activeWorkspaceProvider);
    if (ws == null) return const SizedBox.shrink();
    final owner = ref.watch(accessProvider).manage;
    final categories = ws.aiCategories ?? 'click';
    Widget choice(String label, String hint, String value, List<String> options, ValueChanged<String> onChanged) =>
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            DropdownButtonFormField<String>(
              key: ValueKey('$label $value'),
              isExpanded: true,
              initialValue: value,
              decoration: InputDecoration(labelText: label),
              items: [for (final o in options) DropdownMenuItem(value: o, child: Text(l.aiSwitch(o)))],
              onChanged: !owner || _busy ? null : (v) => v == null || v == value ? null : onChanged(v),
            ),
            const SizedBox(height: 6),
            Text(hint, style: context.text.bodySmall),
          ],
        );
    return GlassCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(l.aiFunctionsTitle(ws.name), style: context.text.titleSmall),
          const SizedBox(height: 6),
          Text(l.aiFunctionsHint, style: context.text.bodySmall),
          const SizedBox(height: 16),
          choice(
            l.aiFnCategories,
            categories == 'auto' ? '${l.aiFnCategoriesHint} ${l.aiFnAutoHint}' : l.aiFnCategoriesHint,
            categories,
            const ['off', 'click', 'auto'],
            (v) => _save(WorkspaceUpdateRequest(aiCategories: v)),
          ),
          const SizedBox(height: 16),
          choice(l.askTitle, l.aiFnQuestionsHint, ws.aiQuestions ?? 'click', const [
            'off',
            'click',
          ], (v) => _save(WorkspaceUpdateRequest(aiQuestions: v))),
        ],
      ),
    );
  }
}

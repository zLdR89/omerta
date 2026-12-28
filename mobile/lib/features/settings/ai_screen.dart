import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';
import 'ai_functions_card.dart';

/// AI status and functions, MCP/API tokens. A new token is shown once and never stored on the device.
class AiScreen extends ConsumerWidget {
  const AiScreen({super.key});

  Future<void> _create(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final input = await showOmertaSheet<TokenCreateRequest>(
      context,
      initial: 0.8,
      detents: const [0.8, 0.94],
      builder: (ctx, scroll) => _TokenForm(scroll: scroll),
    );
    if (input == null || !context.mounted) return;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final raw = await runAdmin<String>(
      context,
      ref,
      title: l.tokenNew,
      subject: input.name,
      action: () async => (await api.createWorkspaceToken(ws.id, body: input)).rawToken,
    );
    if (raw == null || !context.mounted) return;
    ref.invalidate(workspaceTokensProvider);
    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(l.tokenCreated),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(l.tokenShownOnce),
            const SizedBox(height: 12),
            SelectableText(raw, style: dataStyle(ctx, size: 13)),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () async {
              await Clipboard.setData(ClipboardData(text: raw));
              if (ctx.mounted) toast(ctx, l.copied);
            },
            child: Text(l.copy),
          ),
          FilledButton(onPressed: () => Navigator.pop(ctx), child: Text(l.done)),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final status = ref.watch(systemStatusProvider);
    final tokens = ref.watch(workspaceTokensProvider);
    final host = ref.watch(sessionProvider)?.baseUrl ?? '';
    return OmertaPage(
      title: l.aiTitle,
      onRefresh: () async {
        ref.invalidate(systemStatusProvider);
        ref.invalidate(workspaceTokensProvider);
      },
      actions: [
        IconButton(tooltip: l.tokenNew, onPressed: () => _create(context, ref), icon: const Icon(Icons.add_rounded)),
      ],
      slivers: [
        SliverBox(
          AsyncBody<SystemStatus>(
            value: status,
            onRetry: () => ref.invalidate(systemStatusProvider),
            builder: (s) => GlassCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      Icon(Icons.auto_awesome_outlined, color: context.colors.primary),
                      const SizedBox(width: 10),
                      Expanded(child: Text(l.aiCategorization, style: context.text.titleSmall)),
                      StatusPill(s.aiEnabled ? l.active : l.inactive, tone: s.aiEnabled ? Tone.positive : Tone.neutral),
                    ],
                  ),
                  if (s.aiEnabled) ...[
                    const SizedBox(height: 10),
                    Text('${l.aiModel}: ${s.aiModel}', style: dataStyle(context, size: 12, weight: FontWeight.w500)),
                    Text('${l.piiMode}: ${l.piiModeName(s.aiPiiMode)}', style: context.text.bodySmall),
                  ] else
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Text(l.aiDisabledHint, style: context.text.bodySmall),
                    ),
                  if (ref.watch(meProvider).value?.role == 'admin') ...[
                    const SizedBox(height: 12),
                    OutlinedButton.icon(
                      onPressed: () => context.go('/more/ai/provider'),
                      icon: const Icon(Icons.tune_rounded, size: 18),
                      label: Text(l.aiProviderTitle),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
        const SliverBox(AiFunctionsCard()),
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(l.mcpTitle),
              GlassCard(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(l.mcpHint, style: context.text.bodySmall),
                    const SizedBox(height: 8),
                    SelectableText('$host/mcp', style: dataStyle(context, size: 13)),
                  ],
                ),
              ),
              GroupHeader(l.tokensTitle),
              AsyncBody<List<APIToken>>(
                value: tokens,
                onRetry: () => ref.invalidate(workspaceTokensProvider),
                builder: (list) => list.isEmpty
                    ? GlassCard(child: Text(l.tokensNone, style: context.text.bodySmall))
                    : GlassCard(
                        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                        child: Column(
                          children: [
                            for (final t in list)
                              ListTile(
                                title: Row(
                                  children: [
                                    Flexible(child: Text(t.name, overflow: TextOverflow.ellipsis)),
                                    if (t.revokedAt != null) ...[
                                      const SizedBox(width: 8),
                                      StatusPill(l.revoked, tone: Tone.critical),
                                    ],
                                  ],
                                ),
                                subtitle: Text(
                                  '${t.tokenPrefix}… · ${t.scopes.join(', ')}${t.lastUsedAt == null ? '' : ' · ${l.lastUsed(Dates.short(t.lastUsedAt!, context.localeTag))}'}',
                                  style: dataStyle(
                                    context,
                                    size: 11,
                                    weight: FontWeight.w500,
                                    color: context.colors.onSurfaceVariant,
                                  ),
                                ),
                                trailing: t.revokedAt != null
                                    ? null
                                    : TextButton(
                                        style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
                                        onPressed: () async {
                                          final ok = await confirmAction(
                                            context,
                                            title: l.tokenRevokeTitle(t.name),
                                            confirmLabel: l.revoke,
                                            destructive: true,
                                          );
                                          if (!ok || !context.mounted) return;
                                          final ws = ref.read(activeWorkspaceProvider)!;
                                          final api = ref.read(apiProvider)!;
                                          final r = await runAdmin(
                                            context,
                                            ref,
                                            title: l.revoke,
                                            subject: t.name,
                                            action: () async {
                                              await api.revokeWorkspaceToken(ws.id, t.id);
                                              return true;
                                            },
                                          );
                                          if (r == true) ref.invalidate(workspaceTokensProvider);
                                        },
                                        child: Text(l.revoke),
                                      ),
                              ),
                          ],
                        ),
                      ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

const _tokenScopes = ['read:*', 'sync:trigger', 'write:transactions', 'write:rules', 'write:budgets'];

class _TokenForm extends StatefulWidget {
  const _TokenForm({required this.scroll});
  final ScrollController scroll;
  @override
  State<_TokenForm> createState() => _TokenFormState();
}

class _TokenFormState extends State<_TokenForm> {
  final _name = TextEditingController();
  final Set<String> _scopes = {'read:*'};
  String _pii = 'strict';

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(l.tokenNew, style: context.text.titleLarge),
        const SizedBox(height: 16),
        TextField(
          controller: _name,
          decoration: InputDecoration(labelText: l.name, hintText: 'Claude Desktop'),
          onChanged: (_) => setState(() {}),
        ),
        GroupHeader(l.scopes),
        for (final s in _tokenScopes)
          CheckboxListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            title: Text(s, style: dataStyle(context, size: 13)),
            value: _scopes.contains(s),
            onChanged: (v) => setState(() => v == true ? _scopes.add(s) : _scopes.remove(s)),
          ),
        GroupHeader(l.piiMode),
        SegmentedButton<String>(
          showSelectedIcon: false,
          segments: [
            for (final p in const ['strict', 'balanced', 'full'])
              ButtonSegment(value: p, label: Text(l.piiModeName(p))),
          ],
          selected: {_pii},
          onSelectionChanged: (s) => setState(() => _pii = s.first),
        ),
        const SizedBox(height: 18),
        FilledButton(
          onPressed: _name.text.trim().isEmpty || _scopes.isEmpty
              ? null
              : () => Navigator.pop(
                  context,
                  TokenCreateRequest(name: _name.text.trim(), scopes: _scopes.toList(), piiMode: _pii),
                ),
          child: Text(l.tokenCreate),
        ),
      ],
    );
  }
}

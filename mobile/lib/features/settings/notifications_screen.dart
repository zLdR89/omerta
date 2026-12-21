import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';

const notificationEvents = [
  'consent_expiring',
  'price_increase',
  'cancellation_deadline',
  'budget_exceeded',
  'weekly_digest',
  'monthly_digest',
];
const notificationPresets = ['home_assistant', 'ntfy', 'matrix', 'custom'];

final _deliveriesProvider = FutureProvider.family<List<NotificationDelivery>, String>(
  (ref, id) async => (await ref.api.listNotificationDeliveries(id)).deliveries,
);

/// Push channels (Home Assistant, ntfy, Matrix, webhook). Secrets are write-only.
class NotificationsScreen extends ConsumerWidget {
  const NotificationsScreen({super.key});

  Future<void> _edit(BuildContext context, WidgetRef ref, {NotificationChannel? ch}) async {
    final l = context.l10n;
    final r = await showOmertaSheet<_ChannelInput>(
      context,
      initial: 0.9,
      detents: const [0.9, 0.94],
      builder: (ctx, scroll) => _ChannelForm(scroll: scroll, channel: ch),
    );
    if (r == null || !context.mounted) return;
    final api = ref.read(apiProvider)!;
    final ok = await runAdmin(
      context,
      ref,
      title: ch == null ? l.channelNew : l.channelEdit,
      subject: r.name,
      action: () async {
        if (ch == null) {
          await api.createNotificationChannel(
            body: NotificationChannelCreateRequest(
              name: r.name,
              preset: r.preset,
              config: r.config,
              events: r.events,
              enabled: true,
            ),
          );
        } else {
          await api.updateNotificationChannel(
            ch.id,
            body: NotificationChannelUpdateRequest(
              name: r.name,
              preset: r.preset,
              config: r.config,
              events: r.events,
              enabled: ch.enabled,
            ),
          );
        }
        return true;
      },
    );
    if (ok == true) ref.invalidate(notificationChannelsProvider);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final channels = ref.watch(notificationChannelsProvider);
    return OmertaPage(
      title: l.notificationsTitle,
      onRefresh: () async => ref.invalidate(notificationChannelsProvider),
      actions: [
        IconButton(tooltip: l.channelNew, onPressed: () => _edit(context, ref), icon: const Icon(Icons.add_rounded)),
      ],
      slivers: [
        SliverBox(
          AsyncBody<List<NotificationChannel>>(
            value: channels,
            onRetry: () => ref.invalidate(notificationChannelsProvider),
            builder: (list) => list.isEmpty
                ? EmptyState(
                    icon: Icons.notifications_none_rounded,
                    title: l.channelsNone,
                    message: l.channelsNoneHint,
                    action: FilledButton(onPressed: () => _edit(context, ref), child: Text(l.channelNew)),
                  )
                : Column(
                    children: [
                      for (final c in list)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 10),
                          child: GlassCard(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                Row(
                                  children: [
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: [
                                          Text(c.name, style: context.text.titleSmall),
                                          Text(l.presetName(c.preset), style: context.text.bodySmall),
                                        ],
                                      ),
                                    ),
                                    StatusPill(
                                      c.enabled ? l.active : l.inactive,
                                      tone: c.enabled ? Tone.positive : Tone.neutral,
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 8),
                                Wrap(
                                  spacing: 6,
                                  runSpacing: 6,
                                  children: [for (final e in c.events) StatusPill(l.eventName(e), tone: Tone.neutral)],
                                ),
                                const SizedBox(height: 10),
                                Wrap(
                                  spacing: 8,
                                  runSpacing: 8,
                                  children: [
                                    FilledButton.tonal(
                                      onPressed: () async {
                                        final api = ref.read(apiProvider)!;
                                        final r = await runAdmin(
                                          context,
                                          ref,
                                          title: l.channelTest,
                                          subject: c.name,
                                          action: () => api.testNotificationChannel(c.id),
                                        );
                                        if (r != null && context.mounted) {
                                          Haptics.success();
                                          toast(
                                            context,
                                            r.simulated == true ? l.channelTestSimulated : l.channelTestSent,
                                          );
                                        }
                                      },
                                      child: Text(l.channelTest),
                                    ),
                                    OutlinedButton(
                                      onPressed: () => _edit(context, ref, ch: c),
                                      child: Text(l.edit),
                                    ),
                                    OutlinedButton(onPressed: () => _deliveries(context, c), child: Text(l.deliveries)),
                                    TextButton(
                                      style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
                                      onPressed: () async {
                                        final ok = await confirmAction(
                                          context,
                                          title: l.channelDeleteTitle(c.name),
                                          confirmLabel: l.delete,
                                          destructive: true,
                                        );
                                        if (!ok || !context.mounted) return;
                                        final api = ref.read(apiProvider)!;
                                        final r = await runAdmin(
                                          context,
                                          ref,
                                          title: l.delete,
                                          subject: c.name,
                                          action: () async {
                                            await api.deleteNotificationChannel(c.id);
                                            return true;
                                          },
                                        );
                                        if (r == true) ref.invalidate(notificationChannelsProvider);
                                      },
                                      child: Text(l.delete),
                                    ),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        ),
                    ],
                  ),
          ),
        ),
      ],
    );
  }

  void _deliveries(BuildContext context, NotificationChannel c) => showOmertaSheet<void>(
    context,
    initial: 0.6,
    detents: const [0.6, 0.94],
    builder: (ctx, scroll) => Consumer(
      builder: (ctx, ref, _) {
        final l = ctx.l10n;
        return ListView(
          controller: scroll,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
          children: [
            Text(l.deliveries, style: ctx.text.titleLarge),
            AsyncBody<List<NotificationDelivery>>(
              value: ref.watch(_deliveriesProvider(c.id)),
              onRetry: () => ref.invalidate(_deliveriesProvider(c.id)),
              builder: (list) => list.isEmpty
                  ? EmptyState(icon: Icons.outbox_outlined, title: l.deliveriesNone)
                  : Column(
                      children: [
                        for (final d in list)
                          ListTile(
                            contentPadding: EdgeInsets.zero,
                            leading: Icon(
                              d.status == 'sent' ? Icons.check_circle_outline_rounded : Icons.error_outline_rounded,
                              color: d.status == 'sent' ? ctx.tokens.positive : ctx.tokens.critical,
                            ),
                            title: Text(l.eventName(d.eventType)),
                            subtitle: Text(d.errorMessage ?? Dates.dateTime(d.sentAt, ctx.localeTag)),
                          ),
                      ],
                    ),
            ),
          ],
        );
      },
    ),
  );
}

class _ChannelInput {
  _ChannelInput(this.name, this.preset, this.config, this.events);
  final String name;
  final String preset;
  final NotificationChannelConfig? config;
  final List<String> events;
}

class _ChannelForm extends StatefulWidget {
  const _ChannelForm({required this.scroll, this.channel});
  final ScrollController scroll;
  final NotificationChannel? channel;
  @override
  State<_ChannelForm> createState() => _ChannelFormState();
}

class _ChannelFormState extends State<_ChannelForm> {
  late final _name = TextEditingController(text: widget.channel?.name);
  final _url = TextEditingController();
  final _token = TextEditingController();
  final _extra = TextEditingController();
  late String _preset = widget.channel?.preset ?? 'ntfy';
  late final Set<String> _events = {...?widget.channel?.events};

  String? _t(TextEditingController c) => c.text.trim().isEmpty ? null : c.text.trim();

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final editing = widget.channel != null;
    final extraLabel = switch (_preset) {
      'ntfy' => l.channelTopic,
      'matrix' => l.channelRoom,
      'home_assistant' => l.channelService,
      _ => l.channelHeader,
    };
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(editing ? l.channelEdit : l.channelNew, style: context.text.titleLarge),
        const SizedBox(height: 16),
        TextField(
          controller: _name,
          decoration: InputDecoration(labelText: l.name),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 12),
        DropdownButtonFormField<String>(
          initialValue: _preset,
          decoration: InputDecoration(labelText: l.channelType),
          items: [for (final p in notificationPresets) DropdownMenuItem(value: p, child: Text(l.presetName(p)))],
          onChanged: (v) => setState(() => _preset = v ?? 'ntfy'),
        ),
        const SizedBox(height: 12),
        if (editing)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(l.channelSecretsKept, style: context.text.bodySmall),
          ),
        TextField(
          controller: _url,
          keyboardType: TextInputType.url,
          autocorrect: false,
          decoration: InputDecoration(labelText: 'URL', hintText: 'https://'),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _token,
          obscureText: true,
          autocorrect: false,
          enableSuggestions: false,
          decoration: InputDecoration(labelText: l.channelToken),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _extra,
          autocorrect: false,
          decoration: InputDecoration(labelText: extraLabel),
        ),
        GroupHeader(l.channelEvents),
        for (final e in notificationEvents)
          CheckboxListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            title: Text(l.eventName(e)),
            value: _events.contains(e),
            onChanged: (v) => setState(() => v == true ? _events.add(e) : _events.remove(e)),
          ),
        const SizedBox(height: 12),
        FilledButton(
          onPressed: _name.text.trim().isEmpty || (!editing && _t(_url) == null)
              ? null
              : () {
                  final any = _t(_url) != null || _t(_token) != null || _t(_extra) != null;
                  final cfg = !any
                      ? null
                      : NotificationChannelConfig(
                          url: _t(_url),
                          token: _t(_token),
                          topic: _preset == 'ntfy' ? _t(_extra) : null,
                          roomId: _preset == 'matrix' ? _t(_extra) : null,
                          service: _preset == 'home_assistant' ? _t(_extra) : null,
                          headerName: _preset == 'custom' && _t(_token) != null
                              ? (_t(_extra) ?? 'Authorization')
                              : null,
                          headerValue: _preset == 'custom' ? _t(_token) : null,
                        );
                  Navigator.pop(context, _ChannelInput(_name.text.trim(), _preset, cfg, _events.toList()));
                },
          child: Text(l.save),
        ),
      ],
    );
  }
}

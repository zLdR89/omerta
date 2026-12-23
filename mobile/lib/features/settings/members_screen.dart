import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/client.dart';
import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/account_view.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';
import 'invite_sheet.dart';

void _reload(WidgetRef ref) {
  ref.invalidate(membersProvider);
  ref.invalidate(sharesProvider);
  ref.invalidate(invitesProvider);
  ref.invalidate(workspaceAuditProvider);
}

/// Runs an action on the active workspace and reloads the lists. Returns whether it worked.
Future<bool> _run(
  BuildContext context,
  WidgetRef ref, {
  required String title,
  String? subject,
  required Future<Object?> Function(OmertaApi api, String ws) action,
}) async {
  final api = ref.read(apiProvider)!;
  final ws = ref.read(activeWorkspaceProvider)!.id;
  final ok = await runAdmin<bool>(
    context,
    ref,
    title: title,
    subject: subject,
    action: () async {
      await action(api, ws);
      return true;
    },
  );
  _reload(ref);
  return ok == true;
}

/// "Alex: editor" and "share: view" from the server's log, with the level by its name.
String _auditDetail(BuildContext context, String detail) {
  final l = context.l10n;
  final m = RegExp(r'^(?:workspace: |share: |server$)?(.*?)(owner|editor|viewer|view|edit)?$').firstMatch(detail);
  final level = m?.group(2);
  return [
    m?.group(1) ?? detail,
    if (level != null) level == 'view' || level == 'edit' ? l.shareAccess(level) : l.memberRole(level),
  ].join();
}

/// Who is in the active workspace and which accounts are shared with whom.
class MembersScreen extends ConsumerWidget {
  const MembersScreen({super.key});

  Future<void> _leave(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final ok = await confirmAction(
      context,
      title: l.memberLeaveTitle(ref.read(activeWorkspaceProvider)?.name ?? ''),
      message: l.memberLeaveBody,
      confirmLabel: l.memberLeave,
      destructive: true,
    );
    if (!ok || !context.mounted) return;
    final api = ref.read(apiProvider)!;
    final ws = ref.read(activeWorkspaceProvider)!.id;
    final left = await runAdmin<bool>(
      context,
      ref,
      title: l.memberLeave,
      action: () async {
        await api.leaveWorkspace(ws);
        return true;
      },
    );
    if (left != true || !context.mounted) return;
    Navigator.of(context).maybePop();
    ref.invalidate(workspaceListProvider);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final manage = ref.watch(accessProvider).manage;
    final me = ref.watch(meProvider).value?.userId;
    final persons = ref.watch(personsProvider).value ?? const <Person>[];
    final accounts = {for (final a in ref.watch(accountsProvider).value ?? const <Account>[]) a.id: a};
    String accountName(String id) => accounts[id] == null ? '…' : accountTitle(accounts[id]!, l.accountType);

    Widget card(List<Widget> rows) => GlassCard(
      padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
      child: Column(children: rows),
    );
    Widget none(String text) => GlassCard(child: Text(text, style: context.text.bodySmall));

    return OmertaPage(
      title: l.membersTitle,
      onRefresh: () async => _reload(ref),
      actions: [
        if (manage)
          IconButton(
            tooltip: l.membersInvite,
            onPressed: () async {
              await showInviteSheet(context);
              _reload(ref);
            },
            icon: const Icon(Icons.person_add_alt_1_rounded),
          ),
      ],
      slivers: [
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(l.membersHint, style: context.text.bodySmall),
              GroupHeader(l.membersGroup),
              AsyncBody<List<Member>>(
                value: ref.watch(membersProvider),
                onRetry: () => ref.invalidate(membersProvider),
                builder: (members) => card([
                  for (final m in members)
                    ListTile(
                      leading: InitialBadge(InitialBadge.initialOf(m.name), circle: true),
                      title: Text(m.userId == me ? l.memberYou(m.name) : m.name),
                      subtitle: Text(
                        [
                          l.memberRole(m.role),
                          ?persons.where((p) => p.id == m.personId).firstOrNull?.name,
                          l.memberSince(Dates.short(m.joinedAt, loc)),
                        ].join(' · '),
                      ),
                      trailing: manage ? const Icon(Icons.chevron_right_rounded) : null,
                      onTap: manage
                          ? () => showOmertaSheet<void>(
                              context,
                              builder: (ctx, scroll) =>
                                  _MemberSheet(member: m, members: members, isMe: m.userId == me, scroll: scroll),
                            )
                          : null,
                    ),
                  if (members.length > 1)
                    ListTile(
                      leading: const SizedBox(width: 40, child: Icon(Icons.logout_rounded)),
                      title: Text(l.memberLeave),
                      onTap: () => _leave(context, ref),
                    ),
                ]),
              ),
              if (manage) ...[
                GroupHeader(l.sharesTitle),
                AsyncBody<List<Share>>(
                  value: ref.watch(sharesProvider),
                  onRetry: () => ref.invalidate(sharesProvider),
                  builder: (shares) => shares.isEmpty
                      ? none('${l.sharesNone} ${l.sharesHint}')
                      : card([
                          for (final s in shares)
                            ListTile(
                              leading: InitialBadge(InitialBadge.initialOf(s.name), circle: true, tone: Tone.info),
                              title: Text(s.name),
                              subtitle: Text(
                                '${l.shareAccess(s.access)} · ${s.accounts.map((a) => accountName(a.accountId)).join(', ')}',
                              ),
                              trailing: const Icon(Icons.chevron_right_rounded),
                              onTap: () => showOmertaSheet<void>(
                                context,
                                initial: 0.8,
                                detents: const [0.8, 0.94],
                                builder: (ctx, scroll) => _ShareSheet(share: s, scroll: scroll),
                              ),
                            ),
                        ]),
                ),
                GroupHeader(l.invitesTitle),
                AsyncBody<List<Invite>>(
                  value: ref.watch(invitesProvider),
                  onRetry: () => ref.invalidate(invitesProvider),
                  builder: (invites) => invites.isEmpty
                      ? none(l.invitesNone)
                      : card([
                          for (final i in invites)
                            ListTile(
                              title: Text(
                                i.kind == 'share'
                                    ? (i.accountIds ?? const []).map(accountName).join(', ')
                                    : [
                                        l.memberRole(i.role ?? ''),
                                        ?persons.where((p) => p.id == i.personId).firstOrNull?.name,
                                      ].join(' · '),
                              ),
                              subtitle: Text(
                                [
                                  if (i.kind == 'share') l.shareAccess(i.access ?? ''),
                                  l.inviteUntil(Dates.short(i.expiresAt, loc)),
                                ].join(' · '),
                              ),
                              trailing: IconButton(
                                tooltip: l.inviteRevoke,
                                icon: const Icon(Icons.close_rounded),
                                onPressed: () => _run(
                                  context,
                                  ref,
                                  title: l.inviteRevoke,
                                  action: (api, ws) => api.revokeInvite(ws, i.id),
                                ),
                              ),
                            ),
                        ]),
                ),
                GroupHeader(l.membersHistory),
                AsyncBody<List<AuditEvent>>(
                  value: ref.watch(workspaceAuditProvider),
                  onRetry: () => ref.invalidate(workspaceAuditProvider),
                  builder: (events) => card([
                    for (final e in events)
                      ListTile(
                        dense: true,
                        title: Text('${e.actorName ?? ''}: ${l.auditAction(e.action.replaceAll('.', '_'))}'),
                        subtitle: Text(
                          [
                            if (e.detail.isNotEmpty) _auditDetail(context, e.detail),
                            Dates.short(e.createdAt, loc),
                          ].join(' · '),
                        ),
                      ),
                  ]),
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }
}

/// Role and person of one member, and removing them.
class _MemberSheet extends ConsumerStatefulWidget {
  const _MemberSheet({required this.member, required this.members, required this.isMe, required this.scroll});
  final Member member;
  final List<Member> members;
  final bool isMe;
  final ScrollController scroll;

  @override
  ConsumerState<_MemberSheet> createState() => _MemberSheetState();
}

class _MemberSheetState extends ConsumerState<_MemberSheet> {
  late String _role = widget.member.role;
  late String _person = widget.member.personId ?? '';
  bool _busy = false;

  Future<void> _save(MemberUpdateRequest body, String title) async {
    setState(() => _busy = true);
    final ok = await _run(
      context,
      ref,
      title: title,
      subject: widget.member.name,
      action: (api, ws) => api.updateMember(ws, widget.member.userId, body: body),
    );
    if (ok && widget.isMe) ref.invalidate(workspaceListProvider);
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (!ok) {
        _role = widget.member.role;
        _person = widget.member.personId ?? '';
      }
    });
  }

  Future<void> _setRole(String role) async {
    final l = context.l10n;
    if (role == _role) return;
    if (role == 'owner') {
      final ok = await confirmAction(
        context,
        title: l.memberOwnerTitle(widget.member.name),
        message: l.memberOwnerBody,
        confirmLabel: l.ok,
      );
      if (!ok || !mounted) return;
    }
    setState(() => _role = role);
    await _save(MemberUpdateRequest(role: role), l.memberRoleTitle);
  }

  Future<void> _remove() async {
    final l = context.l10n;
    final name = widget.member.name;
    final ok = await confirmAction(
      context,
      title: l.memberRemoveTitle(name),
      message: l.memberRemoveBody,
      confirmLabel: l.memberRemove,
      destructive: true,
    );
    if (!ok || !mounted) return;
    final removed = await _run(
      context,
      ref,
      title: l.memberRemove,
      subject: name,
      action: (api, ws) => api.removeMember(ws, widget.member.userId),
    );
    if (removed && mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final taken = {for (final m in widget.members) ?m.personId}..remove(widget.member.personId);
    final persons = (ref.watch(personsProvider).value ?? const <Person>[]).where((p) => !taken.contains(p.id));
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(widget.member.name, style: context.text.titleLarge),
        if ((widget.member.email ?? '').isNotEmpty) Text(widget.member.email!, style: context.text.bodySmall),
        const SizedBox(height: 20),
        Overline(l.memberRoleTitle),
        const SizedBox(height: 4),
        ChoiceList(
          value: _role,
          options: [for (final r in memberRoles) (r, l.memberRole(r), l.memberRoleHint(r))],
          onChanged: _busy ? null : _setRole,
        ),
        if (persons.isNotEmpty) ...[
          const SizedBox(height: 16),
          Overline(l.memberPerson),
          const SizedBox(height: 4),
          Text(l.memberPersonHint, style: context.text.bodySmall),
          const SizedBox(height: 8),
          PersonChips(
            persons: persons.toList(),
            value: _person,
            onChanged: _busy
                ? null
                : (id) {
                    setState(() => _person = id);
                    _save(MemberUpdateRequest(personId: id), l.memberPerson);
                  },
          ),
        ],
        if (!widget.isMe) ...[
          const SizedBox(height: 20),
          TextButton.icon(
            style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
            onPressed: _busy ? null : _remove,
            icon: const Icon(Icons.person_remove_outlined),
            label: Text(l.memberRemove),
          ),
        ],
      ],
    );
  }
}

/// Accounts and access of one share, and ending it.
class _ShareSheet extends ConsumerStatefulWidget {
  const _ShareSheet({required this.share, required this.scroll});
  final Share share;
  final ScrollController scroll;

  @override
  ConsumerState<_ShareSheet> createState() => _ShareSheetState();
}

class _ShareSheetState extends ConsumerState<_ShareSheet> {
  late final Set<String> _accounts = {for (final a in widget.share.accounts) a.accountId};
  late String _access = widget.share.access;

  Future<void> _save() async {
    final ok = await _run(
      context,
      ref,
      title: context.l10n.sharesTitle,
      subject: widget.share.name,
      action: (api, ws) => api.updateShare(
        ws,
        widget.share.id,
        body: ShareUpdateRequest(access: _access, accountIds: _accounts.toList()),
      ),
    );
    if (ok && mounted) Navigator.pop(context);
  }

  Future<void> _end() async {
    final l = context.l10n;
    final ok = await confirmAction(
      context,
      title: l.shareEndTitle(widget.share.name),
      message: l.shareEndBody,
      confirmLabel: l.shareEnd,
      destructive: true,
    );
    if (!ok || !mounted) return;
    final ended = await _run(
      context,
      ref,
      title: l.shareEnd,
      subject: widget.share.name,
      action: (api, ws) => api.deleteShare(ws, widget.share.id),
    );
    if (ended && mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(widget.share.name, style: context.text.titleLarge),
        Text(widget.share.email, style: context.text.bodySmall),
        const SizedBox(height: 20),
        ShareFields(
          selected: _accounts,
          onToggle: (id, on) => setState(() => on ? _accounts.add(id) : _accounts.remove(id)),
          access: _access,
          onAccess: (v) => setState(() => _access = v),
        ),
        const SizedBox(height: 20),
        FilledButton(onPressed: _accounts.isEmpty ? null : _save, child: Text(l.save)),
        const SizedBox(height: 8),
        TextButton(
          style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
          onPressed: _end,
          child: Text(l.shareEnd),
        ),
      ],
    );
  }
}

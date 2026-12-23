import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/access.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';
import 'move_account.dart';

class WorkspacesScreen extends ConsumerWidget {
  const WorkspacesScreen({super.key});

  Future<void> editWorkspace(BuildContext context, WidgetRef ref, {Workspace? ws}) async {
    final l = context.l10n;
    final name = await promptText(
      context,
      title: ws == null ? l.workspaceNew : l.workspaceRename,
      initial: ws?.name,
      label: l.name,
      confirmLabel: l.save,
    );
    if (name == null || name.isEmpty || !context.mounted) return;
    final api = ref.read(apiProvider)!;
    final r = await runAdmin(
      context,
      ref,
      title: ws == null ? l.workspaceNew : l.workspaceRename,
      subject: name,
      action: () => ws == null
          ? api.createWorkspace(
              body: WorkspaceCreateRequest(name: name, kind: 'household', defaultCurrency: 'EUR'),
            )
          : api.updateWorkspace(ws.id, body: WorkspaceUpdateRequest(name: name)),
    );
    if (r != null) ref.invalidate(workspaceListProvider);
  }

  Future<void> editPerson(BuildContext context, WidgetRef ref, {Person? p}) async {
    final l = context.l10n;
    final nameCtrl = TextEditingController(text: p?.name ?? '');
    final shortCtrl = TextEditingController(text: p?.shortName ?? '');
    final res = await showDialog<(String, String)>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setLocal) => AlertDialog(
          title: Text(p == null ? l.personNew : l.personRename),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextField(
                controller: nameCtrl,
                autofocus: true,
                decoration: InputDecoration(labelText: l.name),
                onChanged: (_) => setLocal(() {}),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: shortCtrl,
                maxLength: 8,
                decoration: InputDecoration(
                  labelText: l.personShortName,
                  hintText: nameCtrl.text.trim().isNotEmpty ? personShortLabel(nameCtrl.text) : l.personShortNameHint,
                  counterText: '',
                ),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: Text(l.cancel)),
            FilledButton(
              onPressed: () => Navigator.pop(ctx, (nameCtrl.text.trim(), shortCtrl.text.trim())),
              child: Text(l.save),
            ),
          ],
        ),
      ),
    );
    nameCtrl.dispose();
    shortCtrl.dispose();
    if (res == null || res.$1.isEmpty || !context.mounted) return;
    final (name, shortName) = res;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final r = await runAdmin(
      context,
      ref,
      title: p == null ? l.personNew : l.personRename,
      subject: name,
      action: () => p == null
          ? api.createPerson(
              ws.id,
              body: PersonCreateRequest(name: name, shortName: shortName),
            )
          : api.updatePerson(
              ws.id,
              p.id,
              body: PersonUpdateRequest(name: name, shortName: shortName),
            ),
    );
    if (r != null) {
      ref.invalidate(personsProvider);
      ref.invalidate(workspacePersonsProvider(ws.id));
    }
  }

  Future<void> _giveUp(BuildContext context, WidgetRef ref, SharedEntry s) async {
    final l = context.l10n;
    final ok = await confirmAction(
      context,
      title: l.shareGiveUpTitle(s.sharedBy),
      message: l.memberLeaveBody,
      confirmLabel: l.shareGiveUp,
      destructive: true,
    );
    if (!ok || !context.mounted) return;
    final api = ref.read(apiProvider)!;
    await runAdmin<bool>(
      context,
      ref,
      title: l.shareGiveUp,
      subject: s.sharedBy,
      action: () async {
        await api.leaveShare(s.id);
        return true;
      },
    );
    ref.invalidate(workspaceListProvider);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final workspaces = ref.watch(workspacesProvider);
    final persons = ref.watch(personsProvider);
    final allAccounts = ref.watch(allAccountsProvider);
    final active = ref.watch(activeWorkspaceProvider);
    final access = ref.watch(accessProvider);
    final shares = ref.watch(sharedEntriesProvider);
    final wsMap = {for (final w in workspaces.value ?? const <Workspace>[]) w.id: w};
    return OmertaPage(
      title: l.workspacesTitle,
      onRefresh: () async {
        ref.invalidate(workspaceListProvider);
        ref.invalidate(personsProvider);
        ref.invalidate(allAccountsProvider);
      },
      slivers: [
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(
                l.workspacesTitle,
                trailing: TextButton(onPressed: () => editWorkspace(context, ref), child: Text(l.add)),
              ),
              AsyncBody<List<Workspace>>(
                value: workspaces,
                onRetry: () => ref.invalidate(workspaceListProvider),
                builder: (list) => GlassCard(
                  padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                  child: Column(
                    children: [
                      for (final w in list)
                        ListTile(
                          leading: InitialBadge(
                            InitialBadge.initialOf(w.name),
                            tone: w.id == active?.id ? Tone.brass : Tone.neutral,
                          ),
                          title: Text(w.name),
                          subtitle: Text(
                            [
                              l.workspaceKind(w.kind),
                              w.defaultCurrency,
                              if (!Access.of(w).manage) l.memberRole(w.role ?? ''),
                            ].join(' · '),
                            style: dataStyle(
                              context,
                              size: 12,
                              weight: FontWeight.w500,
                              color: context.colors.onSurfaceVariant,
                            ),
                          ),
                          trailing: w.id == active?.id ? StatusPill(l.active, tone: Tone.brass) : null,
                          onTap: () => selectWorkspace(ref, w.id),
                          onLongPress: Access.of(w).manage ? () => editWorkspace(context, ref, ws: w) : null,
                        ),
                    ],
                  ),
                ),
              ),
              if (shares.isNotEmpty) ...[
                GroupHeader(l.sharedWithMe),
                GlassCard(
                  padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                  child: Column(
                    children: [
                      for (final s in shares)
                        ListTile(
                          leading: InitialBadge(InitialBadge.initialOf(s.sharedBy), circle: true, tone: Tone.info),
                          title: Text(l.sharedBy(s.sharedBy)),
                          subtitle: Text(l.shareAccess(s.access)),
                          trailing: TextButton(onPressed: () => _giveUp(context, ref, s), child: Text(l.shareGiveUp)),
                          onTap: () => selectWorkspace(ref, s.id),
                        ),
                    ],
                  ),
                ),
              ],
              GroupHeader(
                l.personsTitle,
                trailing: access.edit
                    ? TextButton(onPressed: () => editPerson(context, ref), child: Text(l.add))
                    : null,
              ),
              AsyncBody<List<Person>>(
                value: persons,
                onRetry: () => ref.invalidate(personsProvider),
                builder: (list) => list.isEmpty
                    ? GlassCard(child: Text(l.personsNone, style: context.text.bodySmall))
                    : GlassCard(
                        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                        child: Column(
                          children: [
                            for (final p in list)
                              ListTile(
                                leading: InitialBadge(
                                  personShortLabel(p.name, p.shortName),
                                  circle: true,
                                  tone: p.isShared ? Tone.info : Tone.brass,
                                ),
                                title: Text(p.name),
                                subtitle: p.isShared ? Text(l.personShared) : null,
                                trailing: !access.edit
                                    ? null
                                    : PopupMenuButton<String>(
                                        onSelected: (v) async {
                                          if (v == 'rename') return editPerson(context, ref, p: p);
                                          final ok = await confirmAction(
                                            context,
                                            title: l.personDeleteTitle(p.name),
                                            confirmLabel: l.delete,
                                            destructive: true,
                                          );
                                          if (!ok || !context.mounted) return;
                                          final ws = ref.read(activeWorkspaceProvider)!;
                                          final api = ref.read(apiProvider)!;
                                          final r = await runAdmin(
                                            context,
                                            ref,
                                            title: l.delete,
                                            subject: p.name,
                                            action: () async {
                                              await api.deletePerson(ws.id, p.id);
                                              return true;
                                            },
                                          );
                                          if (r == true) {
                                            ref.invalidate(personsProvider);
                                            ref.invalidate(workspacePersonsProvider(ws.id));
                                          }
                                        },
                                        itemBuilder: (_) => [
                                          PopupMenuItem(value: 'rename', child: Text(l.personRename)),
                                          PopupMenuItem(value: 'delete', child: Text(l.delete)),
                                        ],
                                      ),
                              ),
                          ],
                        ),
                      ),
              ),
              GroupHeader(l.allAccountsTitle),
              AsyncBody<List<Account>>(
                value: allAccounts,
                onRetry: () => ref.invalidate(allAccountsProvider),
                builder: (list) => list.isEmpty
                    ? GlassCard(child: Text(l.dashNoAccounts, style: context.text.bodySmall))
                    : GlassCard(
                        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                        child: Column(
                          children: [
                            for (final a in list)
                              _AllAccountTile(
                                account: a,
                                workspace: wsMap[a.workspaceId],
                                onTap: !Access.of(wsMap[a.workspaceId]).edit
                                    ? null
                                    : () => showOmertaSheet<void>(
                                        context,
                                        initial: 0.6,
                                        detents: const [0.6, 0.9],
                                        builder: (ctx, scroll) => _ManageAccountSheet(account: a, scroll: scroll),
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

class _AllAccountTile extends ConsumerWidget {
  const _AllAccountTile({required this.account, required this.workspace, required this.onTap});
  final Account account;
  final Workspace? workspace;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final persons = ref.watch(workspacePersonsProvider(account.workspaceId)).value ?? const <Person>[];
    final person = account.personId == null ? null : persons.where((p) => p.id == account.personId).firstOrNull;
    final parts = <String>[
      if (workspace != null) workspace!.name,
      if (person != null) personShortLabel(person.name, person.shortName) else l.personUnassigned,
      if ((account.ibanMasked ?? '').isNotEmpty) account.ibanMasked!,
    ];
    return ListTile(
      leading: InitialBadge(InitialBadge.initialOf(account.name), tone: Tone.neutral),
      title: Text(account.name, maxLines: 1, overflow: TextOverflow.ellipsis),
      subtitle: Text(parts.join(' · '), maxLines: 1, overflow: TextOverflow.ellipsis),
      trailing: AmountText(account.balanceMinor, account.currency),
      onTap: onTap,
    );
  }
}

class _ManageAccountSheet extends ConsumerStatefulWidget {
  const _ManageAccountSheet({required this.account, required this.scroll});
  final Account account;
  final ScrollController scroll;

  @override
  ConsumerState<_ManageAccountSheet> createState() => _ManageAccountSheetState();
}

class _ManageAccountSheetState extends ConsumerState<_ManageAccountSheet> {
  late String _workspaceId = widget.account.workspaceId;
  late String? _personId = widget.account.personId;
  bool _saving = false;

  Future<void> _moveWorkspace(Workspace target) async {
    final api = ref.read(apiProvider);
    if (api == null || _saving || target.id == _workspaceId) return;
    if (!await confirmMove(
          context,
          ref,
          api,
          workspaceId: _workspaceId,
          accountId: widget.account.id,
          target: target,
        ) ||
        !mounted) {
      return;
    }
    final prevWs = _workspaceId;
    final prevPerson = _personId;
    setState(() {
      _saving = true;
      _workspaceId = target.id;
      _personId = null;
    });
    final ok = await runAdmin(
      context,
      ref,
      title: context.l10n.accountMoveWorkspace,
      subject: target.name,
      action: () => api.moveAccount(prevWs, widget.account.id, body: MoveTargetRequest(targetWorkspaceId: target.id)),
    );
    if (!mounted) return;
    setState(() => _saving = false);
    if (ok != null) {
      refreshWorkspaceData(ref);
      toast(context, context.l10n.accountMoved(target.name));
    } else {
      setState(() {
        _workspaceId = prevWs;
        _personId = prevPerson;
      });
    }
  }

  Future<void> _assignPerson(String? personId) async {
    final api = ref.read(apiProvider);
    if (api == null || _saving || personId == _personId) return;
    final prev = _personId;
    setState(() {
      _saving = true;
      _personId = personId;
    });
    final ok = await runAdmin(
      context,
      ref,
      title: context.l10n.accountAssignPerson,
      action: () =>
          api.updateAccount(_workspaceId, widget.account.id, body: AccountUpdateRequest(personId: personId ?? '')),
    );
    if (!mounted) return;
    setState(() => _saving = false);
    if (ok != null) {
      refreshWorkspaceData(ref);
    } else {
      setState(() => _personId = prev);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final a = widget.account;
    final all = ref.watch(workspacesProvider).value ?? const <Workspace>[];
    // Moving needs both workspaces to be the user's own.
    final workspaces = Access.of(all.where((w) => w.id == _workspaceId).firstOrNull).manage
        ? all.where((w) => Access.of(w).manage).toList()
        : const <Workspace>[];
    final persons = ref.watch(workspacePersonsProvider(_workspaceId)).value ?? const <Person>[];
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(a.name, style: context.text.titleLarge),
        const SizedBox(height: 4),
        Text(
          [l.accountType(a.accountType), if ((a.ibanMasked ?? '').isNotEmpty) a.ibanMasked!].join(' · '),
          style: context.text.bodySmall,
        ),
        const SizedBox(height: 16),
        HeroAmount(a.balanceMinor, a.currency),
        if (workspaces.length > 1) ...[
          const SizedBox(height: 20),
          Overline(l.workspace),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final w in workspaces)
                ChoiceChip(
                  label: Text(w.name),
                  selected: _workspaceId == w.id,
                  showCheckmark: false,
                  onSelected: _saving ? null : (_) => _moveWorkspace(w),
                ),
            ],
          ),
        ],
        const SizedBox(height: 20),
        Overline(l.accountPerson),
        const SizedBox(height: 8),
        if (persons.isEmpty)
          Text(l.personsNone, style: context.text.bodySmall)
        else
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              ChoiceChip(
                label: Text(l.personUnassigned),
                selected: _personId == null,
                showCheckmark: false,
                onSelected: _saving ? null : (_) => _assignPerson(null),
              ),
              for (final p in persons)
                ChoiceChip(
                  label: Text(p.name),
                  selected: _personId == p.id,
                  showCheckmark: false,
                  onSelected: _saving ? null : (_) => _assignPerson(p.id),
                ),
            ],
          ),
      ],
    );
  }
}

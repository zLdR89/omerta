import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:share_plus/share_plus.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../core/session.dart';
import '../../data/account_view.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/qr_view.dart';
import '../../ui/sheets.dart';

const memberRoles = ['owner', 'editor', 'viewer'];

/// One choice of several, each with a line that says what it means.
class ChoiceList extends StatelessWidget {
  const ChoiceList({super.key, required this.value, required this.options, required this.onChanged});
  final String value;
  final List<(String value, String label, String hint)> options;
  final ValueChanged<String>? onChanged;

  @override
  Widget build(BuildContext context) => Column(
    children: [
      for (final (v, label, hint) in options)
        Semantics(
          inMutuallyExclusiveGroup: true,
          checked: v == value,
          child: ListTile(
            contentPadding: EdgeInsets.zero,
            enabled: onChanged != null,
            leading: Icon(
              v == value ? Icons.radio_button_checked_rounded : Icons.radio_button_off_rounded,
              color: v == value ? context.colors.primary : null,
            ),
            title: Text(label),
            subtitle: Text(hint),
            onTap: () => onChanged?.call(v),
          ),
        ),
    ],
  );
}

/// The person a member is; empty for nobody.
class PersonChips extends StatelessWidget {
  const PersonChips({super.key, required this.persons, required this.value, required this.onChanged});
  final List<Person> persons;
  final String value;
  final ValueChanged<String>? onChanged;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 8,
    runSpacing: 8,
    children: [
      for (final (id, name) in [('', context.l10n.none), for (final p in persons) (p.id, p.name)])
        ChoiceChip(
          label: Text(name),
          selected: value == id,
          showCheckmark: false,
          onSelected: onChanged == null ? null : (_) => onChanged!(id),
        ),
    ],
  );
}

/// Accounts and access of a share; used for a new one and to change one.
class ShareFields extends ConsumerWidget {
  const ShareFields({
    super.key,
    required this.selected,
    required this.onToggle,
    required this.access,
    required this.onAccess,
  });
  final Set<String> selected;
  final void Function(String id, bool on) onToggle;
  final String access;
  final ValueChanged<String> onAccess;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final accounts = ref.watch(accountsProvider).value ?? const <Account>[];
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Overline(l.inviteAccounts),
        for (final a in accounts)
          CheckboxListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            controlAffinity: ListTileControlAffinity.leading,
            value: selected.contains(a.id),
            onChanged: (v) => onToggle(a.id, v ?? false),
            title: Text(accountTitle(a, l.accountType)),
            subtitle: Text(accountSubtitle(a, l.accountType, homeCurrency: cur)),
          ),
        const SizedBox(height: 14),
        Overline(l.inviteAccess),
        ChoiceList(
          value: access,
          options: [
            for (final v in const ['view', 'edit']) (v, l.shareAccess(v), l.shareAccessHint(v)),
          ],
          onChanged: onAccess,
        ),
        const SizedBox(height: 8),
        Text(l.inviteShareNote, style: context.text.bodySmall),
      ],
    );
  }
}

/// Invite someone as a member or share accounts; ends with the QR code and the share sheet.
Future<void> showInviteSheet(BuildContext context) => showOmertaSheet<void>(
  context,
  initial: 0.94,
  detents: const [0.94],
  builder: (ctx, scroll) => InviteSheet(scroll: scroll),
);

class InviteSheet extends ConsumerStatefulWidget {
  const InviteSheet({super.key, required this.scroll});
  final ScrollController scroll;

  @override
  ConsumerState<InviteSheet> createState() => _InviteSheetState();
}

class _InviteSheetState extends ConsumerState<InviteSheet> {
  final _email = TextEditingController();
  final Set<String> _accounts = {};
  String _kind = 'workspace';
  String _role = 'editor';
  String _person = '';
  String _access = 'view';
  bool _busy = false;
  InviteOffer? _offer;

  @override
  void dispose() {
    _email.dispose();
    super.dispose();
  }

  Future<void> _create() async {
    final api = ref.read(apiProvider)!;
    final ws = ref.read(activeWorkspaceProvider)!.id;
    final email = _email.text.trim();
    setState(() => _busy = true);
    final offer = await runAdmin(
      context,
      ref,
      title: context.l10n.inviteTitle,
      action: () => api.createInvite(
        ws,
        body: _kind == 'workspace'
            ? InviteCreateRequest(
                kind: _kind,
                role: _role,
                personId: _person.isEmpty ? null : _person,
                email: email.isEmpty ? null : email,
              )
            : InviteCreateRequest(
                kind: _kind,
                access: _access,
                accountIds: _accounts.toList(),
                email: email.isEmpty ? null : email,
              ),
      ),
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      _offer = offer;
    });
    if (offer != null && widget.scroll.hasClients) widget.scroll.jumpTo(0);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final offer = _offer;
    return ListView(
      controller: widget.scroll,
      padding: EdgeInsets.fromLTRB(20, 0, 20, 24 + MediaQuery.viewInsetsOf(context).bottom),
      children: [
        Text(l.inviteTitle, style: context.text.titleLarge),
        const SizedBox(height: 16),
        if (offer != null) InviteResult(offer: offer, email: _email.text.trim()) else ..._form(context),
      ],
    );
  }

  List<Widget> _form(BuildContext context) {
    final l = context.l10n;
    final status = ref.watch(authStatusProvider).value;
    final taken = {for (final m in ref.watch(membersProvider).value ?? const <Member>[]) ?m.personId};
    final persons = (ref.watch(personsProvider).value ?? const <Person>[]).where((p) => !taken.contains(p.id)).toList();
    return [
      if (status?.demoMode ?? false) ...[
        Text(l.inviteDemoNote, style: context.text.bodySmall?.copyWith(color: context.tokens.warning)),
        const SizedBox(height: 12),
      ],
      SegmentedButton<String>(
        showSelectedIcon: false,
        segments: [
          ButtonSegment(value: 'workspace', label: Text(l.inviteAsMember)),
          ButtonSegment(value: 'share', label: Text(l.inviteAsShare)),
        ],
        selected: {_kind},
        onSelectionChanged: (v) => setState(() => _kind = v.first),
      ),
      const SizedBox(height: 8),
      Text(_kind == 'workspace' ? l.inviteAsMemberHint : l.inviteAsShareHint, style: context.text.bodySmall),
      const SizedBox(height: 18),
      if (_kind == 'workspace') ...[
        Overline(l.memberRoleTitle),
        ChoiceList(
          value: _role,
          options: [for (final r in memberRoles) (r, l.memberRole(r), l.memberRoleHint(r))],
          onChanged: (v) => setState(() => _role = v),
        ),
        if (persons.isNotEmpty) ...[
          const SizedBox(height: 14),
          Overline(l.invitePersonOptional),
          const SizedBox(height: 8),
          PersonChips(persons: persons, value: _person, onChanged: (v) => setState(() => _person = v)),
          const SizedBox(height: 6),
          Text(l.memberPersonHint, style: context.text.bodySmall),
        ],
      ] else
        ShareFields(
          selected: _accounts,
          onToggle: (id, on) => setState(() => on ? _accounts.add(id) : _accounts.remove(id)),
          access: _access,
          onAccess: (v) => setState(() => _access = v),
        ),
      if (status?.mailAvailable ?? false) ...[
        const SizedBox(height: 18),
        TextField(
          controller: _email,
          keyboardType: TextInputType.emailAddress,
          autocorrect: false,
          decoration: InputDecoration(
            labelText: l.inviteEmailOptional,
            helperText: l.inviteEmailHint,
            helperMaxLines: 3,
          ),
        ),
      ],
      const SizedBox(height: 22),
      FilledButton(
        onPressed: _busy || (_kind == 'share' && _accounts.isEmpty) ? null : _create,
        child: Text(l.inviteCreate),
      ),
    ];
  }
}

/// The new invite: QR code, share sheet and copy. The secret is shown only here.
class InviteResult extends ConsumerWidget {
  const InviteResult({super.key, required this.offer, this.email = ''});
  final InviteOffer offer;
  final String email;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final link = '${ref.watch(sessionProvider)?.baseUrl ?? ''}${offer.path}';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(child: QrView(link, label: l.inviteQr)),
        const SizedBox(height: 16),
        if (email.isNotEmpty) ...[
          Text(
            offer.mailSent ? l.inviteMailSent(email) : l.inviteMailFailed(email),
            style: context.text.bodyMedium?.copyWith(
              color: offer.mailSent ? context.tokens.positive : context.tokens.warning,
            ),
          ),
          const SizedBox(height: 10),
        ],
        Text(
          l.inviteLinkHint(Dates.short(offer.invite.expiresAt, context.localeTag)),
          style: context.text.bodySmall?.copyWith(height: 1.4),
        ),
        const SizedBox(height: 18),
        Builder(
          builder: (context) => FilledButton.icon(
            onPressed: () {
              // iPads anchor the share sheet to the button.
              final box = context.findRenderObject() as RenderBox;
              SharePlus.instance.share(
                ShareParams(text: link, sharePositionOrigin: box.localToGlobal(Offset.zero) & box.size),
              );
            },
            icon: const Icon(Icons.ios_share_rounded),
            label: Text(l.inviteShareLink),
          ),
        ),
        const SizedBox(height: 8),
        OutlinedButton.icon(
          onPressed: () async {
            await Clipboard.setData(ClipboardData(text: link));
            if (context.mounted) toast(context, l.inviteCopied);
          },
          icon: const Icon(Icons.copy_rounded, size: 18),
          label: Text(l.inviteCopy),
        ),
      ],
    );
  }
}

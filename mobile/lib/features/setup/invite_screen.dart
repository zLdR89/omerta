import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/client.dart';
import '../../api/generated/models.dart';
import '../../api/transport.dart';
import '../../core/api.dart';
import '../../core/app_info.dart';
import '../../core/pairing.dart';
import '../../core/session.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import 'pairing_errors.dart';

/// What an invite is about; anyone holding the secret may ask.
final inviteInfoProvider = FutureProvider.autoDispose.family<InviteInfo, (Uri, String)>((ref, link) {
  final api = OmertaApi(ref.watch(transportFactoryProvider)(link.$1, null));
  return api.lookupInvite(body: InviteSecretRequest(secret: link.$2));
});

/// Redeems an invite. A connected app joins with its user; a new one registers or signs in
/// and is connected in the same step.
class InviteScreen extends ConsumerStatefulWidget {
  const InviteScreen({super.key, required this.link});
  final InviteLink? link;

  @override
  ConsumerState<InviteScreen> createState() => _InviteScreenState();
}

class _InviteScreenState extends ConsumerState<InviteScreen> {
  final _form = GlobalKey<FormState>();
  final _name = TextEditingController();
  final _email = TextEditingController();
  final _password = TextEditingController();
  late final _device = TextEditingController(text: AppInfo.deviceName);
  bool _isNew = true;
  bool _busy = false;

  @override
  void dispose() {
    _name.dispose();
    _email.dispose();
    _password.dispose();
    _device.dispose();
    super.dispose();
  }

  Future<void> _connect(InviteLink link) async {
    if (!_form.currentState!.validate()) return;
    setState(() => _busy = true);
    try {
      // The router leaves the setup pages as soon as the session exists.
      await ref
          .read(pairingServiceProvider)
          .pairInvite(
            link: link,
            register: _isNew,
            email: _email.text.trim(),
            password: _password.text,
            displayName: _isNew ? _name.text.trim() : null,
            deviceName: _device.text,
            keyPrompt: context.l10n.setupKeyPrompt,
          );
      Haptics.success();
    } on PairingFailure catch (e) {
      Haptics.warning();
      if (mounted) toast(context, pairingErrorText(context, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _accept(InviteLink link) async {
    setState(() => _busy = true);
    final l = context.l10n;
    try {
      final r = await ref.read(apiProvider)!.acceptInvite(body: InviteAcceptRequest(secret: link.secret));
      Haptics.success();
      ref.invalidate(workspaceListProvider);
      if (r.workspaceId != null) selectWorkspace(ref, r.workspaceId!);
      if (!mounted) return;
      toast(context, l.joinDone);
      context.go('/');
    } on ApiException catch (e) {
      Haptics.warning();
      if (mounted) toast(context, e.status == 404 ? l.joinInvalid : describeError(context, e));
    } catch (e) {
      if (mounted) toast(context, describeError(context, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final link = widget.link;
    final session = ref.watch(sessionProvider);
    final Widget body;
    if (link == null) {
      body = EmptyState(icon: Icons.link_off_rounded, title: l.joinInvalid);
    } else if (session != null && session.serverId != ServerSession.serverIdFor(link.server)) {
      body = EmptyState(
        icon: Icons.dns_outlined,
        title: l.joinTitle,
        message: l.joinOtherServer(link.server.host, session.host),
      );
    } else {
      final info = ref.watch(inviteInfoProvider((link.server, link.secret)));
      body = switch (info) {
        AsyncData(:final value) => _content(context, link, value, session),
        AsyncError(:final error) =>
          error is ApiException && error.status == 404
              ? EmptyState(icon: Icons.link_off_rounded, title: l.joinInvalid)
              : ErrorPanel(error: error, onRetry: () => ref.invalidate(inviteInfoProvider((link.server, link.secret)))),
        _ => const Padding(
          padding: EdgeInsets.all(48),
          child: Center(child: BrandSpinner(size: 40)),
        ),
      };
    }
    return Scaffold(
      appBar: AppBar(
        title: Text(l.joinTitle),
        leading: context.canPop() ? null : CloseButton(onPressed: () => context.go('/')),
      ),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(24, 8, 24, 24),
            child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 440), child: body),
          ),
        ),
      ),
    );
  }

  Widget _content(BuildContext context, InviteLink link, InviteInfo info, ServerSession? session) {
    final l = context.l10n;
    final text = switch (info.kind) {
      'workspace' => l.joinWorkspace(info.invitedBy, info.workspaceName ?? ''),
      'share' => l.joinShare(info.invitedBy, info.accountCount ?? 0),
      _ => l.joinServer(info.invitedBy),
    };
    final (level, hint) = info.role != null
        ? (l.memberRole(info.role!), l.memberRoleHint(info.role!))
        : info.access != null
        ? (l.shareAccess(info.access!), l.shareAccessHint(info.access!))
        : (null, null);
    String? required(String? v) => (v ?? '').trim().isEmpty ? l.fieldRequired : null;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(text, style: context.text.bodyLarge?.copyWith(height: 1.45)),
        if (level != null) ...[
          const SizedBox(height: 14),
          GlassCard(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                StatusPill(level, tone: Tone.brass),
                const SizedBox(height: 8),
                Text(hint!, style: context.text.bodySmall),
              ],
            ),
          ),
        ],
        const SizedBox(height: 20),
        if (session?.demo ?? false)
          Text(l.joinDemo, style: context.text.bodyMedium)
        else if (session != null)
          FilledButton(
            onPressed: _busy ? null : () => _accept(link),
            child: _busy ? const BrandSpinner(size: 20) : Text(l.joinAccept),
          )
        else
          Form(
            key: _form,
            child: AutofillGroup(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  SegmentedButton<bool>(
                    showSelectedIcon: false,
                    segments: [
                      ButtonSegment(value: true, label: Text(l.joinNew)),
                      ButtonSegment(value: false, label: Text(l.joinExisting)),
                    ],
                    selected: {_isNew},
                    onSelectionChanged: (v) => setState(() => _isNew = v.first),
                  ),
                  const SizedBox(height: 18),
                  if (_isNew) ...[
                    TextFormField(
                      controller: _name,
                      maxLength: 40,
                      textInputAction: TextInputAction.next,
                      autofillHints: const [AutofillHints.name],
                      validator: required,
                      decoration: InputDecoration(
                        labelText: l.joinName,
                        helperText: l.joinNameHint,
                        helperMaxLines: 2,
                        counterText: '',
                      ),
                    ),
                    const SizedBox(height: 14),
                  ],
                  TextFormField(
                    controller: _email,
                    keyboardType: TextInputType.emailAddress,
                    autocorrect: false,
                    textInputAction: TextInputAction.next,
                    autofillHints: const [AutofillHints.email],
                    validator: required,
                    decoration: InputDecoration(labelText: l.email),
                  ),
                  const SizedBox(height: 14),
                  TextFormField(
                    controller: _password,
                    obscureText: true,
                    autocorrect: false,
                    enableSuggestions: false,
                    autofillHints: [_isNew ? AutofillHints.newPassword : AutofillHints.password],
                    validator: (v) => _isNew && (v ?? '').length < 10 ? l.passwordTooShort : required(v),
                    decoration: InputDecoration(labelText: l.password, helperText: _isNew ? l.passwordTooShort : null),
                  ),
                  const SizedBox(height: 14),
                  TextFormField(
                    controller: _device,
                    maxLength: 64,
                    decoration: InputDecoration(
                      labelText: l.setupDeviceName,
                      prefixIcon: const Icon(Icons.smartphone_rounded),
                      counterText: '',
                    ),
                  ),
                  const SizedBox(height: 22),
                  FilledButton(
                    onPressed: _busy ? null : () => _connect(link),
                    child: _busy ? const BrandSpinner(size: 20) : Text(_isNew ? l.joinRegister : l.joinSignIn),
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}

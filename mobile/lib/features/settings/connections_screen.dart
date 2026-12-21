import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_web_auth_2/flutter_web_auth_2.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/clock.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';
import 'openbankpay_sync.dart';

const _ebCountries = ['DE', 'AT', 'CH', 'NL', 'FR', 'ES', 'IT', 'BE', 'FI', 'IE', 'LT', 'LU', 'PT', 'SE'];

final enableBankingAppsProvider = FutureProvider<List<EnableBankingApp>>((ref) async {
  final ws = ref.watch(activeWorkspaceProvider);
  if (ws == null) return const [];
  return (await ref.api.listEnableBankingApps(ws.id)).apps;
});

final syncRunsProvider = FutureProvider.family<List<SyncRun>, String>((ref, connectionId) async {
  final ws = ref.watch(activeWorkspaceProvider);
  if (ws == null) return const [];
  return (await ref.api.listSyncRuns(ws.id, connectionId)).syncRuns;
});

/// Bank connections: read-only AIS via Enable Banking (in-app browser consent)
/// or FinTS (PIN/TAN asked per sync, never stored on the device or server).
class ConnectionsScreen extends ConsumerWidget {
  const ConnectionsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final connections = ref.watch(connectionsProvider);
    final apps = ref.watch(enableBankingAppsProvider);
    final hasConfiguredApp = (apps.value ?? const <EnableBankingApp>[]).any((a) => (a.appId ?? '').isNotEmpty);
    return OmertaPage(
      title: l.connectionsTitle,
      onRefresh: () async {
        ref.invalidate(connectionsProvider);
        ref.invalidate(enableBankingAppsProvider);
      },
      actions: [
        IconButton(
          tooltip: l.connectionSetupApp,
          onPressed: () => _setupEnableBankingApp(context, ref),
          icon: const Icon(Icons.key_outlined),
        ),
        IconButton(
          tooltip: l.connectionAdd,
          onPressed: () => _addConnection(context, ref),
          icon: const Icon(Icons.add_rounded),
        ),
      ],
      slivers: [
        SliverBox(
          GlassCard(
            child: Row(
              children: [
                Icon(Icons.lock_outline_rounded, color: context.tokens.positive),
                const SizedBox(width: 12),
                Expanded(child: Text(l.connectionsReadOnly, style: context.text.bodySmall)),
              ],
            ),
          ),
        ),
        if (apps.hasValue && !hasConfiguredApp)
          SliverBox(
            GlassCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(l.connectionSetupApp, style: context.text.titleSmall),
                  const SizedBox(height: 4),
                  Text(l.connectionNoAppsHint, style: context.text.bodySmall),
                  const SizedBox(height: 12),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: FilledButton.tonalIcon(
                      onPressed: () => _setupEnableBankingApp(context, ref),
                      icon: const Icon(Icons.key_outlined, size: 18),
                      label: Text(l.connectionSetupApp),
                    ),
                  ),
                ],
              ),
            ),
          ),
        SliverBox(
          AsyncBody<List<Connection>>(
            value: connections,
            onRetry: () => ref.invalidate(connectionsProvider),
            builder: (list) => list.isEmpty
                ? EmptyState(
                    icon: Icons.account_balance_outlined,
                    title: l.connectionsNone,
                    message: l.connectionsNoneHint,
                    action: FilledButton(onPressed: () => _addConnection(context, ref), child: Text(l.connectionAdd)),
                  )
                : Column(
                    children: [
                      for (final c in list)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 10),
                          child: _ConnectionCard(c: c),
                        ),
                    ],
                  ),
          ),
        ),
      ],
    );
  }
}

Future<void> _addConnection(BuildContext context, WidgetRef ref) async {
  final l = context.l10n;
  final kind = await showModalBottomSheet<String>(
    context: context,
    useRootNavigator: true,
    showDragHandle: true,
    builder: (ctx) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ListTile(
            leading: const Icon(Icons.public_rounded),
            title: Text(l.connectionEnableBanking),
            subtitle: Text(l.connectionEnableBankingHint),
            onTap: () => Navigator.pop(ctx, 'eb'),
          ),
          ListTile(
            leading: const Icon(Icons.account_balance_outlined),
            title: Text(l.connectionFints),
            subtitle: Text(l.connectionFintsHint),
            onTap: () => Navigator.pop(ctx, 'fints'),
          ),
          ListTile(
            leading: const Icon(Icons.credit_card_rounded),
            title: Text(l.connectionOpenbankPay),
            subtitle: Text(l.connectionOpenbankPayHint),
            onTap: () => Navigator.pop(ctx, 'openbankpay'),
          ),
        ],
      ),
    ),
  );
  if (!context.mounted || kind == null) return;
  if (kind == 'eb') return connectEnableBanking(context, ref);
  if (kind == 'openbankpay') return syncOpenbankPay(context, ref);
  return _createFints(context, ref);
}

Future<void> _setupEnableBankingApp(BuildContext context, WidgetRef ref) async {
  await showOmertaSheet<void>(
    context,
    initial: 0.9,
    detents: const [0.9, 0.94],
    builder: (ctx, scroll) => _EnableBankingAppSheet(scroll: scroll),
  );
  ref.invalidate(enableBankingAppsProvider);
}

class _EnableBankingAppSheet extends ConsumerStatefulWidget {
  const _EnableBankingAppSheet({required this.scroll});
  final ScrollController scroll;

  @override
  ConsumerState<_EnableBankingAppSheet> createState() => _EnableBankingAppSheetState();
}

class _EnableBankingAppSheetState extends ConsumerState<_EnableBankingAppSheet> {
  final _appIdCtrl = TextEditingController();
  String? _selectedAppRef;
  String _certPem = '';
  String _callbackUrl = '';
  bool _busy = false;
  bool _loaded = false;

  @override
  void dispose() {
    _appIdCtrl.dispose();
    super.dispose();
  }

  void _syncFromApps(List<EnableBankingApp> apps) {
    if (_loaded || apps.isEmpty) return;
    _loaded = true;
    final first = apps.first;
    _selectedAppRef = first.id;
    _appIdCtrl.text = first.appId ?? '';
    _certPem = first.certificatePem ?? '';
    _callbackUrl = first.redirectUrl ?? '';
  }

  Future<void> _generateKey() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || _busy) return;
    setState(() => _busy = true);
    final res = await runAdmin(
      context,
      ref,
      title: context.l10n.connectionGenerateKey,
      action: () =>
          api.generateEnableBankingKey(ws.id, body: EnableBankingKeyRequest(name: '${ws.name} Enable Banking')),
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (res != null) {
        _selectedAppRef = res.id;
        _certPem = res.certificatePem;
        _callbackUrl = res.callbackUrl ?? '';
        _appIdCtrl.text = res.appId ?? '';
        _loaded = true;
      }
    });
    if (res != null) ref.invalidate(enableBankingAppsProvider);
  }

  Future<void> _saveAppId() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    final appRef = _selectedAppRef;
    final appId = _appIdCtrl.text.trim();
    if (ws == null || api == null || appRef == null || appId.isEmpty || _busy) return;
    setState(() => _busy = true);
    final res = await runAdmin(
      context,
      ref,
      title: context.l10n.connectionSetupApp,
      action: () => api.updateEnableBankingApp(
        ws.id,
        appRef,
        body: EnableBankingAppUpdateRequest(appId: appId, redirectUrl: _callbackUrl.isEmpty ? null : _callbackUrl),
      ),
    );
    if (!mounted) return;
    setState(() => _busy = false);
    if (res != null) {
      ref.invalidate(enableBankingAppsProvider);
      toast(context, context.l10n.connectionAppSaved);
      Navigator.pop(context);
    }
  }

  Future<void> _copy(String value) async {
    await Clipboard.setData(ClipboardData(text: value));
    if (mounted) toast(context, context.l10n.copied);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final apps = ref.watch(enableBankingAppsProvider).value ?? const <EnableBankingApp>[];
    _syncFromApps(apps);
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(l.connectionSetupApp, style: context.text.titleLarge),
        const SizedBox(height: 6),
        Text(l.connectionSetupAppHint, style: context.text.bodySmall),
        const SizedBox(height: 16),
        FilledButton.tonalIcon(
          onPressed: _busy ? null : _generateKey,
          icon: const Icon(Icons.key_rounded, size: 18),
          label: Text(l.connectionGenerateKey),
        ),
        if (_callbackUrl.isNotEmpty) ...[
          const SizedBox(height: 16),
          Overline(l.connectionCallbackUrl),
          const SizedBox(height: 6),
          GlassCard(
            child: Row(
              children: [
                Expanded(
                  child: Text(_callbackUrl, style: dataStyle(context, size: 12, weight: FontWeight.w500)),
                ),
                IconButton(
                  tooltip: l.copy,
                  onPressed: () => _copy(_callbackUrl),
                  icon: const Icon(Icons.copy_rounded, size: 18),
                ),
              ],
            ),
          ),
        ],
        if (_certPem.isNotEmpty) ...[
          const SizedBox(height: 16),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Overline(l.connectionCertPem),
              TextButton.icon(
                onPressed: () => _copy(_certPem),
                icon: const Icon(Icons.copy_rounded, size: 16),
                label: Text(l.copy),
              ),
            ],
          ),
          GlassCard(
            child: Text(
              _certPem,
              maxLines: 6,
              overflow: TextOverflow.ellipsis,
              style: dataStyle(context, size: 11, weight: FontWeight.w400),
            ),
          ),
        ],
        const SizedBox(height: 16),
        TextField(
          controller: _appIdCtrl,
          autocorrect: false,
          decoration: InputDecoration(labelText: l.connectionAppId, hintText: 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx'),
        ),
        const SizedBox(height: 16),
        FilledButton(onPressed: _busy || _selectedAppRef == null ? null : _saveAppId, child: Text(l.save)),
      ],
    );
  }
}

/// Starts a read-only consent in the system browser (ASWebAuthenticationSession /
/// Custom Tabs) and completes it with this device's token; the OAuth state is
/// bound to this device server-side.
Future<void> connectEnableBanking(BuildContext context, WidgetRef ref, {Connection? renew}) async {
  final l = context.l10n;
  final ws = ref.read(activeWorkspaceProvider)!;
  final api = ref.read(apiProvider)!;
  final choice = await showOmertaSheet<(ASPSP, String?, String)>(
    context,
    initial: 0.9,
    detents: const [0.9, 0.94],
    builder: (ctx, scroll) => _BankPicker(scroll: scroll),
  );
  if (choice == null || !context.mounted) return;
  final (bank, appRef, psuType) = choice;
  final auth = await runAdmin(
    context,
    ref,
    title: l.connectionConsent,
    subject: bank.name,
    action: () => api.authorizeEnableBanking(
      ws.id,
      body: AuthorizeEnableBankingRequest(
        aspspName: bank.name,
        country: bank.country,
        appRef: appRef,
        psuType: psuType,
        renewConnectionId: renew?.id,
        name: renew?.name ?? bank.name,
      ),
    ),
  );
  if (auth == null || !context.mounted) return;
  String result;
  try {
    result = await FlutterWebAuth2.authenticate(url: auth.authorizationUrl, callbackUrlScheme: 'omerta');
  } on PlatformException catch (e) {
    if (context.mounted) toast(context, e.code == 'CANCELED' ? l.connectionCancelled : describeError(context, e));
    return;
  }
  final uri = Uri.parse(result);
  final error = uri.queryParameters['error'];
  final code = uri.queryParameters['code'];
  final state = uri.queryParameters['state'];
  if (!context.mounted) return;
  if (error != null || code == null || state == null) {
    toast(context, l.connectionConsentFailed(error ?? '—'));
    return;
  }
  try {
    final done = await api.completeEnableBanking(
      ws.id,
      body: CompleteEnableBankingRequest(state: state, code: code),
    );
    Haptics.success();
    refreshWorkspaceData(ref);
    if (context.mounted) toast(context, l.connectionConnected(done.accountsCount));
  } catch (e) {
    if (context.mounted) toast(context, describeError(context, e));
  }
}

class _BankPicker extends ConsumerStatefulWidget {
  const _BankPicker({required this.scroll});
  final ScrollController scroll;
  @override
  ConsumerState<_BankPicker> createState() => _BankPickerState();
}

class _BankPickerState extends ConsumerState<_BankPicker> {
  String _country = 'DE';
  String? _appRef;
  late String _psuType = ref.read(activeWorkspaceProvider)?.kind == 'business' ? 'business' : 'personal';
  String _query = '';
  Future<ListEnableBankingAspspsResponse>? _future;

  void _load() {
    final ws = ref.read(activeWorkspaceProvider)!;
    _future = ref.read(apiProvider)!.listEnableBankingAspsps(ws.id, country: _country, appRef: _appRef);
  }

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final apps = ref.watch(enableBankingAppsProvider).value ?? const <EnableBankingApp>[];
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(l.connectionChooseBank, style: context.text.titleLarge),
              const SizedBox(height: 12),
              Row(
                children: [
                  SizedBox(
                    width: 96,
                    child: DropdownButtonFormField<String>(
                      initialValue: _country,
                      decoration: InputDecoration(labelText: l.country),
                      items: [for (final c in _ebCountries) DropdownMenuItem(value: c, child: Text(c))],
                      onChanged: (v) => setState(() {
                        _country = v ?? 'DE';
                        _load();
                      }),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: DropdownButtonFormField<String>(
                      initialValue: _psuType,
                      decoration: InputDecoration(labelText: l.connectionPsuType),
                      items: [
                        DropdownMenuItem(value: 'personal', child: Text(l.connectionPsuPersonal)),
                        DropdownMenuItem(value: 'business', child: Text(l.connectionPsuBusiness)),
                      ],
                      onChanged: (v) => setState(() => _psuType = v ?? 'personal'),
                    ),
                  ),
                ],
              ),
              if (apps.length > 1) ...[
                const SizedBox(height: 10),
                DropdownButtonFormField<String?>(
                  initialValue: _appRef,
                  decoration: InputDecoration(labelText: l.connectionApp),
                  items: [
                    for (final a in apps)
                      DropdownMenuItem(
                        value: a.id,
                        child: Text(a.name, overflow: TextOverflow.ellipsis),
                      ),
                  ],
                  onChanged: (v) => setState(() {
                    _appRef = v;
                    _load();
                  }),
                ),
              ],
              const SizedBox(height: 10),
              TextField(
                decoration: InputDecoration(
                  prefixIcon: const Icon(Icons.search_rounded),
                  hintText: l.connectionSearchBank,
                ),
                onChanged: (v) => setState(() => _query = v.trim().toLowerCase()),
              ),
            ],
          ),
        ),
        Expanded(
          child: FutureBuilder<ListEnableBankingAspspsResponse>(
            future: _future,
            builder: (context, snap) {
              if (snap.hasError) return ErrorPanel(error: snap.error!, onRetry: () => setState(_load));
              if (!snap.hasData) return const Center(child: BrandSpinner(size: 36));
              final banks = snap.data!.aspsps
                  .where((b) => _query.isEmpty || b.name.toLowerCase().contains(_query))
                  .toList();
              return ListView.builder(
                controller: widget.scroll,
                itemCount: banks.length + (snap.data!.simulated == true ? 1 : 0),
                itemBuilder: (context, i) {
                  if (snap.data!.simulated == true && i == 0) {
                    return Padding(
                      padding: const EdgeInsets.all(16),
                      child: StatusPill(l.connectionSimulated, tone: Tone.info),
                    );
                  }
                  final b = banks[i - (snap.data!.simulated == true ? 1 : 0)];
                  return ListTile(
                    leading: InitialBadge(InitialBadge.initialOf(b.name), tone: Tone.neutral),
                    title: Text(b.name),
                    subtitle: b.bic == null
                        ? null
                        : Text(
                            b.bic!,
                            style: dataStyle(
                              context,
                              size: 12,
                              weight: FontWeight.w500,
                              color: context.colors.onSurfaceVariant,
                            ),
                          ),
                    onTap: () => Navigator.pop(context, (b, _appRef ?? snap.data!.appRef, _psuType)),
                  );
                },
              );
            },
          ),
        ),
      ],
    );
  }
}

Future<void> _createFints(BuildContext context, WidgetRef ref) async {
  final l = context.l10n;
  final body = await showOmertaSheet<FinTSConnectionRequest>(
    context,
    initial: 0.92,
    detents: const [0.92, 0.94],
    builder: (ctx, scroll) => _FintsForm(scroll: scroll),
  );
  if (body == null || !context.mounted) return;
  final ws = ref.read(activeWorkspaceProvider)!;
  final api = ref.read(apiProvider)!;
  final c = await runAdmin(
    context,
    ref,
    title: l.connectionFints,
    subject: body.name,
    action: () => api.createFinTSConnection(ws.id, body: body),
  );
  if (c == null || !context.mounted) return;
  ref.invalidate(connectionsProvider);
  await syncFints(context, ref, c);
}

class _FintsForm extends ConsumerStatefulWidget {
  const _FintsForm({required this.scroll});
  final ScrollController scroll;
  @override
  ConsumerState<_FintsForm> createState() => _FintsFormState();
}

class _FintsFormState extends ConsumerState<_FintsForm> {
  final _bankQuery = TextEditingController();
  final _user = TextEditingController();
  final _customer = TextEditingController();
  final _iban = TextEditingController();
  FinTSBank? _bank;
  List<FinTSBank> _results = const [];

  Future<void> _search(String q) async {
    if (q.trim().length < 3) return;
    try {
      final r = await ref.read(apiProvider)!.listFinTSBanks(q: q.trim());
      if (mounted) setState(() => _results = r.banks.take(8).toList());
    } catch (_) {}
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(l.connectionFints, style: context.text.titleLarge),
        const SizedBox(height: 6),
        Text(l.connectionFintsPinNote, style: context.text.bodySmall),
        const SizedBox(height: 16),
        if (_bank == null) ...[
          TextField(
            controller: _bankQuery,
            decoration: InputDecoration(
              prefixIcon: const Icon(Icons.search_rounded),
              labelText: l.connectionBankSearch,
            ),
            onChanged: _search,
          ),
          for (final b in _results)
            ListTile(
              title: Text(b.name),
              subtitle: Text('BLZ ${b.blz}', style: dataStyle(context, size: 12, weight: FontWeight.w500)),
              onTap: () => setState(() => _bank = b),
            ),
        ] else
          GlassCard(
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(_bank!.name, style: context.text.titleSmall),
                      Text('BLZ ${_bank!.blz}', style: dataStyle(context, size: 12, weight: FontWeight.w500)),
                      if (_bank!.notes != null && _bank!.notes!.isNotEmpty)
                        Text(_bank!.notes!, style: context.text.bodySmall),
                    ],
                  ),
                ),
                TextButton(onPressed: () => setState(() => _bank = null), child: Text(l.change)),
              ],
            ),
          ),
        const SizedBox(height: 12),
        TextField(
          controller: _user,
          autocorrect: false,
          decoration: InputDecoration(labelText: l.fintsUserId),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _customer,
          autocorrect: false,
          decoration: InputDecoration(labelText: l.fintsCustomerId),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _iban,
          autocorrect: false,
          textCapitalization: TextCapitalization.characters,
          style: dataStyle(context, size: 15),
          decoration: InputDecoration(labelText: l.fintsIbanOptional),
        ),
        const SizedBox(height: 18),
        FilledButton(
          onPressed: _bank == null || _user.text.trim().isEmpty
              ? null
              : () => Navigator.pop(
                  context,
                  FinTSConnectionRequest(
                    name: _bank!.name,
                    blz: _bank!.blz,
                    fintsUrl: _bank!.fintsUrl,
                    userId: _user.text.trim(),
                    customerId: _customer.text.trim().isEmpty ? null : _customer.text.trim(),
                    accountIban: _iban.text.trim().isEmpty ? null : _iban.text.replaceAll(' ', '').toUpperCase(),
                  ),
                ),
          child: Text(l.connectionCreate),
        ),
      ],
    );
  }
}

/// FinTS sync: PIN (and TAN when the bank asks) are entered each time and sent once.
Future<void> syncFints(BuildContext context, WidgetRef ref, Connection c) async {
  final l = context.l10n;
  final ws = ref.read(activeWorkspaceProvider)!;
  final api = ref.read(apiProvider)!;
  final pin = await promptText(
    context,
    title: l.fintsPinTitle(c.name),
    label: l.fintsPin,
    confirmLabel: l.syncNow,
    obscure: true,
  );
  if (pin == null || pin.isEmpty || !context.mounted) return;
  try {
    var r = await api.syncFinTS(ws.id, c.id, body: FinTSSyncRequest(pin: pin));
    var challenge = r.challengeRequired;
    var dialogId = r.dialogId;
    var orderRef = r.orderRef;
    var text = r.challengeText;
    var added = r.transactionsAdded;
    while (challenge) {
      if (!context.mounted) return;
      final tan = await promptText(
        context,
        title: l.fintsTanTitle,
        message: text ?? l.fintsTanHint,
        label: 'TAN',
        confirmLabel: l.confirm,
      );
      if (tan == null || tan.isEmpty || !context.mounted) return;
      final t = await api.submitFinTSTan(
        ws.id,
        c.id,
        body: FinTSTanRequest(pin: pin, dialogId: dialogId ?? '', orderRef: orderRef ?? '', tan: tan),
      );
      challenge = t.challengeRequired;
      dialogId = t.dialogId;
      orderRef = t.orderRef;
      text = t.challengeText;
      added = t.transactionsAdded;
    }
    Haptics.success();
    refreshWorkspaceData(ref);
    if (context.mounted) toast(context, l.syncAdded(added ?? 0));
  } catch (e) {
    if (context.mounted) toast(context, describeError(context, e));
  }
}

class _ConnectionCard extends ConsumerWidget {
  const _ConnectionCard({required this.c});
  final Connection c;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final loc = context.localeTag;
    final now = AppClock.now();
    final daysLeft = c.consentExpiresAt?.difference(now).inDays;
    final expired = daysLeft != null && daysLeft < 0;
    final expiring = daysLeft != null && daysLeft <= 14;
    final isEb = c.provider == 'enable_banking';
    final isFints = c.provider == 'fints';
    final isObp = c.provider == 'openbankpay';
    final (tone, statusLabel) = expired
        ? (Tone.critical, l.consentExpired)
        : (c.status == 'active'
              ? (expiring ? (Tone.warning, l.consentExpiresIn(daysLeft)) : (Tone.positive, l.connectionActive))
              : (Tone.neutral, l.contractStatus(c.status)));
    return GlassCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              InitialBadge(InitialBadge.initialOf(c.name), tone: Tone.brass),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(c.name, style: context.text.titleSmall),
                    Text(l.providerName(c.provider), style: context.text.bodySmall),
                  ],
                ),
              ),
              StatusPill(statusLabel, tone: tone),
            ],
          ),
          const SizedBox(height: 10),
          Text(
            c.lastSyncAt == null ? l.neverSynced : l.lastSyncAt(Dates.dateTime(c.lastSyncAt!, loc)),
            style: dataStyle(context, size: 12, weight: FontWeight.w500, color: context.colors.onSurfaceVariant),
          ),
          if (c.consentExpiresAt != null)
            Text(
              l.consentUntil(Dates.short(c.consentExpiresAt!, loc)),
              style: dataStyle(context, size: 12, weight: FontWeight.w500, color: context.colors.onSurfaceVariant),
            ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              if (isEb && !expired && c.status == 'active')
                FilledButton.tonalIcon(
                  icon: const Icon(Icons.sync_rounded, size: 18),
                  label: Text(l.syncNow),
                  onPressed: () async {
                    final ws = ref.read(activeWorkspaceProvider)!;
                    try {
                      final run = await ref.read(apiProvider)!.triggerSync(ws.id, c.id);
                      Haptics.success();
                      refreshWorkspaceData(ref);
                      if (context.mounted) {
                        toast(
                          context,
                          run.status == 'failed'
                              ? (run.errorMessage ?? l.syncFailed)
                              : l.syncAdded(run.transactionsAdded),
                        );
                      }
                    } catch (e) {
                      if (context.mounted) toast(context, describeError(context, e));
                    }
                  },
                ),
              if (isFints)
                FilledButton.tonalIcon(
                  icon: const Icon(Icons.sync_rounded, size: 18),
                  label: Text(l.syncNow),
                  onPressed: () => syncFints(context, ref, c),
                ),
              if (isObp)
                FilledButton.tonalIcon(
                  icon: const Icon(Icons.credit_card_rounded, size: 18),
                  label: Text(l.syncNow),
                  onPressed: () => syncOpenbankPay(context, ref),
                ),
              if (isEb && (expiring || expired))
                FilledButton.icon(
                  icon: const Icon(Icons.refresh_rounded, size: 18),
                  label: Text(l.consentRenew),
                  onPressed: () => connectEnableBanking(context, ref, renew: c),
                ),
              OutlinedButton(onPressed: () => _history(context, c), child: Text(l.syncHistory)),
              TextButton(
                style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
                onPressed: () async {
                  final ok = await confirmAction(
                    context,
                    title: l.connectionDeleteTitle(c.name),
                    message: l.connectionDeleteBody,
                    confirmLabel: l.delete,
                    destructive: true,
                  );
                  if (!ok || !context.mounted) return;
                  final ws = ref.read(activeWorkspaceProvider)!;
                  final api = ref.read(apiProvider)!;
                  final r = await runAdmin(
                    context,
                    ref,
                    title: l.connectionDelete,
                    subject: c.name,
                    action: () async {
                      await api.deleteConnection(ws.id, c.id);
                      return true;
                    },
                  );
                  if (r == true) refreshWorkspaceData(ref);
                },
                child: Text(l.delete),
              ),
            ],
          ),
        ],
      ),
    );
  }

  void _history(BuildContext context, Connection c) => showOmertaSheet<void>(
    context,
    initial: 0.6,
    detents: const [0.6, 0.94],
    builder: (ctx, scroll) => Consumer(
      builder: (ctx, ref, _) {
        final l = ctx.l10n;
        final runs = ref.watch(syncRunsProvider(c.id));
        return ListView(
          controller: scroll,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
          children: [
            Text(l.syncHistory, style: ctx.text.titleLarge),
            const SizedBox(height: 8),
            AsyncBody<List<SyncRun>>(
              value: runs,
              onRetry: () => ref.invalidate(syncRunsProvider(c.id)),
              builder: (list) => list.isEmpty
                  ? EmptyState(icon: Icons.history_rounded, title: l.syncNone)
                  : Column(
                      children: [
                        for (final r in list)
                          ListTile(
                            contentPadding: EdgeInsets.zero,
                            leading: Icon(
                              r.status == 'success'
                                  ? Icons.check_circle_outline_rounded
                                  : (r.status == 'failed' ? Icons.error_outline_rounded : Icons.schedule_rounded),
                              color: r.status == 'success'
                                  ? ctx.tokens.positive
                                  : (r.status == 'failed' ? ctx.tokens.critical : ctx.colors.onSurfaceVariant),
                            ),
                            title: Text(Dates.dateTime(r.startedAt, ctx.localeTag), style: dataStyle(ctx, size: 13)),
                            subtitle: Text(
                              r.errorMessage ?? l.syncRunSummary(r.transactionsAdded, r.transactionsUpdated),
                            ),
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

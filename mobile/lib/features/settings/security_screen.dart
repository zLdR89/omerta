import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/app_lock.dart';
import '../../core/elevation.dart';
import '../../core/format.dart';
import '../../core/pairing.dart';
import '../../core/preferences.dart';
import '../../core/session.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../lock/lock_setup.dart';
import '../../ui/adaptive.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';

/// App lock, paired devices, this device's audit log and unpairing.
class SecurityScreen extends ConsumerWidget {
  const SecurityScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final prefs = ref.watch(preferencesProvider);
    final lock = ref.watch(appLockProvider);
    final session = ref.watch(sessionProvider);
    final elevatedUntil = ref.watch(elevationProvider);
    final devices = ref.watch(devicesProvider);
    final audit = ref.watch(auditEventsProvider);
    final biometrics = ref.watch(biometricStatusProvider).value ?? BiometricStatus.unsupported;
    return OmertaPage(
      title: l.securityTitle,
      onRefresh: () async {
        ref.invalidate(devicesProvider);
        ref.invalidate(auditEventsProvider);
      },
      slivers: [
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(l.appLock),
              GlassCard(
                padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                child: Column(
                  children: [
                    ListTile(
                      leading: const Icon(Icons.lock_outline_rounded),
                      title: Text(lock.configured ? l.appLock : l.appLockSetUp),
                      subtitle: Text(lock.configured ? l.appLockHint : l.appLockOffHint),
                      trailing: lock.configured ? null : const Icon(Icons.chevron_right_rounded),
                      onTap: lock.configured ? null : () => context.push('/more/security/lock'),
                    ),
                    if (biometrics == BiometricStatus.notEnrolled)
                      ListTile(title: Text(l.biometricNotEnrolled), subtitle: Text(l.biometricNotEnrolledHint)),
                    if (lock.configured) ...[
                      if (biometrics == BiometricStatus.ready)
                        SwitchListTile.adaptive(
                          title: Text(l.biometricUnlock),
                          subtitle: Text(l.secureBiometricHint),
                          // The system always offers biometrics together with the phone's code.
                          value: lock.systemPrompt,
                          onChanged: (v) => _setBiometrics(context, ref, v),
                        ),
                      ListTile(
                        title: Text(l.lockSecondWay),
                        subtitle: Text(lock.deviceCode ? l.lockDeviceCode : l.lockOwnPin),
                        trailing: const Icon(Icons.chevron_right_rounded),
                        onTap: () => _chooseSecondWay(context, ref),
                      ),
                      if (lock.hasPin)
                        ListTile(
                          title: Text(l.pinChange),
                          trailing: const Icon(Icons.chevron_right_rounded),
                          onTap: () async {
                            if (!await _confirmLock(context, ref) || !context.mounted) return;
                            final pin = await showPinSheet(context);
                            if (pin != null) await ref.read(appLockProvider.notifier).setPin(pin);
                          },
                        ),
                    ],
                    ListTile(
                      title: Text(l.lockAfter),
                      trailing: DropdownButton<int>(
                        value: prefs.lockAfter.inSeconds,
                        underline: const SizedBox.shrink(),
                        items: [
                          for (final s in const [0, 60, 300, 900])
                            DropdownMenuItem(value: s, child: Text(l.lockAfterValue(s ~/ 60))),
                        ],
                        onChanged: (s) => ref
                            .read(preferencesProvider.notifier)
                            .update((x) => x.copyWith(lockAfter: Duration(seconds: s ?? 60))),
                      ),
                    ),
                  ],
                ),
              ),
              GroupHeader(l.adminElevation),
              GlassCard(
                child: Row(
                  children: [
                    Icon(
                      Icons.fingerprint_rounded,
                      color: elevatedUntil != null ? context.tokens.positive : context.colors.onSurfaceVariant,
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        elevatedUntil != null
                            ? l.elevatedUntil(Dates.time(elevatedUntil, context.localeTag))
                            : (session?.hasBiometricKey == true ? l.elevationReady : l.elevationNoKey),
                        style: context.text.bodyMedium,
                      ),
                    ),
                    if (elevatedUntil != null)
                      TextButton(
                        onPressed: () => ref.read(elevationProvider.notifier).drop(),
                        child: Text(l.elevationEnd),
                      )
                    else if (session != null && !session.demo && biometrics == BiometricStatus.ready)
                      TextButton(
                        onPressed: () => _setUpKey(context, ref),
                        child: Text(session.hasBiometricKey ? l.adminKeyRenew : l.adminKeySetUp),
                      ),
                  ],
                ),
              ),
              GroupHeader(l.devicesTitle),
            ],
          ),
        ),
        SliverBox(
          AsyncBody<ListDevicesResponse>(
            value: devices,
            onRetry: () => ref.invalidate(devicesProvider),
            builder: (r) => GlassCard(
              padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
              child: Column(
                children: [
                  for (var i = 0; i < r.devices.length; i++) ...[
                    if (i > 0) Divider(height: 1, indent: 60, color: context.tokens.hairline),
                    _DeviceRow(d: r.devices[i], current: r.devices[i].id == r.currentDeviceId),
                  ],
                ],
              ),
            ),
          ),
        ),
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(l.auditTitle),
              AsyncBody<List<AuditEvent>>(
                value: audit,
                onRetry: () => ref.invalidate(auditEventsProvider),
                builder: (list) => list.isEmpty
                    ? GlassCard(child: Text(l.auditNone, style: context.text.bodySmall))
                    : GlassCard(
                        child: Column(
                          children: [
                            for (final e in list.take(30))
                              Padding(
                                padding: const EdgeInsets.symmetric(vertical: 8),
                                child: Row(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Expanded(
                                      child: Column(
                                        crossAxisAlignment: CrossAxisAlignment.start,
                                        children: [
                                          Text(e.action, style: dataStyle(context, size: 13)),
                                          if (e.detail.isNotEmpty) Text(e.detail, style: context.text.bodySmall),
                                        ],
                                      ),
                                    ),
                                    Text(
                                      Dates.dateTime(e.createdAt, context.localeTag),
                                      style: dataStyle(
                                        context,
                                        size: 11,
                                        weight: FontWeight.w500,
                                        color: context.colors.onSurfaceVariant,
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                          ],
                        ),
                      ),
              ),
              const SizedBox(height: 24),
              OutlinedButton.icon(
                style: OutlinedButton.styleFrom(foregroundColor: context.tokens.critical),
                icon: const Icon(Icons.link_off_rounded),
                label: Text(l.unpair),
                onPressed: () async {
                  final ok = await confirmAction(
                    context,
                    title: l.unpairTitle,
                    message: l.unpairBody,
                    confirmLabel: l.unpair,
                    destructive: true,
                  );
                  if (!ok) return;
                  await ref.read(pairingServiceProvider).unpair();
                  await ref.read(appLockProvider.notifier).reset();
                  if (context.mounted) context.go('/setup');
                },
              ),
            ],
          ),
        ),
      ],
    );
  }

  /// Whoever changes the lock has to open it first.
  Future<bool> _confirmLock(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final lock = ref.read(appLockProvider.notifier);
    if (ref.read(appLockProvider).deviceCode) return lock.confirm(l.lockChangeReason, allowDeviceCode: true);
    final pin = await promptText(
      context,
      title: l.pinConfirm,
      label: l.pin,
      confirmLabel: l.confirm,
      obscure: true,
      keyboardType: TextInputType.number,
    );
    if (pin == null) return false;
    final ok = await lock.verifyPin(pin);
    if (!ok && context.mounted) toast(context, l.pinWrong);
    return ok;
  }

  Future<void> _setBiometrics(BuildContext context, WidgetRef ref, bool on) async {
    final l = context.l10n;
    final lock = ref.read(appLockProvider.notifier);
    if (on) {
      if (await lock.confirm(l.biometricUnlock)) await lock.setBiometricEnabled(true);
      return;
    }
    if (ref.read(appLockProvider).deviceCode) {
      // Without biometrics only an own PIN is left: the phone's code always offers them too.
      if (!await _confirmLock(context, ref) || !context.mounted) return;
      final pin = await showPinSheet(context, message: l.biometricOffNeedsPin);
      if (pin == null) return;
      await lock.setPin(pin);
    }
    await lock.setBiometricEnabled(false);
  }

  Future<void> _chooseSecondWay(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final now = ref.read(appLockProvider);
    final available = await ref.read(biometricGateProvider).deviceCodeAvailable();
    if (!context.mounted) return;
    final device = await showModalBottomSheet<bool>(
      context: context,
      useRootNavigator: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
          child: SecondWayChoice(
            deviceCode: now.deviceCode,
            deviceCodeAvailable: available,
            onChanged: (v) => Navigator.pop(ctx, v),
          ),
        ),
      ),
    );
    if (device == null || device == now.deviceCode || !context.mounted) return;
    if (!await _confirmLock(context, ref) || !context.mounted) return;
    final lock = ref.read(appLockProvider.notifier);
    if (device) {
      if (await lock.confirm(l.lockChangeReason, allowDeviceCode: true)) await lock.setDeviceCode();
      return;
    }
    final pin = await showPinSheet(context);
    if (pin == null) return;
    // Biometrics came with the phone's code; keep them on.
    final biometrics = await ref.read(biometricGateProvider).status() == BiometricStatus.ready;
    await lock.setBiometricEnabled(biometrics);
    await lock.setPin(pin);
  }

  Future<void> _setUpKey(BuildContext context, WidgetRef ref) async {
    final l = context.l10n;
    final password = await promptText(
      context,
      title: l.adminKeySetUp,
      message: l.adminKeyPassword,
      label: l.password,
      confirmLabel: l.confirm,
      obscure: true,
    );
    if (password == null || password.isEmpty) return;
    final result = await ref.read(pairingServiceProvider).setUpKey(password: password, prompt: l.adminKeySetUp);
    ref.invalidate(devicesProvider);
    if (!context.mounted || result == KeySetup.cancelled) return;
    toast(context, switch (result) {
      KeySetup.done => l.adminKeyDone,
      KeySetup.wrongPassword => l.adminKeyWrongPassword,
      KeySetup.serverTooOld => l.adminKeyServerOld,
      KeySetup.unreachable => l.errorNetwork,
      _ => l.adminKeyFailed,
    });
  }
}

class _DeviceRow extends ConsumerWidget {
  const _DeviceRow({required this.d, required this.current});
  final Device d;
  final bool current;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final revoked = d.revokedAt != null;
    final meta = [
      if (d.model.isNotEmpty) d.model,
      if (d.appVersion.isNotEmpty) 'v${d.appVersion}',
      d.lastSeenAt == null ? l.neverSeen : l.lastSeen(Dates.dateTime(d.lastSeenAt!, context.localeTag)),
    ].join(' · ');
    return ListTile(
      leading: Icon(d.platform == 'ios' ? Icons.phone_iphone_rounded : Icons.phone_android_rounded),
      title: Row(
        children: [
          Flexible(child: Text(d.name, overflow: TextOverflow.ellipsis)),
          if (current) ...[const SizedBox(width: 8), StatusPill(l.thisDevice, tone: Tone.brass)],
          if (revoked) ...[const SizedBox(width: 8), StatusPill(l.revoked, tone: Tone.critical)],
        ],
      ),
      subtitle: Text(meta),
      trailing: revoked
          ? null
          : PopupMenuButton<String>(
              onSelected: (v) async {
                final api = ref.read(apiProvider)!;
                try {
                  if (v == 'rename') {
                    final name = await promptText(
                      context,
                      title: l.deviceRename,
                      initial: d.name,
                      confirmLabel: l.save,
                    );
                    if (name == null || name.isEmpty) return;
                    await api.renameDevice(d.id, body: RenameDeviceRequest(name: name));
                  } else {
                    if (!context.mounted) return;
                    final ok = await confirmAction(
                      context,
                      title: l.deviceRevokeTitle(d.name),
                      message: current ? l.deviceRevokeSelf : null,
                      confirmLabel: l.revoke,
                      destructive: true,
                    );
                    if (!ok) return;
                    await api.revokeDevice(d.id);
                    Haptics.success();
                  }
                  ref.invalidate(devicesProvider);
                } catch (e) {
                  if (context.mounted) toast(context, describeError(context, e));
                }
              },
              itemBuilder: (_) => [
                PopupMenuItem(value: 'rename', child: Text(l.deviceRename)),
                PopupMenuItem(value: 'revoke', child: Text(l.revoke)),
              ],
            ),
    );
  }
}

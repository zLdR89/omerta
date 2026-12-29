import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/app_lock.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../lock/lock_setup.dart';

/// Sets up the app lock: asks whether to use biometrics, then for the second way (the phone's
/// own code or a PIN for Omerta). Everything can be changed later under Security.
class SecureSetupScreen extends ConsumerStatefulWidget {
  const SecureSetupScreen({super.key});
  @override
  ConsumerState<SecureSetupScreen> createState() => _SecureSetupScreenState();
}

class _SecureSetupScreenState extends ConsumerState<SecureSetupScreen> {
  final _pin = GlobalKey<PinFieldsState>();

  /// Null until the question is answered.
  bool? _biometric;
  bool? _deviceCode;
  String? _error;
  bool _busy = false;

  Future<void> _useBiometrics() async {
    final l = context.l10n;
    setState(() => _busy = true);
    final ok = await ref.read(appLockProvider.notifier).confirm(l.biometricUnlock);
    if (!mounted) return;
    setState(() {
      _busy = false;
      _biometric = ok ? true : null;
      _error = ok ? null : l.secureBiometricFailed;
    });
  }

  Future<void> _save({required bool deviceCode}) async {
    final l = context.l10n;
    final lock = ref.read(appLockProvider.notifier);
    final pairing = GoRouterState.of(context).matchedLocation.startsWith('/setup');
    final pin = deviceCode ? null : _pin.currentState?.submit();
    if (!deviceCode && pin == null) return;
    setState(() => _busy = true);
    // Biometrics were confirmed a moment ago; otherwise make sure the phone's code works.
    if (deviceCode && _biometric != true && !await lock.confirm(l.lockReason, allowDeviceCode: true)) {
      if (mounted) setState(() => _busy = false);
      return;
    }
    // After pairing the router leads on as soon as the lock is ready. Opened from the settings,
    // this page goes first: the router rebuilds it with the change.
    final biometric = _biometric == true;
    if (!pairing && mounted) context.pop();
    await lock.setBiometricEnabled(biometric);
    deviceCode ? await lock.setDeviceCode() : await lock.setPin(pin!);
    Haptics.success();
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final status = ref.watch(biometricStatusProvider).value;
    final hasDeviceCode = ref.watch(deviceCodeProvider).value;
    final List<Widget> body;
    if (status == null || hasDeviceCode == null) {
      body = const [];
    } else if (status == BiometricStatus.ready && _biometric == null) {
      body = [
        const Icon(Icons.fingerprint_rounded, size: 56),
        const SizedBox(height: 20),
        Semantics(header: true, child: Text(l.secureAskTitle, style: context.text.headlineSmall)),
        const SizedBox(height: 8),
        Text(l.secureAskBody, style: context.text.bodyMedium?.copyWith(color: context.colors.onSurfaceVariant)),
        if (_error != null) LockError(_error!),
        const SizedBox(height: 28),
        FilledButton(onPressed: _busy ? null : _useBiometrics, child: Text(l.secureAskYes)),
        const SizedBox(height: 8),
        TextButton(onPressed: _busy ? null : () => setState(() => _biometric = false), child: Text(l.secureAskNo)),
      ];
    } else {
      // The system cannot ask for the phone's code without offering biometrics as well.
      final declined = status == BiometricStatus.ready && _biometric == false;
      final deviceCode = hasDeviceCode && !declined && (_deviceCode ?? true);
      body = [
        Semantics(
          header: true,
          child: Text(_biometric == true ? l.secureFallback : l.secureTitle, style: context.text.headlineSmall),
        ),
        const SizedBox(height: 8),
        Text(
          _biometric == true
              ? l.secureSecondIntro
              : declined
              ? l.secureCodeOnly
              : l.secureCodeIntro,
          style: context.text.bodyMedium?.copyWith(color: context.colors.onSurfaceVariant),
        ),
        const SizedBox(height: 20),
        if (!declined) ...[
          GlassCard(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: SecondWayChoice(
              deviceCode: deviceCode,
              deviceCodeAvailable: hasDeviceCode,
              onChanged: (v) => setState(() => _deviceCode = v),
            ),
          ),
          const SizedBox(height: 16),
        ],
        if (!deviceCode) PinFields(key: _pin),
        if (status == BiometricStatus.notEnrolled) ...[
          const SizedBox(height: 16),
          Text('${l.biometricNotEnrolled}. ${l.biometricNotEnrolledHint}', style: context.text.bodySmall),
        ],
        const SizedBox(height: 24),
        FilledButton(
          onPressed: _busy ? null : () => _save(deviceCode: deviceCode),
          child: Text(l.secureSave),
        ),
        if (status == BiometricStatus.ready) ...[
          const SizedBox(height: 8),
          TextButton(onPressed: _busy ? null : () => setState(() => _biometric = null), child: Text(l.secureBack)),
        ],
      ];
    }
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  const Align(alignment: Alignment.centerLeft, child: BrandMark(size: 48)),
                  const SizedBox(height: 24),
                  ...body,
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/app_lock.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';

/// After pairing: choose the 6-digit app PIN and optionally enable biometrics.
class SecureSetupScreen extends ConsumerStatefulWidget {
  const SecureSetupScreen({super.key});
  @override
  ConsumerState<SecureSetupScreen> createState() => _SecureSetupScreenState();
}

class _SecureSetupScreenState extends ConsumerState<SecureSetupScreen> {
  final _pin = TextEditingController();
  final _confirm = TextEditingController();
  bool _biometric = true;
  bool _bioAvailable = false;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    ref.read(biometricGateProvider).available().then((v) {
      if (mounted) setState(() => _bioAvailable = v);
    });
  }

  @override
  void dispose() {
    _pin.dispose();
    _confirm.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final l = context.l10n;
    if (!RegExp(r'^\d{6}$').hasMatch(_pin.text)) {
      setState(() => _error = l.securePinLength);
      return;
    }
    if (_pin.text != _confirm.text) {
      setState(() => _error = l.securePinMismatch);
      return;
    }
    setState(() => _busy = true);
    final lock = ref.read(appLockProvider.notifier);
    if (_bioAvailable && _biometric) {
      final ok = await ref.read(biometricGateProvider).authenticate(l.secureBiometricReason);
      await lock.setBiometricEnabled(ok);
    }
    await lock.setPin(_pin.text);
    Haptics.success();
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    Widget pinField(TextEditingController c, String label) => TextField(
      controller: c,
      obscureText: true,
      keyboardType: TextInputType.number,
      maxLength: 6,
      inputFormatters: [FilteringTextInputFormatter.digitsOnly],
      style: dataStyle(context, size: 20).copyWith(letterSpacing: 8),
      decoration: InputDecoration(labelText: label, counterText: ''),
      onChanged: (_) => setState(() => _error = null),
    );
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
                  Semantics(header: true, child: Text(l.secureTitle, style: context.text.headlineSmall)),
                  const SizedBox(height: 8),
                  Text(l.secureIntro, style: context.text.bodyMedium?.copyWith(color: context.colors.onSurfaceVariant)),
                  const SizedBox(height: 24),
                  pinField(_pin, l.securePin),
                  const SizedBox(height: 12),
                  pinField(_confirm, l.securePinConfirm),
                  if (_error != null)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Text(
                        _error!,
                        style: TextStyle(color: context.tokens.critical, fontWeight: FontWeight.w600),
                      ),
                    ),
                  if (_bioAvailable) ...[
                    const SizedBox(height: 16),
                    GlassCard(
                      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                      child: SwitchListTile.adaptive(
                        value: _biometric,
                        onChanged: (v) => setState(() => _biometric = v),
                        title: Text(l.secureBiometric),
                        subtitle: Text(l.secureBiometricHint),
                        secondary: const Icon(Icons.fingerprint_rounded),
                      ),
                    ),
                  ],
                  const SizedBox(height: 24),
                  FilledButton(onPressed: _busy ? null : _save, child: Text(l.secureSave)),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

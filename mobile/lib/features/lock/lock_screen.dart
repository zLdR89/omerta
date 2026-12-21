import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/app_lock.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';

/// Covers the whole app while locked, and hides content in the app switcher.
class LockGate extends ConsumerWidget {
  const LockGate({super.key, required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final lock = ref.watch(appLockProvider);
    return Stack(
      children: [
        child,
        if (lock.locked) const Positioned.fill(child: LockScreen()),
        if (lock.obscured && !lock.locked) const Positioned.fill(child: PrivacyCover()),
      ],
    );
  }
}

class PrivacyCover extends StatelessWidget {
  const PrivacyCover({super.key});
  @override
  Widget build(BuildContext context) => ColoredBox(
    color: context.theme.scaffoldBackgroundColor,
    child: const Center(child: BrandMark(size: 72)),
  );
}

class LockScreen extends ConsumerStatefulWidget {
  const LockScreen({super.key});
  @override
  ConsumerState<LockScreen> createState() => _LockScreenState();
}

class _LockScreenState extends ConsumerState<LockScreen> {
  String _pin = '';
  String? _error;
  bool _busy = false;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _biometric());
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  Future<void> _biometric() async {
    if (!mounted || !ref.read(appLockProvider).biometricEnabled || _busy) return;
    setState(() => _busy = true);
    final ok = await ref.read(appLockProvider.notifier).unlockWithBiometrics(context.l10n.lockReason);
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Haptics.success();
  }

  Future<void> _digit(String d) async {
    if (_pin.length >= 6) return;
    Haptics.selection();
    setState(() {
      _pin += d;
      _error = null;
    });
    if (_pin.length == 6) {
      final l = context.l10n;
      final wait = await ref.read(appLockProvider.notifier).unlockWithPin(_pin);
      if (!mounted) return;
      if (wait == null) {
        Haptics.success();
        return;
      }
      Haptics.warning();
      setState(() {
        _pin = '';
        _error = wait == Duration.zero ? l.lockWrongPin : l.lockBlocked(wait.inSeconds);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final lock = ref.watch(appLockProvider);
    final cs = context.colors;
    return Material(
      color: context.theme.scaffoldBackgroundColor,
      child: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 360),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                const BrandMark(size: 64),
                const SizedBox(height: 20),
                Semantics(header: true, child: Text(l.lockTitle, style: context.text.headlineSmall)),
                const SizedBox(height: 6),
                Text(l.lockSubtitle, style: context.text.bodySmall, textAlign: TextAlign.center),
                const SizedBox(height: 28),
                Semantics(
                  label: l.lockPinProgress(_pin.length),
                  child: Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      for (var i = 0; i < 6; i++)
                        Container(
                          margin: const EdgeInsets.symmetric(horizontal: 7),
                          width: 14,
                          height: 14,
                          decoration: BoxDecoration(
                            shape: BoxShape.circle,
                            color: i < _pin.length ? cs.primary : Colors.transparent,
                            border: Border.all(
                              color: i < _pin.length ? cs.primary : context.tokens.hairlineStrong,
                              width: 1.5,
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                SizedBox(
                  height: 36,
                  child: Center(
                    child: _error == null
                        ? null
                        : Text(
                            _error!,
                            style: TextStyle(color: context.tokens.critical, fontWeight: FontWeight.w600),
                          ),
                  ),
                ),
                _Keypad(
                  onDigit: _digit,
                  onDelete: () => setState(() => _pin = _pin.isEmpty ? '' : _pin.substring(0, _pin.length - 1)),
                  onBiometric: lock.biometricEnabled ? _biometric : null,
                  biometricLabel: l.lockUseBiometrics,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _Keypad extends StatelessWidget {
  const _Keypad({required this.onDigit, required this.onDelete, this.onBiometric, required this.biometricLabel});
  final ValueChanged<String> onDigit;
  final VoidCallback onDelete;
  final VoidCallback? onBiometric;
  final String biometricLabel;

  @override
  Widget build(BuildContext context) {
    Widget key(String d) => _Key(
      label: d,
      onTap: () => onDigit(d),
      child: Text(d, style: dataStyle(context, size: 26, weight: FontWeight.w500)),
    );
    return Column(
      children: [
        for (final row in const [
          ['1', '2', '3'],
          ['4', '5', '6'],
          ['7', '8', '9'],
        ])
          Row(mainAxisAlignment: MainAxisAlignment.center, children: [for (final d in row) key(d)]),
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            onBiometric == null
                ? const SizedBox(width: 92, height: 76)
                : _Key(
                    label: biometricLabel,
                    onTap: onBiometric!,
                    plain: true,
                    child: const Icon(Icons.fingerprint_rounded, size: 30),
                  ),
            key('0'),
            _Key(
              label: context.l10n.delete,
              onTap: onDelete,
              plain: true,
              child: const Icon(Icons.backspace_outlined, size: 24),
            ),
          ],
        ),
      ],
    );
  }
}

class _Key extends StatelessWidget {
  const _Key({required this.label, required this.onTap, required this.child, this.plain = false});
  final String label;
  final VoidCallback onTap;
  final Widget child;
  final bool plain;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      child: Semantics(
        button: true,
        label: label,
        excludeSemantics: true,
        child: InkResponse(
          onTap: onTap,
          radius: 40,
          child: Container(
            width: 72,
            height: 64,
            alignment: Alignment.center,
            decoration: plain
                ? null
                : BoxDecoration(
                    color: context.tokens.glass,
                    shape: BoxShape.circle,
                    border: Border.all(color: context.tokens.hairline),
                  ),
            child: child,
          ),
        ),
      ),
    );
  }
}

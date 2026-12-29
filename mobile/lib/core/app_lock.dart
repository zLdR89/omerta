import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:local_auth/local_auth.dart';

import 'clock.dart';
import 'preferences.dart';
import 'session.dart';
import 'storage.dart';

enum BiometricStatus {
  /// No sensor, or the platform has no biometrics (browser).
  unsupported,

  /// There is a sensor, but no fingerprint or face is set up in the system.
  notEnrolled,
  ready,
}

/// System biometric prompt (Face ID / Touch ID / fingerprint / face unlock).
abstract class BiometricGate {
  Future<BiometricStatus> status();

  /// The phone itself is protected by a code, pattern or password.
  Future<bool> deviceCodeAvailable();

  /// Biometrics first. With [allowDeviceCode] the system offers the phone's own code as the
  /// second way; without it the app has to offer its PIN.
  Future<bool> authenticate(String reason, {bool allowDeviceCode = false});
}

class LocalAuthGate implements BiometricGate {
  LocalAuthGate([LocalAuthentication? auth]) : _auth = auth ?? LocalAuthentication();
  final LocalAuthentication _auth;

  @override
  Future<BiometricStatus> status() async {
    try {
      if ((await _auth.getAvailableBiometrics()).isNotEmpty) return BiometricStatus.ready;
      return await _auth.canCheckBiometrics ? BiometricStatus.notEnrolled : BiometricStatus.unsupported;
    } catch (_) {
      return BiometricStatus.unsupported;
    }
  }

  @override
  Future<bool> deviceCodeAvailable() async {
    try {
      return await _auth.isDeviceSupported();
    } catch (_) {
      return false;
    }
  }

  @override
  Future<bool> authenticate(String reason, {bool allowDeviceCode = false}) async {
    try {
      return await _auth.authenticate(localizedReason: reason, biometricOnly: !allowDeviceCode);
    } catch (_) {
      return false;
    }
  }
}

final biometricGateProvider = Provider<BiometricGate>((ref) => LocalAuthGate());

/// Asked again whenever the app comes back, because the user may have just set up a
/// fingerprint or face in the system settings.
final biometricStatusProvider = FutureProvider.autoDispose<BiometricStatus>((ref) {
  final lifecycle = AppLifecycleListener(onResume: ref.invalidateSelf);
  ref.onDispose(lifecycle.dispose);
  return ref.read(biometricGateProvider).status();
});

final deviceCodeProvider = FutureProvider.autoDispose<bool>((ref) {
  final lifecycle = AppLifecycleListener(onResume: ref.invalidateSelf);
  ref.onDispose(lifecycle.dispose);
  return ref.read(biometricGateProvider).deviceCodeAvailable();
});

class LockState {
  const LockState({
    required this.locked,
    required this.hasPin,
    this.deviceCode = false,
    this.biometricEnabled = false,
    this.failedAttempts = 0,
    this.blockedUntil,
    this.obscured = false,
  });

  final bool locked;
  final bool hasPin;

  /// The phone's own code is the second way instead of an app PIN.
  final bool deviceCode;

  /// The app can be locked: there is a second way next to biometrics.
  bool get configured => hasPin || deviceCode;

  /// The system prompt can unlock.
  bool get systemPrompt => biometricEnabled || deviceCode;
  final bool biometricEnabled;
  final int failedAttempts;
  final DateTime? blockedUntil;

  /// True while the app is inactive (app switcher): content is hidden.
  final bool obscured;

  LockState copyWith({
    bool? locked,
    bool? hasPin,
    bool? deviceCode,
    bool? biometricEnabled,
    int? failedAttempts,
    DateTime? Function()? blockedUntil,
    bool? obscured,
  }) => LockState(
    locked: locked ?? this.locked,
    hasPin: hasPin ?? this.hasPin,
    deviceCode: deviceCode ?? this.deviceCode,
    biometricEnabled: biometricEnabled ?? this.biometricEnabled,
    failedAttempts: failedAttempts ?? this.failedAttempts,
    blockedUntil: blockedUntil != null ? blockedUntil() : this.blockedUntil,
    obscured: obscured ?? this.obscured,
  );
}

const _pinKey = 'omerta.lock.pin.v1';
const _bioKey = 'omerta.lock.biometric.v1';
const _deviceCodeKey = 'omerta.lock.device_code.v1';

/// Lock configuration read before the first frame (overridden in main).
final initialLockProvider = Provider<LockState>((ref) => const LockState(locked: false, hasPin: false));

final appLockProvider = NotifierProvider<AppLockController, LockState>(AppLockController.new);

/// App lock: biometrics first if wanted, and always a second way: the phone's own code or a
/// 6-digit app PIN. The PIN is stored
/// only as a salted SHA-256 hash in secure storage; repeated failures back off.
class AppLockController extends Notifier<LockState> {
  DateTime? _backgroundedAt;
  int _prompts = 0;
  DateTime? _leftDuringPrompt;
  bool _foreground = true;
  DateTime Function() now = AppClock.now;

  @override
  LockState build() => ref.read(initialLockProvider);

  static Future<LockState> load(SecureStore store, {required bool hasSession}) async {
    if (!hasSession) {
      // Nothing to protect. A PIN left from an earlier connection (the iOS keychain survives
      // uninstalling) must not become the PIN of the next one.
      for (final key in _allKeys) {
        await store.delete(key);
      }
      return const LockState(locked: false, hasPin: false);
    }
    final state = LockState(
      locked: false,
      hasPin: await store.read(_pinKey) != null,
      deviceCode: await store.read(_deviceCodeKey) == '1',
      biometricEnabled: await store.read(_bioKey) == '1',
    );
    return state.copyWith(locked: state.configured);
  }

  static const _allKeys = [_pinKey, _bioKey, _deviceCodeKey];

  bool get _active => ref.read(sessionProvider) != null && state.configured;

  /// Runs a system prompt. It takes the focus from the app, and the one for the phone's code can
  /// even cover it. That does not count as leaving, or with "lock immediately" the app would lock
  /// again after each unlock. Only someone who left without confirming did leave.
  Future<T> duringPrompt<T>(Future<T> Function() prompt, {required bool Function(T) confirmed}) async {
    _prompts++;
    var ok = false;
    try {
      final result = await prompt();
      ok = confirmed(result);
      return result;
    } finally {
      _prompts--;
      final left = _leftDuringPrompt;
      if (_prompts == 0) _leftDuringPrompt = null;
      if (!ok && left != null) {
        _backgroundedAt = left;
        if (_foreground) onForeground();
      }
    }
  }

  Future<bool> _authenticate(String reason, {bool allowDeviceCode = false}) => duringPrompt(
    () => ref.read(biometricGateProvider).authenticate(reason, allowDeviceCode: allowDeviceCode),
    confirmed: (ok) => ok,
  );

  /// [left] is false while the app only lost the focus and is still on screen.
  void onBackground({bool left = true}) {
    // The system reports the same states again on the way back; only the way out counts.
    if (_foreground) {
      if (_prompts == 0) {
        _backgroundedAt ??= now();
      } else if (left) {
        _leftDuringPrompt ??= now();
      }
    }
    if (left) _foreground = false;
    state = state.copyWith(obscured: true);
  }

  void onForeground() {
    _foreground = true;
    if (_prompts > 0) {
      state = state.copyWith(obscured: false);
      return;
    }
    final since = _backgroundedAt;
    _backgroundedAt = null;
    final lockAfter = ref.read(preferencesProvider).lockAfter;
    final shouldLock = _active && since != null && now().difference(since) >= lockAfter;
    state = state.copyWith(obscured: false, locked: state.locked || shouldLock);
  }

  void lockNow() {
    if (_active) state = state.copyWith(locked: true);
  }

  /// Biometrics, and the phone's own code if that is the chosen second way.
  Future<bool> unlockWithSystem(String reason) async {
    if (!state.systemPrompt) return false;
    final ok = await _authenticate(reason, allowDeviceCode: state.deviceCode);
    if (ok) state = state.copyWith(locked: false, failedAttempts: 0, blockedUntil: () => null);
    return ok;
  }

  /// Returns null on success, otherwise the remaining block time (zero if just wrong).
  Future<Duration?> unlockWithPin(String pin) async {
    final blocked = state.blockedUntil;
    if (blocked != null && now().isBefore(blocked)) return blocked.difference(now());
    if (await verifyPin(pin)) {
      state = state.copyWith(locked: false, failedAttempts: 0, blockedUntil: () => null);
      return null;
    }
    final attempts = state.failedAttempts + 1;
    final wait = attempts >= 5 ? Duration(seconds: 30 * (1 << min(attempts - 5, 6))) : Duration.zero;
    state = state.copyWith(
      failedAttempts: attempts,
      blockedUntil: () => wait == Duration.zero ? null : now().add(wait),
    );
    return wait;
  }

  Future<bool> verifyPin(String pin) async {
    final stored = await ref.read(secureStoreProvider).read(_pinKey);
    if (stored == null) return false;
    final parts = stored.split(':');
    if (parts.length != 2) return false;
    return _constantTimeEquals(_hash(parts[0], pin), parts[1]);
  }

  Future<void> setPin(String pin) async {
    final rnd = Random.secure();
    final salt = base64Url.encode(List<int>.generate(16, (_) => rnd.nextInt(256)));
    final store = ref.read(secureStoreProvider);
    await store.write(_pinKey, '$salt:${_hash(salt, pin)}');
    await store.delete(_deviceCodeKey);
    state = state.copyWith(hasPin: true, deviceCode: false);
  }

  /// Makes the phone's own code the second way instead of the PIN.
  Future<void> setDeviceCode() async {
    final store = ref.read(secureStoreProvider);
    await store.write(_deviceCodeKey, '1');
    await store.delete(_pinKey);
    state = state.copyWith(hasPin: false, deviceCode: true);
  }

  /// Asks the system for a confirmation without changing anything.
  Future<bool> confirm(String reason, {bool allowDeviceCode = false}) =>
      _authenticate(reason, allowDeviceCode: allowDeviceCode);

  Future<void> setBiometricEnabled(bool enabled) async {
    final store = ref.read(secureStoreProvider);
    enabled ? await store.write(_bioKey, '1') : await store.delete(_bioKey);
    state = state.copyWith(biometricEnabled: enabled);
  }

  /// Removes lock material (used when the device is unpaired).
  Future<void> reset() async {
    final store = ref.read(secureStoreProvider);
    for (final key in _allKeys) {
      await store.delete(key);
    }
    state = const LockState(locked: false, hasPin: false);
  }

  static String _hash(String salt, String pin) {
    List<int> digest = utf8.encode('$salt:$pin');
    for (var i = 0; i < 10000; i++) {
      digest = sha256.convert(digest).bytes;
    }
    return base64Url.encode(digest);
  }

  static bool _constantTimeEquals(String a, String b) {
    if (a.length != b.length) return false;
    var diff = 0;
    for (var i = 0; i < a.length; i++) {
      diff |= a.codeUnitAt(i) ^ b.codeUnitAt(i);
    }
    return diff == 0;
  }
}

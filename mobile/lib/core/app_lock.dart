import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:local_auth/local_auth.dart';

import 'clock.dart';
import 'preferences.dart';
import 'session.dart';
import 'storage.dart';

/// System biometric prompt (Face ID / Touch ID / fingerprint / face unlock).
abstract class BiometricGate {
  Future<bool> available();
  Future<bool> authenticate(String reason);
}

class LocalAuthGate implements BiometricGate {
  LocalAuthGate([LocalAuthentication? auth]) : _auth = auth ?? LocalAuthentication();
  final LocalAuthentication _auth;

  @override
  Future<bool> available() async {
    try {
      return await _auth.isDeviceSupported() && (await _auth.getAvailableBiometrics()).isNotEmpty;
    } catch (_) {
      return false;
    }
  }

  @override
  Future<bool> authenticate(String reason) async {
    try {
      return await _auth.authenticate(localizedReason: reason, biometricOnly: true);
    } catch (_) {
      return false;
    }
  }
}

final biometricGateProvider = Provider<BiometricGate>((ref) => LocalAuthGate());

class LockState {
  const LockState({
    required this.locked,
    required this.hasPin,
    this.biometricEnabled = false,
    this.failedAttempts = 0,
    this.blockedUntil,
    this.obscured = false,
  });

  final bool locked;
  final bool hasPin;
  final bool biometricEnabled;
  final int failedAttempts;
  final DateTime? blockedUntil;

  /// True while the app is inactive (app switcher): content is hidden.
  final bool obscured;

  LockState copyWith({
    bool? locked,
    bool? hasPin,
    bool? biometricEnabled,
    int? failedAttempts,
    DateTime? Function()? blockedUntil,
    bool? obscured,
  }) => LockState(
    locked: locked ?? this.locked,
    hasPin: hasPin ?? this.hasPin,
    biometricEnabled: biometricEnabled ?? this.biometricEnabled,
    failedAttempts: failedAttempts ?? this.failedAttempts,
    blockedUntil: blockedUntil != null ? blockedUntil() : this.blockedUntil,
    obscured: obscured ?? this.obscured,
  );
}

const _pinKey = 'omerta.lock.pin.v1';
const _bioKey = 'omerta.lock.biometric.v1';

/// Lock configuration read before the first frame (overridden in main).
final initialLockProvider = Provider<LockState>((ref) => const LockState(locked: false, hasPin: false));

final appLockProvider = NotifierProvider<AppLockController, LockState>(AppLockController.new);

/// App lock: biometrics first, 6-digit app PIN as fallback. The PIN is stored
/// only as a salted SHA-256 hash in secure storage; repeated failures back off.
class AppLockController extends Notifier<LockState> {
  DateTime? _backgroundedAt;
  DateTime Function() now = AppClock.now;

  @override
  LockState build() => ref.read(initialLockProvider);

  static Future<LockState> load(SecureStore store, {required bool hasSession}) async {
    final pin = await store.read(_pinKey);
    final bio = await store.read(_bioKey) == '1';
    final hasPin = pin != null;
    return LockState(locked: hasSession && hasPin, hasPin: hasPin, biometricEnabled: bio);
  }

  bool get _active => ref.read(sessionProvider) != null && state.hasPin;

  void onBackground() {
    _backgroundedAt ??= now();
    state = state.copyWith(obscured: true);
  }

  void onForeground() {
    final since = _backgroundedAt;
    _backgroundedAt = null;
    final lockAfter = ref.read(preferencesProvider).lockAfter;
    final shouldLock = _active && since != null && now().difference(since) >= lockAfter;
    state = state.copyWith(obscured: false, locked: state.locked || shouldLock);
  }

  void lockNow() {
    if (_active) state = state.copyWith(locked: true);
  }

  Future<bool> unlockWithBiometrics(String reason) async {
    if (!state.biometricEnabled) return false;
    final ok = await ref.read(biometricGateProvider).authenticate(reason);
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
    await ref.read(secureStoreProvider).write(_pinKey, '$salt:${_hash(salt, pin)}');
    state = state.copyWith(hasPin: true);
  }

  Future<void> setBiometricEnabled(bool enabled) async {
    final store = ref.read(secureStoreProvider);
    enabled ? await store.write(_bioKey, '1') : await store.delete(_bioKey);
    state = state.copyWith(biometricEnabled: enabled);
  }

  /// Removes lock material (used when the device is unpaired).
  Future<void> reset() async {
    final store = ref.read(secureStoreProvider);
    await store.delete(_pinKey);
    await store.delete(_bioKey);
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

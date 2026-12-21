import 'package:biometric_signature/biometric_signature.dart';

/// Result of a hardware-key operation.
class KeyOutcome<T> {
  const KeyOutcome.ok(this.value) : error = null, cancelled = false;
  const KeyOutcome.failed(this.error, {this.cancelled = false}) : value = null;

  final T? value;
  final String? error;
  final bool cancelled;
  bool get ok => value != null;
}

/// Biometric-bound P-256 key in the Secure Enclave / Android Keystore. The
/// private key never leaves the hardware; the server stores the SPKI public
/// key at pairing and verifies elevation signatures (ADR-0009).
abstract class DeviceKeyService {
  Future<bool> isAvailable();

  /// Creates (or replaces) the key; returns the base64 SPKI public key.
  Future<KeyOutcome<String>> createKey(String alias, {required String prompt});

  /// Signs [message] (UTF-8) after a biometric prompt; returns base64 DER signature.
  Future<KeyOutcome<String>> sign(String alias, String message, {required String prompt, String? cancel});

  Future<void> deleteKey(String alias);
}

class HardwareDeviceKeyService implements DeviceKeyService {
  HardwareDeviceKeyService([BiometricSignature? plugin]) : _plugin = plugin ?? BiometricSignature();
  final BiometricSignature _plugin;

  @override
  Future<bool> isAvailable() async {
    try {
      final a = await _plugin.biometricAuthAvailable();
      return a.canAuthenticate == true;
    } catch (_) {
      return false;
    }
  }

  @override
  Future<KeyOutcome<String>> createKey(String alias, {required String prompt}) async {
    try {
      final r = await _plugin.createKeys(
        keyAlias: alias,
        keyFormat: KeyFormat.base64,
        promptMessage: prompt,
        config: CreateKeysConfig(
          keyTypes: [KeyType.ecdsaP256],
          enforceBiometric: true,
          setInvalidatedByBiometricEnrollment: true,
          useDeviceCredentials: false,
          requireAuthentication: true,
        ),
      );
      if (r.code == BiometricError.success && r.publicKey != null) return KeyOutcome.ok(r.publicKey!);
      return KeyOutcome.failed(r.error ?? r.code?.name, cancelled: r.code == BiometricError.userCanceled);
    } catch (e) {
      return KeyOutcome.failed('$e');
    }
  }

  @override
  Future<KeyOutcome<String>> sign(String alias, String message, {required String prompt, String? cancel}) async {
    try {
      final r = await _plugin.createSignature(
        payload: message,
        keyAlias: alias,
        signatureFormat: SignatureFormat.base64,
        promptMessage: prompt,
        config: CreateSignatureConfig(allowDeviceCredentials: false, cancelButtonText: cancel),
      );
      if (r.code == BiometricError.success && r.signature != null) return KeyOutcome.ok(r.signature!);
      return KeyOutcome.failed(r.error ?? r.code?.name, cancelled: r.code == BiometricError.userCanceled);
    } catch (e) {
      return KeyOutcome.failed('$e');
    }
  }

  @override
  Future<void> deleteKey(String alias) async {
    try {
      await _plugin.deleteKeys(keyAlias: alias);
    } catch (_) {}
  }
}

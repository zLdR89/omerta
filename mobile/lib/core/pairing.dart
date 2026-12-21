import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import '../api/generated/client.dart';
import '../api/generated/models.dart';
import '../api/transport.dart';
import 'api.dart';
import 'app_info.dart';
import 'device_keys.dart';
import 'session.dart';

/// Parsed `omerta://pair?url=<server>&secret=<secret>` link from the web QR code.
class PairingLink {
  const PairingLink(this.server, this.secret);
  final Uri server;
  final String secret;

  static PairingLink? parse(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null || uri.scheme != 'omerta' || uri.host != 'pair') return null;
    final server = normalizeServerUrl(uri.queryParameters['url'] ?? '');
    final secret = uri.queryParameters['secret'] ?? '';
    if (server == null || secret.isEmpty) return null;
    return PairingLink(server, secret);
  }
}

/// Validates a server address. HTTPS only; plain HTTP is accepted solely for
/// loopback/emulator hosts in debug builds (local `make demo`).
Uri? normalizeServerUrl(String input, {bool allowInsecureLocal = kDebugMode}) {
  var text = input.trim();
  if (text.isEmpty) return null;
  if (!text.contains('://')) text = 'https://$text';
  final uri = Uri.tryParse(text);
  if (uri == null || uri.host.isEmpty || uri.hasQuery || uri.hasFragment || uri.userInfo.isNotEmpty) return null;
  final local = uri.host == 'localhost' || uri.host == '127.0.0.1' || (!kIsWeb && uri.host == '10.0.2.2');
  if (uri.scheme == 'http' && !(allowInsecureLocal && local)) return null;
  if (uri.scheme != 'https' && uri.scheme != 'http') return null;
  final path = uri.path.endsWith('/') ? uri.path.substring(0, uri.path.length - 1) : uri.path;
  return uri.replace(path: path);
}

/// Pairing code as typed by the user: `ABCD-2345` (case/space-insensitive).
String? normalizePairingCode(String input) {
  final c = input.toUpperCase().replaceAll(RegExp(r'[\s-]'), '');
  if (!RegExp(r'^[0-9A-Z]{8}$').hasMatch(c)) return null;
  return '${c.substring(0, 4)}-${c.substring(4)}';
}

class PairingFailure implements Exception {
  PairingFailure(this.kind, [this.detail]);
  final PairingFailureKind kind;
  final String? detail;
  @override
  String toString() => 'PairingFailure($kind, $detail)';
}

enum PairingFailureKind { invalidServer, unreachable, invalidCode, demoUnavailable, unknown }

final deviceKeysProvider = Provider<DeviceKeyService>((ref) => HardwareDeviceKeyService());

/// Raw HTTP client used for the demo cookie login. Overridden in tests.
final pairingHttpClientProvider = Provider<http.Client>((ref) => http.Client());

final pairingServiceProvider = Provider<PairingService>(PairingService.new);

class PairingService {
  PairingService(this.ref);
  final Ref ref;

  /// Redeems a QR secret or short code and stores the device session.
  /// [keyPrompt] is shown by the OS when the biometric key is created.
  Future<ServerSession> pair({
    required Uri server,
    String? secret,
    String? code,
    required String deviceName,
    required String keyPrompt,
    bool demo = false,
  }) async {
    final serverId = ServerSession.serverIdFor(server);
    final keys = ref.read(deviceKeysProvider);
    final alias = 'omerta.elevation.$serverId';
    String? publicKey;
    if (await keys.isAvailable()) {
      final created = await keys.createKey(alias, prompt: keyPrompt);
      publicKey = created.value;
    }
    final api = OmertaApi(ref.read(transportFactoryProvider)(server, null));
    final RedeemDevicePairingResponse result;
    try {
      result = await api.redeemDevicePairing(
        body: RedeemDevicePairingRequest(
          secret: secret,
          code: code,
          name: deviceName.trim().isEmpty ? 'Omerta' : deviceName.trim(),
          platform: AppInfo.platform,
          model: AppInfo.model,
          appVersion: AppInfo.version,
          publicKey: publicKey,
        ),
      );
    } on ApiException catch (e) {
      if (publicKey != null) await keys.deleteKey(alias);
      if (e.status == 401 || e.status == 404) throw PairingFailure(PairingFailureKind.invalidCode, e.message);
      throw PairingFailure(PairingFailureKind.unknown, e.message);
    } on NetworkException catch (e) {
      if (publicKey != null) await keys.deleteKey(alias);
      throw PairingFailure(PairingFailureKind.unreachable, '${e.cause}');
    } on FormatException catch (e) {
      throw PairingFailure(PairingFailureKind.invalidServer, e.message);
    }
    final session = ServerSession(
      serverId: serverId,
      baseUrl: server,
      token: result.token,
      deviceId: result.device.id,
      deviceName: result.device.name,
      demo: demo,
      hasBiometricKey: result.device.hasBiometricKey,
    );
    await ref.read(sessionProvider.notifier).save(session);
    return session;
  }

  /// "Try demo": signs into the sandbox demo with a throwaway cookie session,
  /// creates a pairing offer and redeems it like a scanned QR code.
  Future<ServerSession> pairDemo({required Uri server, required String deviceName, required String keyPrompt}) async {
    final client = ref.read(pairingHttpClientProvider);
    String cookie;
    try {
      final login = await client.post(server.replace(path: '${server.path}/api/v1/auth/demo-login'));
      if (login.statusCode != 200) throw PairingFailure(PairingFailureKind.demoUnavailable, 'HTTP ${login.statusCode}');
      final setCookie = login.headers['set-cookie'] ?? '';
      cookie = setCookie
          .split(RegExp(r',(?=\s*\w+=)'))
          .map((c) => c.split(';').first.trim())
          .where((c) => c.isNotEmpty)
          .join('; ');
      if (cookie.isEmpty) throw PairingFailure(PairingFailureKind.demoUnavailable, 'no session cookie');
      final offerRes = await client.post(
        server.replace(path: '${server.path}/api/v1/devices/pairings'),
        headers: {'Cookie': cookie, 'Accept': 'application/json'},
      );
      if (offerRes.statusCode != 201) {
        throw PairingFailure(PairingFailureKind.demoUnavailable, 'HTTP ${offerRes.statusCode}');
      }
      final offer = DevicePairingOffer.fromJson(jsonDecode(offerRes.body) as Map<String, dynamic>);
      final session = await pair(
        server: server,
        secret: offer.secret,
        deviceName: deviceName,
        keyPrompt: keyPrompt,
        demo: true,
      );
      // Best effort: end the temporary cookie session.
      try {
        await client.post(server.replace(path: '${server.path}/api/v1/auth/logout'), headers: {'Cookie': cookie});
      } catch (_) {}
      return session;
    } on PairingFailure {
      rethrow;
    } catch (e) {
      throw PairingFailure(PairingFailureKind.unreachable, '$e');
    }
  }

  /// Revokes this device on the server (best effort) and forgets it locally.
  Future<void> unpair() async {
    final session = ref.read(sessionProvider);
    if (session == null) return;
    final api = ref.read(apiProvider);
    try {
      await api?.revokeDevice(session.deviceId);
    } catch (_) {}
    await ref.read(deviceKeysProvider).deleteKey(session.keyAlias);
    await ref.read(sessionProvider.notifier).clear();
  }
}

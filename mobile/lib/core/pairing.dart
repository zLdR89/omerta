import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import '../api/generated/client.dart';
import '../api/generated/models.dart';
import '../api/transport.dart';
import 'api.dart';
import 'app_info.dart';
import 'app_lock.dart';
import 'device_keys.dart';
import 'preferences.dart';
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

/// Invite to a workspace, to shared accounts or to a server. Read from the QR code or link
/// (`https://<server>/invite#<secret>`) or from the deep link the invite page opens
/// (`omerta://invite?url=<server>&secret=<secret>`).
class InviteLink {
  const InviteLink(this.server, this.secret);
  final Uri server;
  final String secret;

  static InviteLink? parse(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null) return null;
    if (uri.scheme == 'omerta' && uri.host == 'invite') {
      return of(uri.queryParameters['url'], uri.queryParameters['secret']);
    }
    if (!uri.path.endsWith('/invite')) return null;
    final base = uri.path.substring(0, uri.path.length - '/invite'.length);
    return of('${uri.scheme}://${uri.authority}$base', uri.fragment);
  }

  /// [server] may be missing in the browser version, which belongs to the server it came from.
  static InviteLink? of(String? server, String? secret) {
    final url = normalizeServerUrl((server ?? '').isEmpty ? webOrigin ?? '' : server!);
    if (url == null || (secret ?? '').isEmpty) return null;
    return InviteLink(url, secret!);
  }
}

/// Setup page for a scanned code: pairing or invite; null when it is neither.
String? setupLocationFor(String raw) {
  String to(String path, Uri server, String secret) =>
      Uri(path: path, queryParameters: {'url': server.toString(), 'secret': secret}).toString();
  final pair = PairingLink.parse(raw);
  if (pair != null) return to('/setup/code', pair.server, pair.secret);
  final invite = InviteLink.parse(raw);
  if (invite != null) return to('/setup/invite', invite.server, invite.secret);
  return null;
}

/// Address of the server the browser version was loaded from; null in the native apps.
String? get webOrigin => kIsWeb ? Uri.base.origin : null;

/// Validates a server address. HTTPS only; plain HTTP is accepted solely for
/// loopback/emulator hosts in debug builds (local `make demo`).
Uri? normalizeServerUrl(String input, {bool allowInsecureLocal = kDebugMode}) {
  var text = input.trim();
  if (text.isEmpty) return null;
  if (!text.contains('://')) text = 'https://$text';
  final uri = Uri.tryParse(text);
  if (uri == null || uri.host.isEmpty || uri.hasQuery || uri.hasFragment || uri.userInfo.isNotEmpty) return null;
  final local = uri.host == 'localhost' || uri.host == '127.0.0.1' || (!kIsWeb && uri.host == '10.0.2.2');
  // The browser version already runs on that address.
  final own = kIsWeb && uri.origin == webOrigin;
  if (uri.scheme == 'http' && !(allowInsecureLocal && local) && !own) return null;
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

enum PairingFailureKind {
  invalidServer,
  unreachable,
  invalidCode,
  demoUnavailable,
  invalidInvite,
  wrongPassword,
  accountConflict,
  unknown,
}

final deviceKeysProvider = Provider<DeviceKeyService>((ref) => HardwareDeviceKeyService());

/// Raw HTTP client used for the demo cookie login. Overridden in tests.
final pairingHttpClientProvider = Provider<http.Client>((ref) => http.Client());

enum KeySetup { done, cancelled, wrongPassword, serverTooOld, unreachable, failed }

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
  }) => _connect(
    server: server,
    keyPrompt: keyPrompt,
    demo: demo,
    statusKinds: const {401: PairingFailureKind.invalidCode, 404: PairingFailureKind.invalidCode},
    redeem: (api, publicKey) async {
      final r = await api.redeemDevicePairing(
        body: RedeemDevicePairingRequest(
          secret: secret,
          code: code,
          name: _deviceName(deviceName),
          platform: AppInfo.platform,
          model: AppInfo.model,
          appVersion: AppInfo.version,
          publicKey: publicKey,
        ),
      );
      return (token: r.token, device: r.device, workspaceId: null);
    },
  );

  /// Accepts an invite on a phone that is not connected yet: registers or signs in, joins
  /// and pairs in one step.
  Future<ServerSession> pairInvite({
    required InviteLink link,
    required bool register,
    required String email,
    required String password,
    String? displayName,
    required String deviceName,
    required String keyPrompt,
  }) => _connect(
    server: link.server,
    keyPrompt: keyPrompt,
    statusKinds: const {
      401: PairingFailureKind.wrongPassword,
      404: PairingFailureKind.invalidInvite,
      409: PairingFailureKind.accountConflict,
    },
    redeem: (api, publicKey) async {
      final r = await api.pairInvite(
        body: InvitePairRequest(
          secret: link.secret,
          email: email,
          password: password,
          register: register,
          displayName: displayName,
          name: _deviceName(deviceName),
          platform: AppInfo.platform,
          model: AppInfo.model,
          appVersion: AppInfo.version,
          publicKey: publicKey,
        ),
      );
      return (token: r.token, device: r.device, workspaceId: r.workspaceId);
    },
  );

  static String _deviceName(String name) => name.trim().isEmpty ? 'Omerta' : name.trim();

  /// Creates the hardware key, lets [redeem] trade the secret for a device token and stores
  /// the session. The key is deleted again when the server refuses.
  Future<ServerSession> _connect({
    required Uri server,
    required String keyPrompt,
    required Map<int, PairingFailureKind> statusKinds,
    required Future<({String token, Device device, String? workspaceId})> Function(OmertaApi api, String? publicKey)
    redeem,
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
    final ({String token, Device device, String? workspaceId}) result;
    try {
      result = await redeem(api, publicKey);
    } on ApiException catch (e) {
      if (publicKey != null) await keys.deleteKey(alias);
      throw PairingFailure(statusKinds[e.status] ?? PairingFailureKind.unknown, e.message);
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
    if (result.workspaceId != null) {
      // Start where the invite leads to.
      await ref.read(preferencesProvider.notifier).update((p) => p.copyWith(workspaceId: () => result.workspaceId));
    }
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

  /// Adds the key for admin actions to a device that is connected already, or replaces it (a new
  /// fingerprint in the system makes the old key useless). The server asks for the password.
  Future<KeySetup> setUpKey({required String password, required String prompt}) async {
    final session = ref.read(sessionProvider);
    final api = ref.read(apiProvider);
    if (session == null || api == null) return KeySetup.failed;
    final keys = ref.read(deviceKeysProvider);
    final created = await ref
        .read(appLockProvider.notifier)
        .duringPrompt(() => keys.createKey(session.keyAlias, prompt: prompt), confirmed: (r) => r.ok);
    if (!created.ok) return created.cancelled ? KeySetup.cancelled : KeySetup.failed;
    var result = KeySetup.failed;
    try {
      await api.registerDeviceKey(
        body: RegisterDeviceKeyRequest(publicKey: created.value!, password: password),
      );
      result = KeySetup.done;
    } on ApiException catch (e) {
      result = switch (e.status) {
        403 => KeySetup.wrongPassword,
        404 || 405 => KeySetup.serverTooOld,
        _ => KeySetup.failed,
      };
    } on NetworkException {
      result = KeySetup.unreachable;
    }
    // A refused key replaced the old one on the phone, so neither works any more.
    if (result != KeySetup.done) await keys.deleteKey(session.keyAlias);
    if (ref.read(sessionProvider) != null) {
      await ref.read(sessionProvider.notifier).save(session.withBiometricKey(result == KeySetup.done));
    }
    return result;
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

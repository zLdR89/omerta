import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'bundled_demo.dart';
import 'storage.dart';

/// One paired Omerta server. The data model is keyed by [serverId] so a later
/// release can hold several servers; the MVP keeps exactly one.
class ServerSession {
  const ServerSession({
    required this.serverId,
    required this.baseUrl,
    required this.token,
    required this.deviceId,
    required this.deviceName,
    this.demo = false,
    this.hasBiometricKey = false,
  });

  final String serverId;
  final Uri baseUrl;
  final String token;
  final String deviceId;
  final String deviceName;
  final bool demo;
  final bool hasBiometricKey;

  ServerSession withBiometricKey(bool value) => ServerSession(
    serverId: serverId,
    baseUrl: baseUrl,
    token: token,
    deviceId: deviceId,
    deviceName: deviceName,
    demo: demo,
    hasBiometricKey: value,
  );

  /// Alias of the hardware key that signs elevation challenges for this server.
  String get keyAlias => 'omerta.elevation.$serverId';

  String get host => baseUrl.hasPort && baseUrl.port != 443 ? '${baseUrl.host}:${baseUrl.port}' : baseUrl.host;

  Map<String, Object?> toJson() => {
    'server_id': serverId,
    'base_url': baseUrl.toString(),
    'token': token,
    'device_id': deviceId,
    'device_name': deviceName,
    'demo': demo,
    'has_biometric_key': hasBiometricKey,
  };

  static ServerSession? tryParse(String? raw) {
    if (raw == null || raw.isEmpty) return null;
    try {
      final j = jsonDecode(raw) as Map<String, dynamic>;
      return ServerSession(
        serverId: j['server_id'] as String,
        baseUrl: Uri.parse(j['base_url'] as String),
        token: j['token'] as String,
        deviceId: j['device_id'] as String,
        deviceName: j['device_name'] as String? ?? '',
        demo: j['demo'] as bool? ?? false,
        hasBiometricKey: j['has_biometric_key'] as bool? ?? false,
      );
    } catch (_) {
      return null;
    }
  }

  static String serverIdFor(Uri baseUrl) =>
      '${baseUrl.host}${baseUrl.hasPort ? '-${baseUrl.port}' : ''}'.replaceAll(RegExp(r'[^a-zA-Z0-9.-]'), '_');
}

const _sessionKey = 'omerta.session.v1';

final secureStoreProvider = Provider<SecureStore>((ref) => const PlatformSecureStore());

/// Session read from secure storage before the first frame (overridden in main).
final initialSessionProvider = Provider<ServerSession?>((ref) => null);

final sessionProvider = NotifierProvider<SessionController, ServerSession?>(SessionController.new);

class SessionController extends Notifier<ServerSession?> {
  @override
  ServerSession? build() => ref.read(initialSessionProvider);

  static Future<ServerSession?> load(SecureStore store) async => ServerSession.tryParse(await store.read(_sessionKey));

  Future<void> save(ServerSession session) async {
    await ref.read(secureStoreProvider).write(_sessionKey, jsonEncode(session.toJson()));
    state = session;
  }

  /// The demo inside the app is not stored: the next start asks for a server again.
  Future<void> startDemo() async {
    await startBundledDemo();
    state = bundledDemoSession;
  }

  /// Forget the server locally (token revoked, unpaired or user sign-out).
  Future<void> clear() async {
    await ref.read(secureStoreProvider).delete(_sessionKey);
    state = null;
    endBundledDemo();
  }
}

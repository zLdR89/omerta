import 'dart:typed_data';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/client.dart';
import '../api/transport.dart';
import 'app_info.dart';
import 'bundled_demo.dart';
import 'session.dart';

/// Forwards to [inner] and reports revoked/invalid tokens (HTTP 401).
class SessionAwareTransport implements ApiTransport {
  SessionAwareTransport(this.inner, this.onUnauthorized);
  final ApiTransport inner;
  final void Function() onUnauthorized;

  @override
  Future<ApiResponse> send(
    String method,
    String path, {
    Map<String, String?>? query,
    Object? body,
    Uint8List? bytes,
    String? contentType,
    bool expectText = false,
  }) async {
    try {
      return await inner.send(
        method,
        path,
        query: query,
        body: body,
        bytes: bytes,
        contentType: contentType,
        expectText: expectText,
      );
    } on ApiException catch (e) {
      if (e.isUnauthorized) onUnauthorized();
      rethrow;
    }
  }
}

/// Builds the transport for a base URL and optional bearer token. Overridden in tests.
final transportFactoryProvider = Provider<ApiTransport Function(Uri baseUrl, String? token)>(
  (ref) =>
      (baseUrl, token) => HttpApiTransport(baseUrl: baseUrl, token: token, userAgent: AppInfo.userAgent),
);

/// Authenticated API client for the paired server; null before pairing.
final apiProvider = Provider<OmertaApi?>((ref) {
  final session = ref.watch(sessionProvider);
  if (session == null) return null;
  final transport = session == bundledDemoSession
      ? bundledDemo!
      : ref.watch(transportFactoryProvider)(session.baseUrl, session.token);
  return OmertaApi(
    SessionAwareTransport(transport, () {
      // The device was revoked on the server (or the demo was reset): forget it.
      Future.microtask(() => ref.read(sessionProvider.notifier).clear());
    }),
  );
});

/// Non-null API access for screens that only exist after pairing.
extension RequireApi on Ref {
  OmertaApi get api {
    final api = watch(apiProvider);
    if (api == null) throw StateError('not paired');
    return api;
  }
}

import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:omerta/api/transport.dart';

/// Serves responses captured from the sandboxed demo server
/// (`test/fixtures/demo_api.json`, keyed by "METHOD path", query ignored).
class FakeTransport implements ApiTransport {
  FakeTransport([Map<String, Object?>? fixtures]) : fixtures = fixtures ?? loadFixtures();

  final Map<String, Object?> fixtures;
  final List<String> calls = [];

  /// Optional per-request override; return null to fall through to the fixtures.
  ApiResponse? Function(String method, String path, Object? body)? handler;

  static Map<String, Object?> loadFixtures() =>
      (jsonDecode(File('test/fixtures/demo_api.json').readAsStringSync()) as Map).cast<String, Object?>();

  static ApiResponse json(Object? body, {int status = 200}) =>
      ApiResponse(status, Uint8List.fromList(utf8.encode(jsonEncode(body))), 'application/json');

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
    calls.add('$method $path');
    final custom = handler?.call(method, path, body);
    if (custom != null) return _check(custom);
    final key = '$method $path';
    if (!fixtures.containsKey(key)) throw ApiException(404, 'no fixture for $key');
    return json(fixtures[key]);
  }

  ApiResponse _check(ApiResponse r) {
    if (r.status >= 400) {
      final j = r.json;
      final msg = j is Map ? '${j['error']}' : r.text;
      throw ApiException(r.status, msg, code: msg == 'elevation_required' ? msg : null);
    }
    return r;
  }
}

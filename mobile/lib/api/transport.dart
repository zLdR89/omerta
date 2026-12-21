import 'dart:convert';
import 'dart:typed_data';

import 'package:http/http.dart' as http;

/// Error raised for every non-2xx API response.
class ApiException implements Exception {
  ApiException(this.status, this.message, {this.code});

  final int status;
  final String message;

  /// Machine-readable error code (e.g. `elevation_required`), when the server sent one.
  final String? code;

  bool get isUnauthorized => status == 401;
  bool get needsElevation => status == 403 && code == 'elevation_required';

  @override
  String toString() => 'ApiException($status${code == null ? '' : ', $code'}): $message';
}

/// Raised when the server cannot be reached at all.
class NetworkException implements Exception {
  NetworkException(this.cause);
  final Object cause;
  @override
  String toString() => 'NetworkException: $cause';
}

class ApiResponse {
  ApiResponse(this.status, this.bytes, this.contentType);

  final int status;
  final Uint8List bytes;
  final String contentType;

  String get text => utf8.decode(bytes, allowMalformed: true);
  Object? get json => bytes.isEmpty ? null : jsonDecode(text);
}

/// Minimal transport used by the generated [OmertaApi] client.
abstract class ApiTransport {
  Future<ApiResponse> send(
    String method,
    String path, {
    Map<String, String?>? query,
    Object? body,
    Uint8List? bytes,
    String? contentType,
    bool expectText = false,
  });
}

/// HTTPS transport with bearer-token auth against one Omerta server.
class HttpApiTransport implements ApiTransport {
  HttpApiTransport({
    required this.baseUrl,
    required this.token,
    http.Client? client,
    this.userAgent = 'omerta-mobile',
    this.timeout = const Duration(seconds: 30),
  }) : _client = client ?? http.Client();

  final Uri baseUrl;
  final String? token;
  final String userAgent;
  final Duration timeout;
  final http.Client _client;

  Uri resolve(String path, Map<String, String?>? query) {
    final q = <String, String>{
      for (final e in (query ?? const {}).entries)
        if (e.value != null && e.value!.isNotEmpty) e.key: e.value!,
    };
    final basePath = baseUrl.path.endsWith('/') ? baseUrl.path.substring(0, baseUrl.path.length - 1) : baseUrl.path;
    return baseUrl.replace(path: '$basePath$path', queryParameters: q.isEmpty ? null : q);
  }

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
    final request = http.Request(method, resolve(path, query));
    request.headers['Accept'] = expectText ? '*/*' : 'application/json';
    request.headers['User-Agent'] = userAgent;
    if (token != null) request.headers['Authorization'] = 'Bearer $token';
    if (bytes != null) {
      request.headers['Content-Type'] = contentType ?? 'application/octet-stream';
      request.bodyBytes = bytes;
    } else if (body != null) {
      request.headers['Content-Type'] = 'application/json';
      request.body = jsonEncode(body);
    }
    http.StreamedResponse streamed;
    try {
      streamed = await _client.send(request).timeout(timeout);
    } catch (e) {
      throw NetworkException(e);
    }
    final data = await streamed.stream.toBytes();
    final response = ApiResponse(streamed.statusCode, data, streamed.headers['content-type'] ?? '');
    if (response.status < 200 || response.status >= 300) {
      throw _toException(response);
    }
    return response;
  }

  static ApiException _toException(ApiResponse r) {
    String message = 'HTTP ${r.status}';
    String? code;
    try {
      final j = r.json;
      if (j is Map) {
        final err = j['error'];
        if (err is String) message = err;
        final c = j['code'];
        if (c is String) code = c;
      }
    } catch (_) {
      if (r.text.isNotEmpty && r.text.length < 300) message = r.text;
    }
    code ??= message == 'elevation_required' ? 'elevation_required' : null;
    return ApiException(r.status, message, code: code);
  }

  void close() => _client.close();
}
